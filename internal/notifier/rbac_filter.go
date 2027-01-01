package notifier

import (
	"errors"
	"strings"

	"antigravity-mobile/internal/auth"
)

// CascadeProjectResolver resolves a cascadeID (or cx_<threadId>) to its owning engine & project metadata
// so push fan-out can enforce per-user platform and project ACLs fail-closed.
type CascadeProjectResolver func(cascadeID, sourceNodeID string) (engine, projectID, projectPath string, rootPaths []string, ok bool)

// SetUsersStore attaches the v2.0.0 UsersStore across Notifier and all attached push channels
// (APNs, FCM, WebPush, LiveActivity) so every recipient is checked against live user ACLs.
func (n *Notifier) SetUsersStore(users *auth.UsersStore) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.usersStore = users
	apns := n.apns
	wp := n.webPush
	la := n.liveActivity
	senders := append([]NotificationSender(nil), n.senders...)
	n.mu.Unlock()

	if apns != nil {
		apns.SetUsersStore(users)
	}
	if wp != nil {
		wp.SetUsersStore(users)
	}
	if la != nil {
		la.SetUsersStore(users)
	}
	for _, s := range senders {
		if fcm, ok := s.(*FCMClient); ok && fcm != nil {
			fcm.SetUsersStore(users)
		}
	}
}

// SetProjectResolver registers an optional callback that maps cascadeID/sourceNodeID to project metadata
// when PushPayload does not already carry explicit ProjectID/ProjectPath fields.
func (n *Notifier) SetProjectResolver(fn CascadeProjectResolver) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.projectResolver = fn
	apns := n.apns
	wp := n.webPush
	la := n.liveActivity
	senders := append([]NotificationSender(nil), n.senders...)
	n.mu.Unlock()

	if apns != nil {
		apns.SetProjectResolver(fn)
	}
	if wp != nil {
		wp.SetProjectResolver(fn)
	}
	if la != nil {
		la.SetProjectResolver(fn)
	}
	for _, s := range senders {
		if fcm, ok := s.(*FCMClient); ok && fcm != nil {
			fcm.SetProjectResolver(fn)
		}
	}
}

// BindPushSessions reconciles registrations left over from previous runs,
// including sessions expired while offline and passwords reset via the CLI.
// Recheck ownership on every delivery as well, without waiting for the GC tick.
func (n *Notifier) BindPushSessions(sessions *auth.SessionStore) error {
	if n == nil || sessions == nil {
		return nil
	}
	n.mu.Lock()
	n.sessions = sessions
	ps, wp := n.pushStore, n.webPush
	n.mu.Unlock()

	var nativeErr, webErr error
	if ps != nil {
		ps.mu.Lock()
		ps.sessions = sessions
		before := len(ps.devices)
		for id, rec := range ps.devices {
			if rec == nil || !pushSessionActive(sessions, rec.UserID, rec.SessionID) {
				delete(ps.devices, id)
			}
		}
		if len(ps.devices) != before {
			nativeErr = ps.saveLocked()
		}
		ps.mu.Unlock()
	}
	if wp != nil {
		wp.mu.Lock()
		wp.sessions = sessions
		before := len(wp.subs)
		for id, sub := range wp.subs {
			if !pushSessionActive(sessions, sub.UserID, sub.SessionID) {
				delete(wp.subs, id)
			}
		}
		if len(wp.subs) != before {
			webErr = wp.saveSubsLocked()
		}
		wp.mu.Unlock()
	}
	return errors.Join(nativeErr, webErr)
}

func pushSessionActive(sessions *auth.SessionStore, uid, sid string) bool {
	if sessions == nil {
		return true
	}
	rec, ok := sessions.GetSession(sid)
	return ok && uid != "" && rec.UserID == uid
}

