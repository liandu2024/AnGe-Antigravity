package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// AccountAuthPolicy configures machine-to-machine Hub authentication alongside unified user sessions.
type AccountAuthPolicy struct {
	HubTokenValidator func(token string) (string, bool)
}

// IsPublicAccountPath reports whether path bypasses AccountAuthMiddleware (handled by its own auth or public).
func IsPublicAccountPath(path string) bool {
	// Entry HTML shells & static assets (HTML routes check session inline to render setup/login/waiting/workbench)
	if path == "/" || path == "/index.html" || path == "/desktop" || path == "/desktop/" ||
		path == "/chatgpt" || path == "/chatgpt/" || strings.HasPrefix(path, "/_chatgpt/") ||
		path == "/pwa" || path == "/pwa/" || path == "/onboarding" ||
		path == "/admin" || path == "/admin/" || path == "/admin.css" || path == "/admin.js" ||
		path == "/login" || path == "/login/" || path == "/auth" || path == "/auth/" || path == "/auth.css" || path == "/auth.js" ||
		path == "/manifest.json" || path == "/manifest-en.json" || path == "/manifest-ja.json" || path == "/manifest-zh-hant.json" || path == "/manifest-tr.json" ||
		path == "/manifest-desktop.json" || path == "/manifest-desktop-en.json" || path == "/manifest-desktop-ja.json" || path == "/manifest-desktop-zh-hant.json" || path == "/manifest-desktop-tr.json" ||
		path == "/sw.js" || strings.HasPrefix(path, "/js/") || path == "/favicon.ico" ||
		strings.HasPrefix(path, "/c/") || path == "/history" {
		return true
	}
	if strings.HasPrefix(path, "/web/") || strings.HasPrefix(path, "/icons/") ||
		strings.HasPrefix(path, "/symbols-icons/") || isDesktopI18nCatalogPath(path) ||
		path == "/main.js" || path == "/jetbox.css" || path == "/compiled_tailwind.css" ||
		path == "/prism_bundle.js" || path == "/diff_worker.js" || path == "/audio_processor.js" ||
		path == "/icon.png" {
		return true
	}

	// Unified auth & OIDC endpoints (AccountHandler enforces per-route auth + CSRF)
	if strings.HasPrefix(path, "/api/v1/auth/") || path == "/api/v1/e2ee/pair" {
		return true
	}

	// Admin APIs (AccountHandler & GatewayConfig enforce admin Principal + CSRF)
	if strings.HasPrefix(path, "/api/v1/admin/") {
		return true
	}

	// Loopback CLI recovery routes (AccountHandler enforces non-proxied loopback + admin_token)
	if strings.HasPrefix(path, "/api/v1/internal/cli/") {
		return true
	}

	// Hub node pairing/registration handshake (validated by Hub secret / node credentials)
	if path == "/api/v1/hub/register" || path == "/api/v1/hub/pair-request" ||
		path == "/api/v1/hub/pair-confirm" || path == "/api/v1/hub/verify" {
		return true
	}

	// Health probes & version discovery
	if path == "/healthz" || path == "/readyz" || path == "/api/v1/version" {
		return true
	}

	return false
}