// PurgePushBySession removes all APNs/FCM device registrations and Web Push subscriptions
// bound to sessionID (wired into SessionStore revocation hooks).
func (n *Notifier) PurgePushBySession(sessionID string) {
	if n == nil || strings.TrimSpace(sessionID) == "" {
		return
	}
	n.mu.RLock()
	ps := n.pushStore
	wp := n.webPush
	n.mu.RUnlock()
	if ps != nil {
		ps.DeleteBySessionID(sessionID)
	}
	if wp != nil {
		wp.DeleteBySessionID(sessionID)
	}
}

// PurgePushByUser removes all APNs/FCM device registrations and Web Push subscriptions
// bound to userID (wired into SessionStore user revocation hooks).
func (n *Notifier) PurgePushByUser(userID string) {
	if n == nil || strings.TrimSpace(userID) == "" {
		return
	}
	n.mu.RLock()
	ps := n.pushStore
	wp := n.webPush
	n.mu.RUnlock()
	if ps != nil {
		ps.DeleteByUserID(userID)
	}
	if wp != nil {
		wp.DeleteByUserID(userID)
	}
}

// CanDeliverPushToUser evaluates live user existence, enabled status, admin-only flag,
// platform access, and project ACL before delivering a push notification to a device owned by userID.
func CanDeliverPushToUser(users *auth.UsersStore, resolver CascadeProjectResolver, userID string, payload PushPayload) bool {
	// Standalone/legacy tests without a UsersStore remain unrestricted.
	if users == nil {
		return true
	}
	uid := strings.TrimSpace(userID)
	if uid == "" {
		// Fail closed on unowned legacy tokens once UsersStore is active.
		return false
	}
	u, exists := users.GetUserByID(uid)
	if !exists || !u.Enabled {
		return false
	}
	if payload.UserAlertPrefs != nil {
		prefs := payload.UserAlertPrefs(uid)
		switch payload.Category {
		case "antigravity_complete", "antigravity_error":
			if !prefs.TaskCompletion {
				return false
			}
		case "antigravity_stall":
			if !prefs.TaskStall {
				return false
			}
		case "cache_miss":
			if !prefs.CacheMiss {
				return false
			}
		case "quota_alert":
			if !prefs.QuotaLow && !prefs.QuotaBonusReset && !prefs.QuotaAnomaly {
				return false
			}
		}
	}
	pr := auth.NewPrincipalFromUser(*u, "")
	if pr.IsAdmin() {
		return true
	}
	if payload.AdminOnly || payload.Category == "quota_alert" || payload.Category == "cache_miss" {
		return false
	}

	engine := strings.ToLower(strings.TrimSpace(payload.Engine))
	cid := strings.TrimSpace(payload.CascadeID)
	if cid == "" {
		cid = extractCascadeIDFromURL(payload.URL)
	}
	projectID := strings.TrimSpace(payload.ProjectID)
	projectPath := strings.TrimSpace(payload.ProjectPath)
	rootPaths := payload.RootPaths

	if (engine == "" || (projectID == "" && projectPath == "" && len(rootPaths) == 0)) && resolver != nil && cid != "" {
		if rEng, rPID, rPath, rRoots, ok := resolver(cid, payload.SourceNodeID); ok {
			if engine == "" {
				engine = rEng
			}
			if projectID == "" {
				projectID = rPID
			}
			if projectPath == "" {
				projectPath = rPath
			}
			if len(rootPaths) == 0 && len(rRoots) > 0 {
				rootPaths = rRoots
			}
		}
	}
	if engine == "" {
		if strings.HasPrefix(cid, "cx_") {
			engine = auth.EngineChatGPT
		} else if cid != "" {
			engine = auth.EngineAntigravity
		}
	}
	if engine != "" && !pr.CanAccessPlatform(engine) {
		return false
	}

	switch pr.Permissions.ProjectMode {
	case auth.ProjectModeAll:
		return true
	case auth.ProjectModeNone:
		return false
	default:
		// ProjectModeSelected: require verifiable project membership (fail closed if unknown).
		if projectID == "" && projectPath == "" && len(rootPaths) == 0 {
			return false
		}
		return pr.CanAccessProject(auth.NormalizeNodeID(payload.SourceNodeID), projectID, projectPath, rootPaths)
	}
}