// AccountAuthMiddleware enforces the single unified v2.0.0 user session model.
// There is NO localhost bypass, NO TrustLAN bypass, and NO AUTH_DISABLED bypass.
func AccountAuthMiddleware(users *UsersStore, sessions *SessionStore, policy AccountAuthPolicy, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if IsPublicAccountPath(path) {
			next.ServeHTTP(w, r)
			return
		}

		// 1. Hub inter-node token authentication (machine-to-machine).
		if policy.HubTokenValidator != nil {
			hubTok := strings.TrimSpace(r.Header.Get("X-Mgy-Hub-Token"))
			if hubTok == "" {
				hubTok = BearerToken(r)
			}
			if hubTok != "" {
				if hubID, valid := policy.HubTokenValidator(hubTok); valid {
					if strings.HasPrefix(hubID, "hub-node:") {
						if r.Method != http.MethodPost || path != "/api/v1/hub/internal/event" {
							auditWarn("HUB_NODE_TOKEN_SCOPE_DENIED", "ip", ExtractClientIP(r), "hub_id", hubID, "method", r.Method, "path", path)
							writeAuthError(w, http.StatusForbidden, "hub_scope_denied", "hub node token is restricted to /api/v1/hub/internal/event")
							return
						}
						p := &Principal{
							UserID:    hubID,
							Username:  hubID,
							Role:      RoleUser,
							IsHubNode: true,
							HubPeerID: hubID,
						}
						ctx := attachPrincipalAndCompatDevice(r.Context(), p, ExtractClientIP(r))
						next.ServeHTTP(w, r.WithContext(ctx))
						return
					}
					p := &Principal{
						UserID:          hubID,
						Username:        "hub-controller",
						Role:            RoleAdmin,
						Permissions:     FullAdminPermissions(),
						IsHubController: true,
						HubPeerID:       hubID,
					}
					ctx := attachPrincipalAndCompatDevice(r.Context(), p, ExtractClientIP(r))
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
		}

		// 2. Non-proxied direct loopback CLI admin_token strictly for Hub/Node local management CLI commands.
		if !IsProxiedRequest(r) && IsLoopbackAddr(r.RemoteAddr) &&
			(strings.HasPrefix(path, "/gateway/hub/") || strings.HasPrefix(path, "/api/v1/hub/")) {
			if adminTok := strings.TrimSpace(GetAdminToken()); adminTok != "" && ConstantTimeTokenEquals(BearerToken(r), adminTok) {
				p := &Principal{
					UserID:      BuiltInAdminUserID,
					Username:    BuiltInAdminUsername,
					Role:        RoleAdmin,
					Permissions: FullAdminPermissions(),
					IsLocalCLI:  true,
				}
				ctx := attachPrincipalAndCompatDevice(r.Context(), p, ExtractClientIP(r))
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
		}

		isWS := strings.Contains(strings.ToLower(r.Header.Get("Upgrade")), "websocket") || isWebSocketPath(path)
		isWSUpgrade := isWSUpgradeRequest(r)
		isConnectWSPrime := path == "/connect-websocket" && (r.Method == http.MethodGet || r.Method == http.MethodHead) && !isWSUpgrade
		isRawFile := strings.HasPrefix(path, "/api/v1/files/raw") || strings.HasPrefix(path, "/api/v1/files/zip-entry")
		isSidecarUI := strings.HasPrefix(path, "/gateway/sidecar-ui/")
		isMcpAppFrame := path == "/gateway/mcp/app/frame"

		var sess *SessionRecord
		var cookieToken string
		var ok bool

		// 3. One-time 30s WS / media / sidecar ticket (?ticket=).
		if (isWS || isRawFile || isSidecarUI || isMcpAppFrame) && strings.TrimSpace(r.URL.Query().Get("ticket")) != "" {
			ticket := strings.TrimSpace(r.URL.Query().Get("ticket"))
			sess, ok = sessions.ValidateWSTicket(ticket)
			if ok && sess != nil && isSidecarUI {
				if sidecarSess, err := sessions.IssueSidecarSession(sess.SessionID); err == nil && sidecarSess != "" {
					http.SetCookie(w, &http.Cookie{
						Name:     SidecarSessionCookieName,
						Value:    sidecarSess,
						Path:     "/gateway/sidecar-ui/",
						MaxAge:   int(SidecarSessionTTL.Seconds()),
						HttpOnly: true,
						Secure:   IsHTTPSRequest(r),
						SameSite: http.SameSiteLaxMode,
					})
				}
			}
		}

		// 4. Path-scoped sidecar cookie for /gateway/sidecar-ui/ sub-resources.
		if (!ok || sess == nil) && isSidecarUI {
			if c, err := r.Cookie(SidecarSessionCookieName); err == nil {
				if sessTok := strings.TrimSpace(c.Value); sessTok != "" {
					if !CookieWriteCSRFOK(r) || (isWS && !CookieWSOriginOK(r)) {
						auditWarn("CSRF_REJECTED", "ip", ExtractClientIP(r), "path", path, "origin", r.Header.Get("Origin"))
						writeAuthError(w, http.StatusForbidden, "csrf_rejected", "forbidden: cross-origin cookie request rejected")
						return
					}
					sess, ok = sessions.ValidateSidecarSession(sessTok)
				}
			}
		}

		// 5. Standard user session (Authorization: Bearer or HttpOnly agy_sess cookie).
		if !ok || sess == nil {
			tok, viaCookie := ExtractSessionToken(r)
			if tok == "" {
				auditWarn("AUTH_FAILURE", "reason", "missing_session", "ip", ExtractClientIP(r), "path", path)
				writeAuthError(w, http.StatusUnauthorized, "unauthorized", "unauthorized: authentication required")
				return
			}
			if viaCookie {
				if isWS {
					if isConnectWSPrime {
						if !cookieConnectWSPrimeOriginOK(r) {
							auditWarn("CSRF_REJECTED", "ip", ExtractClientIP(r), "path", path, "origin", r.Header.Get("Origin"))
							writeAuthError(w, http.StatusForbidden, "csrf_rejected", "forbidden: cross-origin websocket cookie request rejected")
							return
						}
					} else if !CookieWSOriginOK(r) {
						auditWarn("CSRF_REJECTED", "ip", ExtractClientIP(r), "path", path, "origin", r.Header.Get("Origin"))
						writeAuthError(w, http.StatusForbidden, "csrf_rejected", "forbidden: cross-origin websocket cookie request rejected")
						return
					}
				} else if !isRawFile && !CookieWriteCSRFOK(r) {
					auditWarn("CSRF_REJECTED", "ip", ExtractClientIP(r), "path", path, "origin", r.Header.Get("Origin"))
					writeAuthError(w, http.StatusForbidden, "csrf_rejected", "forbidden: cross-origin cookie request rejected")
					return
				}
			}
			sess, ok = sessions.ValidateToken(tok)
			if viaCookie && !isWSUpgrade {
				cookieToken = tok
			}
		}

		if !ok || sess == nil {
			auditWarn("AUTH_FAILURE", "reason", "invalid_or_revoked_session", "ip", ExtractClientIP(r), "path", path)
			writeAuthError(w, http.StatusUnauthorized, "unauthorized", "unauthorized: invalid or expired session")
			return
		}

		// Live lookup against UsersStore ensures disabled users and permission edits apply immediately.
		user, exists := users.GetUserByID(sess.UserID)
		if !exists || !user.Enabled {
			auditWarn("AUTH_FAILURE", "reason", "user_disabled_or_missing", "user_id", sess.UserID, "ip", ExtractClientIP(r), "path", path)
			writeAuthError(w, http.StatusUnauthorized, "user_disabled", "account disabled or revoked")
			return
		}

		sessions.recordActivity(w, r, sess, cookieToken)
		principal := NewPrincipalFromUser(*user, sess.SessionID)
		ctx := attachPrincipalAndCompatDevice(r.Context(), principal, ExtractClientIP(r))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func attachPrincipalAndCompatDevice(ctx context.Context, p *Principal, ip string) context.Context {
	ctx = WithPrincipal(ctx, p)
	devID := p.SessionID
	if devID == "" {
		devID = p.UserID
	}
	compatDev := &PairedDevice{
		DeviceID:   devID,
		DeviceName: p.Username,
		Platform:   p.Role,
		CreatedAt:  time.Now(),
		LastSeenAt: time.Now(),
		LastSeenIP: ip,
	}
	return context.WithValue(ctx, DeviceContextKey, compatDev)
}

// Helper to ensure encoding/json stays available for any future response encoding.
var _ = json.Marshal
