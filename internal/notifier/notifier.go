package notifier

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

const (
	cacheMissAlertMinStreak       = 3
	cacheMissAlertMinTokens int64 = 120000
	cacheMissAlertCooldown        = 1 * time.Hour
)

// PushPayload is the unified notification envelope dispatched across APNs and FCM channels.
type PushPayload struct {
	Title        string   `json:"title"`
	Body         string   `json:"body"`
	Icon         string   `json:"icon,omitempty"`
	Group        string   `json:"group,omitempty"`
	URL          string   `json:"url,omitempty"`
	Level        string   `json:"level,omitempty"` // "active", "timeSensitive", "passive"
	Sound        string   `json:"sound,omitempty"`
	Badge        int      `json:"badge,omitempty"`
	Category     string   `json:"category,omitempty"`
	CascadeID    string   `json:"cascade_id,omitempty"`
	EventID      string   `json:"event_id,omitempty"`
	SourceNodeID string   `json:"source_node_id,omitempty"`
	GatewayID    string   `json:"gateway_id,omitempty"`
	GatewayName  string   `json:"gateway_name,omitempty"`
	Silent       bool     `json:"silent,omitempty"`
	Action       string   `json:"action,omitempty"`
	Forwarded    bool     `json:"-"`
	Engine       string   `json:"-"` // "antigravity" | "chatgpt" | ""
	ProjectID    string   `json:"-"`
	ProjectPath  string   `json:"-"`
	RootPaths    []string `json:"-"`
	AdminOnly    bool     `json:"-"`
	// Localize optionally renders Title and Body for a specific device language ("zh"/"zh-Hant"/"en"/"ja"/"tr").
	// Ignored by JSON serialization and legacy senders that read Title/Body directly.
	Localize func(lang string) (title, body string) `json:"-"`
	// UserAlertPrefs optionally returns per-user alert category toggles for recipient-level filtering.
	UserAlertPrefs func(userID string) AlertPreferences `json:"-"`
}

// WebAlertEvent carries structured metadata (including business EventID and SourceNodeID)
// for real-time WebSocket alert fan-out without losing deduplication identity across nodes.
type WebAlertEvent struct {
	SourceNodeID string
	Kind         string
	CascadeID    string
	EventID      string
	Title        string
	Body         string
	Forwarded    bool
}

// NotificationSender defines the interface for dispatching notification payloads.
type NotificationSender interface {
	Send(ctx context.Context, payload PushPayload) error
}

type channelDeliveryFlight struct {
	done chan struct{}
	err  error
}

// Notifier dispatches alerts to push notification channels (APNs, FCM, etc.).
type Notifier struct {
	sessions           *auth.SessionStore
	mu                 sync.RWMutex
	cfg                config.NotificationConfig
	senders            []NotificationSender
	pushStore          *PushDeviceStore
	apns               *APNsRelayClient
	webPush            *WebPushClient
	liveActivity       *LiveActivityDispatcher
	dedup              *DedupCache
	channelReceipts    *DedupCache
	flightMu           sync.Mutex
	inFlightDeliveries map[string]*channelDeliveryFlight
	alertPrefs         *AlertPreferencesStore
	cacheMissAuditor   *CacheMissShadowAuditor
	gatewayID          string
	gatewayName        string
	hubRelaySender     NotificationSender
	hubLiveUpdate      func(details *proxy.TrajectoryDetails)
	hubLiveEnd         func(cascadeID, title, state string, totalSteps int)
	webAlertSink       func(kind, cascadeID, title, body string)
	webAlertEventSink  func(ev WebAlertEvent)
	usersStore         *auth.UsersStore
	projectResolver    CascadeProjectResolver
}

// NewNotifier creates an initialized Notifier instance with configured push senders (e.g. FCM).
// Native iOS APNs is attached via AttachAPNsClient.
func NewNotifier(cfg config.NotificationConfig) *Notifier {
	n := &Notifier{
		cfg:              cfg,
		dedup:            NewDedupCache(),
		channelReceipts:  NewDedupCacheWithCapacity(4000),
		alertPrefs:       NewAlertPreferencesStore(""),
		cacheMissAuditor: NewCacheMissShadowAuditor("", ""),
	}
	if cfg.FCMEnabled || (cfg.FCMServerKey != "" && cfg.FCMDeviceToken != "") {
		n.senders = append(n.senders, NewFCMClient(cfg))
	}
	return n
}

// NewNotifierWithSender creates an initialized Notifier instance with a custom sender.
func NewNotifierWithSender(cfg config.NotificationConfig, sender NotificationSender) *Notifier {
	return &Notifier{
		cfg:              cfg,
		senders:          []NotificationSender{sender},
		dedup:            NewDedupCache(),
		channelReceipts:  NewDedupCacheWithCapacity(4000),
		alertPrefs:       NewAlertPreferencesStore(""),
		cacheMissAuditor: NewCacheMissShadowAuditor("", ""),
	}
}

// SetCacheMissAuditor attaches a persistent background shadow auditor for prompt cache miss monitoring.
func (n *Notifier) SetCacheMissAuditor(auditor *CacheMissShadowAuditor) {
	if n == nil || auditor == nil {
		return
	}
	n.mu.Lock()
	n.cacheMissAuditor = auditor
	n.mu.Unlock()
}

// CacheMissAuditor returns the active cache-miss shadow auditor, if any.
func (n *Notifier) CacheMissAuditor() *CacheMissShadowAuditor {
	if n == nil {
		return nil
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.cacheMissAuditor
}

// IsCacheMissMonitoringActive reports whether prompt cache miss monitoring (shadow audit or live alert) is active.
func (n *Notifier) IsCacheMissMonitoringActive() bool {
	if n == nil {
		return false
	}
	switch CacheMissAlertMode() {
	case CacheMissModeShadow:
		return true
	case CacheMissModeLive:
		return n.AlertPreferences().CacheMiss
	default:
		return false
	}
}

// SetAlertPreferencesStore attaches a persistent preference store to the notifier.
func (n *Notifier) SetAlertPreferencesStore(store *AlertPreferencesStore) {
	if n == nil || store == nil {
		return
	}
	n.mu.Lock()
	n.alertPrefs = store
	n.mu.Unlock()
}

// AlertPreferences returns the active push alert category switches.
func (n *Notifier) AlertPreferences() AlertPreferences {
	if n == nil {
		return DefaultAlertPreferences()
	}
	n.mu.RLock()
	store := n.alertPrefs
	n.mu.RUnlock()
	if store == nil {
		return DefaultAlertPreferences()
	}
	return store.Get()
}

// AlertPreferencesForUser returns the per-user push alert preferences (falling back to global defaults).
func (n *Notifier) AlertPreferencesForUser(userID string) AlertPreferences {
	if n == nil {
		return DefaultAlertPreferences()
	}
	n.mu.RLock()
	store := n.alertPrefs
	n.mu.RUnlock()
	if store == nil {
		return DefaultAlertPreferences()
	}
	return store.GetForUser(userID)
}

// UpdateAlertPreferences applies a partial preference update and persists it.
func (n *Notifier) UpdateAlertPreferences(patch AlertPreferencesPatch) (AlertPreferences, error) {
	if n == nil {
		return DefaultAlertPreferences(), nil
	}
	n.mu.Lock()
	if n.alertPrefs == nil {
		n.alertPrefs = NewAlertPreferencesStore("")
	}
	store := n.alertPrefs
	n.mu.Unlock()
	return store.Update(patch)
}

// UpdateAlertPreferencesForUser updates per-user push alert preferences atomically.
func (n *Notifier) UpdateAlertPreferencesForUser(userID string, patch AlertPreferencesPatch) (AlertPreferences, error) {
	if n == nil {
		return DefaultAlertPreferences(), nil
	}
	n.mu.Lock()
	if n.alertPrefs == nil {
		n.alertPrefs = NewAlertPreferencesStore("")
	}
	store := n.alertPrefs
	n.mu.Unlock()
	return store.UpdateForUser(userID, patch)
}

// SetSender updates the notification sender (e.g. for testing or alternative channels).
func (n *Notifier) SetSender(sender NotificationSender) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.senders = []NotificationSender{sender}
}

// AddSender appends an additional notification sender to the dispatch chain.
func (n *Notifier) AddSender(sender NotificationSender) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.senders = append(n.senders, sender)
}

// Senders returns a snapshot of all active notification senders.
func (n *Notifier) Senders() []NotificationSender {
	n.mu.RLock()
	defer n.mu.RUnlock()
	cp := make([]NotificationSender, len(n.senders))
	copy(cp, n.senders)
	return cp
}

// UpdateFCMDeviceToken updates or registers an FCM client with the given Android registration token.
func (n *Notifier) UpdateFCMDeviceToken(token string) {
	n.UpdateFCMDeviceTokenWithLang(token, "")
}

// UpdateFCMDeviceTokenWithLang updates or registers an FCM client with the given Android registration token and language.
func (n *Notifier) UpdateFCMDeviceTokenWithLang(token, lang string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	token = strings.TrimSpace(token)
	if token == "" {
		return
	}
	for _, s := range n.senders {
		if fcm, ok := s.(*FCMClient); ok {
			fcm.SetDeviceToken(token)
			fcm.SetDeviceLang(lang)
			return
		}
	}
	// No FCM client currently registered, create and register one dynamically
	fcmCfg := n.cfg
	fcmCfg.FCMDeviceToken = token
	fcmCfg.FCMEnabled = true
	n.cfg.Enabled = true
	client := NewFCMClient(fcmCfg)
	client.SetDeviceLang(lang)
	n.senders = append(n.senders, client)
}

// UpdateFCMDeviceLang updates the preferred notification language on all registered FCM clients.
func (n *Notifier) UpdateFCMDeviceLang(lang string) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, s := range n.senders {
		if fcm, ok := s.(*FCMClient); ok {
			fcm.SetDeviceLang(lang)
		}
	}
}

// SetGatewayIdentity configures the stable gateway_id and display gateway_name attached to all outgoing pushes.
func (n *Notifier) SetGatewayIdentity(gatewayID, gatewayName string) {
	if n == nil {
		return
	}
	n.mu.Lock()
	gid := strings.TrimSpace(gatewayID)
	gname := strings.TrimSpace(gatewayName)
	n.gatewayID = gid
	n.gatewayName = gname
	la := n.liveActivity
	n.mu.Unlock()
	if la != nil {
		la.SetGatewayIdentity(gid, gname)
	}
}

// GatewayIdentity returns the configured (gatewayID, gatewayName).
func (n *Notifier) GatewayIdentity() (string, string) {
	if n == nil {
		return "", ""
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.gatewayID, n.gatewayName
}

// AttachPushStore attaches a persistent PushDeviceStore shared across APNs and multi-device FCM delivery.
func (n *Notifier) AttachPushStore(store *PushDeviceStore) {
	if n == nil || store == nil {
		return
	}
	n.mu.Lock()
	n.pushStore = store
	var fcmClient *FCMClient
	for _, s := range n.senders {
		if fc, ok := s.(*FCMClient); ok {
			fcmClient = fc
			break
		}
	}
	if fcmClient == nil && (n.cfg.FCMEnabled || store.HasFCMTargets()) {
		fcmCfg := n.cfg
		fcmCfg.FCMEnabled = true
		fcmClient = NewFCMClient(fcmCfg)
		fcmClient.SetUsersStore(n.usersStore)
		fcmClient.SetProjectResolver(n.projectResolver)
		fcmClient.SetPushStore(store)
		n.senders = append(n.senders, fcmClient)
		if store.HasFCMTargets() {
			n.cfg.Enabled = true
		}
	}
	n.mu.Unlock()
	if fcmClient != nil {
		fcmClient.SetPushStore(store)
	}
}

// PushStore returns the attached persistent PushDeviceStore, if any.
func (n *Notifier) PushStore() *PushDeviceStore {
	if n == nil {
		return nil
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	if n.pushStore != nil {
		return n.pushStore
	}
	if n.apns != nil {
		return n.apns.Store()
	}
	return nil
}

// UpsertFCMDevice registers or updates a paired Android device's FCM token and preferences in the multi-device store.
func (n *Notifier) UpsertFCMDevice(deviceID, token, lang string, notifEnabled *bool, showGatewayLabel *bool, gatewayLabel string) error {
	return n.UpsertFCMDeviceWithSounds(deviceID, token, lang, notifEnabled, showGatewayLabel, gatewayLabel, "", "", "")
}

// UpsertFCMDeviceWithSounds registers or updates a paired Android device's FCM token, notification
// opt-in/label preferences, and per-category sound preferences in the multi-device store.
// When token is empty (e.g. token_type == "preferences"), preferences for deviceID are updated
// in place without requiring a new FCM registration token.
func (n *Notifier) UpsertFCMDeviceWithSounds(
	deviceID, token, lang string,
	notifEnabled *bool,
	showGatewayLabel *bool,
	gatewayLabel string,
	soundComplete, soundAction, soundError string,
) error {
	cleanToken := strings.TrimSpace(token)

	n.mu.Lock()
	store := n.pushStore
	if store == nil && n.apns != nil {
		store = n.apns.Store()
		n.pushStore = store
	}
	if store == nil {
		store, _ = NewPushDeviceStore("")
		store.sessions = n.sessions
		n.pushStore = store
	}
	n.mu.Unlock()

	if cleanToken != "" {
		if err := store.UpsertFCMToken(deviceID, cleanToken, lang, notifEnabled); err != nil {
			return err
		}
	} else {
		if notifEnabled != nil {
			if err := store.UpdatePreferences(deviceID, notifEnabled, nil); err != nil {
				return err
			}
		}
		if strings.TrimSpace(lang) != "" {
			if err := store.UpdateLanguage(deviceID, lang); err != nil {
				return err
			}
		}
	}
	if soundComplete != "" || soundAction != "" || soundError != "" {
		if err := store.UpdateSoundPreferences(deviceID, soundComplete, soundAction, soundError); err != nil {
			return err
		}
	}
	if showGatewayLabel != nil || strings.TrimSpace(gatewayLabel) != "" {
		if err := store.UpdateGatewayLabel(deviceID, showGatewayLabel, gatewayLabel); err != nil {
			return err
		}
	}

	var fcmClient *FCMClient
	hasTargets := store.HasFCMTargets()
	n.mu.Lock()
	for _, s := range n.senders {
		if fc, ok := s.(*FCMClient); ok {
			fcmClient = fc
			break
		}
	}
	if fcmClient == nil && (cleanToken != "" || hasTargets) {
		fcmCfg := n.cfg
		fcmCfg.FCMEnabled = true
		n.cfg.Enabled = true
		fcmClient = NewFCMClient(fcmCfg)
		fcmClient.SetUsersStore(n.usersStore)
		fcmClient.SetProjectResolver(n.projectResolver)
		fcmClient.SetPushStore(store)
		n.senders = append(n.senders, fcmClient)
	} else if fcmClient != nil && (cleanToken != "" || hasTargets) {
		n.cfg.Enabled = true
	}
	n.mu.Unlock()

	if fcmClient != nil {
		fcmClient.SetPushStore(store)
		if cleanToken != "" {
			// Keep legacy single-token field updated as well for fallback diagnostics.
			fcmClient.SetDeviceToken(cleanToken)
			fcmClient.SetDeviceLang(lang)
		}
	}
	return nil
}

// UpdateFCMSoundPreferences updates per-category notification sound preferences for an Android device
// without requiring a new FCM registration token.
func (n *Notifier) UpdateFCMSoundPreferences(deviceID, soundComplete, soundAction, soundError string) error {
	store := n.PushStore()
	if store == nil {
		return nil
	}
	return store.UpdateSoundPreferences(deviceID, soundComplete, soundAction, soundError)
}

// AttachAPNsClient attaches an APNs relay client (and Live Activity dispatcher) for native iOS push delivery.
func (n *Notifier) AttachAPNsClient(client *APNsRelayClient, liveActivityEnabled bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.apns = client
	if client != nil {
		client.SetRedact(n.cfg.PushRedact)
		if n.pushStore == nil && client.Store() != nil {
			n.pushStore = client.Store()
		}
		la := NewLiveActivityDispatcher(client, liveActivityEnabled)
		la.SetGatewayIdentity(n.gatewayID, n.gatewayName)
		la.SetRedact(n.cfg.PushRedact)
		n.liveActivity = la
	} else {
		n.liveActivity = nil
	}
}

// Redacted reports whether strict push redaction (MGY_PUSH_REDACT / PUSH_REDACT / APNS_REDACT) is enabled.
func (n *Notifier) Redacted() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.cfg.PushRedact
}

// SetPushRedact updates strict push redaction dynamically across Notifier, APNs, Live Activity, and FCM senders.
func (n *Notifier) SetPushRedact(enabled bool) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.cfg.PushRedact = enabled
	apns := n.apns
	la := n.liveActivity
	senders := append([]NotificationSender(nil), n.senders...)
	n.mu.Unlock()
	if apns != nil {
		apns.SetRedact(enabled)
	}
	if la != nil {
		la.SetRedact(enabled)
	}
	for _, s := range senders {
		if fc, ok := s.(*FCMClient); ok {
			fc.SetRedact(enabled)
		}
	}
}

// APNsClient returns the attached APNs relay client, if any.
func (n *Notifier) APNsClient() *APNsRelayClient {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.apns
}

// AttachWebPushClient attaches a standard RFC 8030 VAPID Web Push client to this Notifier.
func (n *Notifier) AttachWebPushClient(client *WebPushClient) {
	if n == nil || client == nil {
		return
	}
	n.mu.Lock()
	n.webPush = client
	n.mu.Unlock()
}

// WebPushClient returns the attached Web Push client, if any.
func (n *Notifier) WebPushClient() *WebPushClient {
	if n == nil {
		return nil
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.webPush
}

// LiveActivity returns the Live Activity dispatcher, if any.
func (n *Notifier) LiveActivity() *LiveActivityDispatcher {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.liveActivity
}

// EnableHubRelay configures a node-side relay sink so alerts and Live Activity events
// generated by this node's Watcher are forwarded upstream to a Multigravity Hub.
func (n *Notifier) EnableHubRelay(
	sender NotificationSender,
	onLiveUpdate func(details *proxy.TrajectoryDetails),
	onLiveEnd func(cascadeID, title, state string, totalSteps int),
) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.hubRelaySender = sender
	n.hubLiveUpdate = onLiveUpdate
	n.hubLiveEnd = onLiveEnd
	n.mu.Unlock()
}

// EmitLiveUpdate forwards a live trajectory snapshot to the local Live Activity dispatcher
// and, if configured, to the upstream Hub relay hook.
func (n *Notifier) EmitLiveUpdate(details *proxy.TrajectoryDetails) {
	if n == nil || details == nil {
		return
	}
	n.mu.RLock()
	la := n.liveActivity
	hook := n.hubLiveUpdate
	n.mu.RUnlock()
	if la != nil && la.IsActive() {
		la.EnqueueLatest(details)
	}
	if hook != nil {
		snap := *details
		hook(&snap)
	}
}

// EmitLiveEnd notifies the local Live Activity dispatcher and any upstream Hub relay hook
// that a session has ended.
func (n *Notifier) EmitLiveEnd(ctx context.Context, cascadeID, title, state string, totalSteps int) {
	if n == nil {
		return
	}
	n.mu.RLock()
	la := n.liveActivity
	hook := n.hubLiveEnd
	n.mu.RUnlock()
	if la != nil && la.IsActive() {
		la.EndSession(ctx, cascadeID, title, state, totalSteps)
	}
	if hook != nil {
		hook(cascadeID, title, state, totalSteps)
	}
}

// DispatchForwardedPush delivers a push notification relayed from a remote LAN node
// through this Hub's paired APNs/FCM/WebPush senders, tagging it with the Hub's gateway identity
// while marking payload.Forwarded so WebAlertEventSink and Hub local-echo credits prevent duplicate broadcasts.
func (n *Notifier) DispatchForwardedPush(ctx context.Context, payload PushPayload) error {
	if n == nil || !n.IsEnabled() {
		return nil
	}
	payload.SourceNodeID = strings.TrimSpace(payload.SourceNodeID)
	if strings.EqualFold(payload.SourceNodeID, "local") {
		payload.SourceNodeID = "local"
	}
	payload.CascadeID = strings.TrimSpace(payload.CascadeID)
	payload.EventID = strings.TrimSpace(payload.EventID)
	if payload.SourceNodeID == "" && (payload.CascadeID != "" || len(ExtractPushURLNodeValues(payload.URL)) != 0) {
		return fmt.Errorf("verified source node required for forwarded push")
	}
	payload.Forwarded = true
	n.mu.RLock()
	hubGWID := n.gatewayID
	hubGWName := n.gatewayName
	n.mu.RUnlock()
	if hubGWID != "" {
		payload.GatewayID = hubGWID
	}
	if payload.CascadeID != "" && strings.TrimSpace(payload.GatewayID) == "" {
		return fmt.Errorf("verified gateway required for forwarded push")
	}
	if payload.GatewayName == "" {
		payload.GatewayName = hubGWName
	}

	fwdKey := ""
	if strings.TrimSpace(payload.EventID) != "" {
		fwdKey = fmt.Sprintf("fwd:%s:%s:%s:%s:%s",
			strings.TrimSpace(payload.GatewayID),
			strings.TrimSpace(payload.SourceNodeID),
			strings.TrimSpace(payload.Category),
			strings.TrimSpace(payload.CascadeID),
			strings.TrimSpace(payload.EventID),
		)
	}
	return n.sendToAllWithKey(ctx, fwdKey, payload)
}

// HasLiveActivityTargets reports whether at least one iOS device is subscribed to Live Activity pushes
// or a Hub relay hook is active to forward Live Activity updates upstream.
func (n *Notifier) HasLiveActivityTargets() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	la := n.liveActivity
	hasHook := n.hubLiveUpdate != nil
	n.mu.RUnlock()
	return (la != nil && la.IsActive()) || hasHook
}

// CanActivateDynamically reports whether this Notifier can receive device push registrations at runtime
// (e.g. APNs iOS or FCM Android clients pairing after gateway startup).
func (n *Notifier) CanActivateDynamically() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.apns != nil || n.webPush != nil || n.pushStore != nil || n.hubRelaySender != nil
}

// SetWebAlertSink registers a callback invoked with verified non-silent task alerts
// ("done", "action", "error") for real-time Desktop Web browser notifications.
func (n *Notifier) SetWebAlertSink(fn func(kind, cascadeID, title, body string)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.webAlertSink = fn
	n.mu.Unlock()
}

// SetWebAlertEventSink registers a structured callback carrying SourceNodeID and EventID
// alongside Kind/CascadeID/Title/Body for precise cross-node WebSocket alert deduplication.
func (n *Notifier) SetWebAlertEventSink(fn func(ev WebAlertEvent)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.webAlertEventSink = fn
	n.mu.Unlock()
}

// HasWebAlertEventSink reports whether a structured WebAlertEventSink (which filters Forwarded echoes)
// is attached to this Notifier.
func (n *Notifier) HasWebAlertEventSink() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	has := n.webAlertEventSink != nil
	n.mu.RUnlock()
	return has
}

// IsEnabled reports whether notifications are actively configured and ready to send.
func (n *Notifier) IsEnabled() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	if n.hubRelaySender != nil || n.webAlertSink != nil || n.webAlertEventSink != nil {
		return true
	}
	if n.cfg.Enabled && len(n.senders) > 0 {
		return true
	}
	if n.pushStore != nil && n.pushStore.HasFCMTargets() && len(n.senders) > 0 {
		return true
	}
	if n.webPush != nil && n.webPush.HasSubscriptions() {
		return true
	}
	return n.apns != nil && n.apns.HasAlertTargets()
}

func unescapePushQueryToken(raw string, maxPasses int) string {
	cur := raw
	for i := 0; i < maxPasses && strings.Contains(cur, "%"); i++ {
		next, err := url.QueryUnescape(cur)
		if err != nil || next == cur {
			break
		}
		cur = next
	}
	return cur
}

func isPushNodeParamKey(k string) bool {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "node", "mgy_node", "nodeid", "node_id":
		return true
	default:
		return false
	}
}

func isPushGatewayParamKey(k string) bool {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "gw", "gateway_id", "gatewayid":
		return true
	default:
		return false
	}
}

// ExtractPushURLNodeValues returns all distinct non-empty node routing parameter values
// (including node, mgy_node, nodeId, node_id, and percent-encoded keys like mgy%5Fnode) from rawURL.
func ExtractPushURLNodeValues(rawURL string) []string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.RawQuery == "" {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	for _, seg := range strings.Split(parsed.RawQuery, "&") {
		if seg == "" {
			continue
		}
		rawK, rawV, _ := strings.Cut(seg, "=")
		k := unescapePushQueryToken(rawK, 2)
		if !isPushNodeParamKey(k) {
			continue
		}
		uv := unescapePushQueryToken(rawV, 2)
		for _, part := range strings.Split(uv, ",") {
			nid := strings.TrimSpace(part)
			if nid == "" {
				continue
			}
			if strings.EqualFold(nid, "local") {
				nid = "local"
			}
			if !seen[nid] {
				seen[nid] = true
				out = append(out, nid)
			}
		}
	}
	return out
}

func extractPushURLGatewayValues(rawURL string) []string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.RawQuery == "" {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	for _, seg := range strings.Split(parsed.RawQuery, "&") {
		if seg == "" {
			continue
		}
		rawK, rawV, _ := strings.Cut(seg, "=")
		k := unescapePushQueryToken(rawK, 2)
		if !isPushGatewayParamKey(k) {
			continue
		}
		uv := unescapePushQueryToken(rawV, 2)
		for _, part := range strings.Split(uv, ",") {
			gw := strings.TrimSpace(part)
			if gw != "" && !seen[gw] {
				seen[gw] = true
				out = append(out, gw)
			}
		}
	}
	return out
}

// RewriteCanonicalPushURL strips stale/conflicting node & gateway query aliases (node, mgy_node,
// nodeId, node_id, gw, gateway_id, gatewayId, including percent-encoded variants) and stamps the
// authoritative sourceNodeID (including "local") and gatewayID.
func RewriteCanonicalPushURL(rawURL, gatewayID, sourceNodeID string) string {
	rawURL = strings.TrimSpace(rawURL)
	gatewayID = strings.TrimSpace(gatewayID)
	sourceNodeID = strings.TrimSpace(sourceNodeID)
	if strings.EqualFold(sourceNodeID, "local") {
		sourceNodeID = "local"
	}
	if rawURL == "" {
		return rawURL
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	urlNodes := ExtractPushURLNodeValues(rawURL)
	urlGWs := extractPushURLGatewayValues(rawURL)
	if gatewayID == "" && sourceNodeID == "" && len(urlNodes) <= 1 && len(urlGWs) <= 1 {
		return rawURL
	}

	stripNodes := sourceNodeID != "" || len(urlNodes) > 1
	stripGWs := gatewayID != "" || len(urlGWs) > 1

	var segs []string
	if parsed.RawQuery != "" {
		segs = strings.Split(parsed.RawQuery, "&")
	}
	changed := false
	outSegs := make([]string, 0, len(segs)+2)
	for _, seg := range segs {
		if seg == "" {
			changed = true
			continue
		}
		rawK, _, _ := strings.Cut(seg, "=")
		k := unescapePushQueryToken(rawK, 2)
		if stripNodes && isPushNodeParamKey(k) {
			changed = true
			continue
		}
		if stripGWs && isPushGatewayParamKey(k) {
			changed = true
			continue
		}
		outSegs = append(outSegs, seg)
	}
	if sourceNodeID != "" {
		outSegs = append(outSegs, "node="+url.QueryEscape(sourceNodeID))
		changed = true
	}
	if gatewayID != "" {
		outSegs = append(outSegs, "gw="+url.QueryEscape(gatewayID))
		changed = true
	}
	if !changed {
		return rawURL
	}
	parsed.RawQuery = strings.Join(outSegs, "&")
	return parsed.String()
}

func rewritePushRoutingQueryParams(rawURL, gatewayID, sourceNodeID string) string {
	return RewriteCanonicalPushURL(rawURL, gatewayID, sourceNodeID)
}

func channelReceiptKey(deliveryKey, channelID string) string {
	return deliveryKey + "\x00" + channelID
}

func deliveryKeyForPayload(dedupKey string, payload PushPayload) string {
	if k := strings.TrimSpace(dedupKey); k != "" {
		return k
	}
	if evID := strings.TrimSpace(payload.EventID); evID != "" {
		return fmt.Sprintf("ev:%s:%s:%s:%s:%s",
			strings.TrimSpace(payload.GatewayID),
			strings.TrimSpace(payload.SourceNodeID),
			strings.TrimSpace(payload.Category),
			strings.TrimSpace(payload.CascadeID),
			evID,
		)
	}
	return ""
}

// The watcher observes an end-of-turn transition only once. Retry a failed
// connection inside the per-target receipt, never by replaying the whole fan-out.
// Other errors (including a joined error, EOF, or a lost HTTP response) do not
// establish non-delivery and must not trigger an automatic replay.
type terminalDeliveryKey struct{}

func terminalDeliveryContext() context.Context {
	return context.WithValue(context.Background(), terminalDeliveryKey{}, true)
}

func isTerminalDelivery(ctx context.Context) bool {
	return ctx.Value(terminalDeliveryKey{}) == true
}

func failedBeforePushConnection(err error) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if op, ok := err.(*net.OpError); ok {
			return op.Op == "dial"
		}
	}
	return false
}

func (n *Notifier) deliverChannelOnce(
	ctx context.Context,
	receiptKey string,
	receiptTTL time.Duration,
	fn func() error,
) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if receiptKey == "" || n == nil {
		return fn()
	}

	n.flightMu.Lock()
	if n.channelReceipts != nil && n.channelReceipts.IsNotified(receiptKey, receiptTTL) {
		n.flightMu.Unlock()
		return nil
	}
	if n.inFlightDeliveries == nil {
		n.inFlightDeliveries = make(map[string]*channelDeliveryFlight)
	}
	if existing, busy := n.inFlightDeliveries[receiptKey]; busy {
		n.flightMu.Unlock()
		select {
		case <-existing.done:
			return existing.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	flight := &channelDeliveryFlight{done: make(chan struct{})}
	n.inFlightDeliveries[receiptKey] = flight
	n.flightMu.Unlock()

	var sendErr error
	panicked := true
	defer func() {
		if panicked {
			n.flightMu.Lock()
			flight.err = fmt.Errorf("notification sender panicked")
			delete(n.inFlightDeliveries, receiptKey)
			close(flight.done)
			n.flightMu.Unlock()
		}
	}()
	sendErr = fn()
	if isTerminalDelivery(ctx) && failedBeforePushConnection(sendErr) {
		select {
		case <-ctx.Done():
			sendErr = ctx.Err()
		case <-time.After(700 * time.Millisecond):
			sendErr = fn()
		}
	}
	panicked = false

	n.flightMu.Lock()
	if sendErr == nil && n.channelReceipts != nil {
		n.channelReceipts.Record(receiptKey)
	}
	flight.err = sendErr
	delete(n.inFlightDeliveries, receiptKey)
	close(flight.done)
	n.flightMu.Unlock()
	return sendErr
}

type deliveryReceiptContextKey struct{}
type deliveryReceipt struct {
	notifier *Notifier
	event    string
	ttl      time.Duration
}

// fanOutPush records success per stable target. Sender order changes when a
// device registers at runtime. Never persist the token or endpoint in a key.
func fanOutPush[T any](ctx context.Context, channel string, targets []T, identity func(T) string, send func(T) error) error {
	receipt, _ := ctx.Value(deliveryReceiptContextKey{}).(deliveryReceipt)
	errs := make([]error, len(targets))
	var wg sync.WaitGroup
	for i, target := range targets {
		wg.Add(1)
		go func(i int, t T) {
			defer wg.Done()
			if receipt.notifier == nil || receipt.event == "" {
				errs[i] = send(t)
				return
			}
			key := channelReceiptKey(receipt.event, fmt.Sprintf("%s:%x", channel, sha256.Sum256([]byte(identity(t)))))
			errs[i] = receipt.notifier.deliverChannelOnce(ctx, key, receipt.ttl, func() error { return send(t) })
		}(i, target)
	}
	wg.Wait()
	return errors.Join(errs...)
}

// sendToAll dispatches payload to all active notification senders in parallel.
func (n *Notifier) sendToAll(ctx context.Context, payload PushPayload) error {
	return n.sendToAllWithKey(ctx, "", payload)
}

func (n *Notifier) sendToAllWithKey(ctx context.Context, dedupKey string, payload PushPayload) error {
	if ctx == nil {
		ctx = context.Background()
	}
	payload.Title = SanitizePushText(payload.Title)
	payload.Body = SanitizePushText(payload.Body)
	if payload.UserAlertPrefs == nil {
		payload.UserAlertPrefs = n.AlertPreferencesForUser
	}

	n.mu.RLock()
	gwID := n.gatewayID
	gwName := n.gatewayName
	redacted := n.cfg.PushRedact
	webSink := n.webAlertSink
	webEventSink := n.webAlertEventSink
	senders := make([]NotificationSender, 0, len(n.senders)+1)
	if n.cfg.Enabled || (n.pushStore != nil && n.pushStore.HasFCMTargets()) {
		senders = append(senders, n.senders...)
	}
	if n.apns != nil && n.apns.HasAlertTargets() {
		senders = append(senders, n.apns)
	}
	if n.webPush != nil && n.webPush.HasSubscriptions() {
		senders = append(senders, n.webPush)
	}
	if n.hubRelaySender != nil {
		senders = append(senders, n.hubRelaySender)
	}
	n.mu.RUnlock()

	if (payload.Forwarded || payload.GatewayID == "") && gwID != "" {
		payload.GatewayID = gwID
	}
	if !payload.Forwarded {
		if strings.EqualFold(strings.TrimSpace(payload.SourceNodeID), "local") {
			payload.SourceNodeID = "local"
		} else if strings.TrimSpace(payload.SourceNodeID) == "" && gwID != "" && strings.TrimSpace(payload.CascadeID) != "" {
			payload.SourceNodeID = "local"
		}
	}
	if redacted {
		payload.GatewayName = ""
		if payload.Forwarded {
			payload.Title, payload.Body, payload.Localize = "", "", nil
			if !payload.Silent {
				category := payload.Category
				payload.Localize = func(lang string) (string, string) {
					return RedactedForwardedText(category, lang)
				}
				payload.Title, payload.Body = payload.Localize("")
			}
		}
	} else if payload.GatewayName == "" {
		payload.GatewayName = gwName
	}
	// A forwarded link may be stale, empty, or not even parseable. Rebuild it
	// from the authenticated source instead of trying to salvage routing fields.
	if payload.Forwarded && payload.CascadeID != "" && payload.SourceNodeID != "" {
		payload.URL = webPushWorkbenchOpenURLWithRouting(payload.CascadeID, payload.SourceNodeID, payload.GatewayID)
	} else if payload.URL != "" {
		payload.URL = RewriteCanonicalPushURL(payload.URL, payload.GatewayID, payload.SourceNodeID)
	}

	dKey := deliveryKeyForPayload(dedupKey, payload)
	const receiptTTL = 2 * time.Hour

	hasWebSink := webEventSink != nil || webSink != nil
	if hasWebSink && !payload.Silent {
		var webKind string
		switch payload.Category {
		case "antigravity_complete":
			webKind = "done"
		case "antigravity_action", "antigravity_action_high", "antigravity_proceed":
			webKind = "action"
		case "antigravity_error", "antigravity_stall":
			webKind = "error"
		}
		if webKind != "" {
			var webReceiptKey string
			if dKey != "" {
				webReceiptKey = channelReceiptKey(dKey, "websink")
			}
			_ = n.deliverChannelOnce(ctx, webReceiptKey, receiptTTL, func() error {
				if webEventSink != nil {
					webEventSink(WebAlertEvent{
						SourceNodeID: strings.TrimSpace(payload.SourceNodeID),
						Kind:         webKind,
						CascadeID:    payload.CascadeID,
						EventID:      strings.TrimSpace(payload.EventID),
						Title:        payload.Title,
						Body:         payload.Body,
						Forwarded:    payload.Forwarded,
					})
				} else if webSink != nil {
					webSink(webKind, payload.CascadeID, payload.Title, payload.Body)
				}
				return nil
			})
		}
	}

	if len(senders) == 0 {
		if hasWebSink || payload.Forwarded {
			return nil
		}
		return fmt.Errorf("no notification senders configured")
	}

	var wg sync.WaitGroup
	errCh := make(chan error, len(senders))

	for _, s := range senders {
		chID := fmt.Sprintf("sender:%T:%p", s, s)
		var rKey string
		if dKey != "" {
			rKey = channelReceiptKey(dKey, chID)
		}
		wg.Add(1)
		go func(sender NotificationSender, receiptKey string) {
			defer wg.Done()
			var err error
			switch sender.(type) {
			case *APNsRelayClient, *FCMClient, *WebPushClient:
				// A fan-out can partially succeed. Only individual targets own receipts.
				err = sender.Send(context.WithValue(ctx, deliveryReceiptContextKey{}, deliveryReceipt{n, dKey, receiptTTL}), payload)
			default:
				err = n.deliverChannelOnce(ctx, receiptKey, receiptTTL, func() error { return sender.Send(ctx, payload) })
			}
			if err != nil {
				errCh <- err
			}
		}(s, rKey)
	}

	wg.Wait()
	close(errCh)

	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		if len(errs) == len(senders) {
			return fmt.Errorf("all notification senders failed: %w", errs[0])
		}
		return fmt.Errorf("partial notification senders failed (%d/%d): %w", len(errs), len(senders), errs[0])
	}
	return nil
}

// Dedup returns the deduplication cache.
func (n *Notifier) Dedup() *DedupCache {
	return n.dedup
}

// NotifyAction sends a high-priority alert when the agent requires user permission or answers.
func (n *Notifier) NotifyAction(cascadeID, title string, pi *proxy.PendingInteraction) error {
	if !n.IsEnabled() || pi == nil || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("action:%s:%d:%s", cascadeID, pi.StepIndex, pi.Type)
	if !n.dedup.TryNotify(dedupKey, 2*time.Hour) {
		return nil
	}

	piCopy := *pi
	if pi.WorkflowApproval != nil {
		wa := *pi.WorkflowApproval
		piCopy.WorkflowApproval = &wa
	}
	if pi.ApprovalPreview != nil {
		ap := *pi.ApprovalPreview
		piCopy.ApprovalPreview = &ap
	}
	cleanSessionTitle := SanitizePushText(title)
	isHighRisk := piCopy.ApprovalPreview != nil && piCopy.ApprovalPreview.RiskLevel == "high" && piCopy.Type != "ask_question"
	redacted := n.Redacted()
	buildActionCopy := func(lang string) (string, string) {
		nt := msgTitleApprovalFor(lang)
		var nb string
		redactedKind := piCopy.Type
		switch piCopy.Type {
		case "workflow_approval":
			nt = msgTitleWorkflowApprovalFor(lang)
			if !redacted {
				if piCopy.WorkflowApproval != nil && piCopy.WorkflowApproval.Description != "" {
					nb = msgBodyWorkflowDescFor(lang, truncateString(SanitizePushText(piCopy.WorkflowApproval.Description), 90))
				} else {
					nb = msgBodyWorkflowTitleFor(lang, truncateString(SanitizePushText(piCopy.Title), 90))
				}
			}
		case "permission":
			actionLower := strings.ToLower(piCopy.Action)
			if strings.Contains(actionLower, "command") || strings.Contains(actionLower, "run") {
				redactedKind = "command"
				if !redacted {
					nb = msgBodyCommandFor(lang, truncateString(SanitizePushText(piCopy.Target), 90))
				}
			} else if strings.Contains(actionLower, "write") || strings.Contains(actionLower, "edit") {
				redactedKind = "file"
				if !redacted {
					nb = msgBodyWriteFileFor(lang, truncateString(SanitizePushText(piCopy.Target), 90))
				}
			} else if strings.Contains(actionLower, "read") {
				redactedKind = "file"
				if !redacted {
					nb = msgBodyReadFileFor(lang, truncateString(SanitizePushText(piCopy.Target), 90))
				}
			} else if !redacted {
				if piCopy.Description != "" {
					nb = msgBodyApprovalFor(lang, truncateString(SanitizePushText(piCopy.Description), 90))
				} else {
					nb = msgBodyGenericActionFor(lang, SanitizePushText(piCopy.Action), truncateString(SanitizePushText(piCopy.Target), 90))
				}
			}
		case "ask_question":
			nt = msgTitleQuestionFor(lang)
			if !redacted {
				nb = msgBodyQuestionFor(lang, truncateString(SanitizePushText(piCopy.Title), 90))
			}
		case "run_command":
			nt = msgTitleRunCommandFor(lang)
			if !redacted {
				nb = msgBodyCommandFor(lang, truncateString(SanitizePushText(piCopy.Target), 90))
			}
		case "file_permission":
			nt = msgTitleFileAccessFor(lang)
			if !redacted {
				nb = msgBodyAccessFileFor(lang, truncateString(SanitizePushText(piCopy.Target), 90))
			}
		default:
			if !redacted {
				nb = msgBodyWaitingFor(lang, truncateString(SanitizePushText(piCopy.Title), 90))
			}
		}
		if isHighRisk {
			nt = msgTitleHighRiskApprovalFor(lang)
		}
		if redacted {
			return nt, msgRedactedActionBodyFor(lang, redactedKind, isHighRisk)
		}
		if cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
			nb = formatSessionPrefixFor(lang, truncateString(cleanSessionTitle, 60), nb)
		}
		return nt, nb
	}

	category := "antigravity_action"
	if isHighRisk {
		category = "antigravity_action_high"
	}
	notifTitle, notifBody := buildActionCopy("")

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s?action=review", cascadeID),
		Level:     "timeSensitive",
		Sound:     n.cfg.SoundAction,
		Category:  category,
		CascadeID: cascadeID,
		EventID:   fmt.Sprintf("action:%d:%s", pi.StepIndex, pi.Type),
		Localize:  buildActionCopy,
	}

	if err := n.sendToAllWithKey(context.Background(), dedupKey, payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyProceed sends an alert when an implementation plan has completed and waits for Proceed.
func (n *Notifier) NotifyProceed(cascadeID, title string, totalSteps int) error {
	if !n.IsEnabled() || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("proceed:%s:%d", cascadeID, totalSteps)
	if !n.dedup.TryNotify(dedupKey, 2*time.Hour) {
		return nil
	}

	redacted := n.Redacted()
	buildProceedCopy := func(lang string) (string, string) {
		if redacted {
			return msgTitleProceedFor(lang), msgRedactedProceedBodyFor(lang, totalSteps)
		}
		displayTitle := title
		if displayTitle == "" || displayTitle == MsgUntitledSession {
			displayTitle = msgDefaultPlanFor(lang)
		}
		return msgTitleProceedFor(lang), msgBodyProceedFor(lang, displayTitle)
	}
	notifTitle, notifBody := buildProceedCopy("")

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "timeSensitive",
		Sound:     n.cfg.SoundAction,
		Category:  "antigravity_proceed",
		CascadeID: cascadeID,
		EventID:   fmt.Sprintf("proceed:%d", totalSteps),
		Localize:  buildProceedCopy,
	}

	if err := n.sendToAllWithKey(context.Background(), dedupKey, payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyDismissApproval sends a silent background push instructing paired mobile clients
// to clear already-delivered approval/proceed banners for cascadeID after resolution on desktop or another device.
func (n *Notifier) NotifyDismissApproval(cascadeID, dismissKey string) error {
	cascadeID = strings.TrimSpace(cascadeID)
	if !n.IsEnabled() || cascadeID == "" {
		return nil
	}

	keySuffix := strings.TrimSpace(dismissKey)
	if keySuffix == "" {
		keySuffix = "latest"
	}
	dedupKey := fmt.Sprintf("dismiss:%s:%s", cascadeID, keySuffix)
	if !n.dedup.TryNotify(dedupKey, 2*time.Hour) {
		return nil
	}

	payload := PushPayload{
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Category:  "dismiss_approval",
		CascadeID: cascadeID,
		EventID:   fmt.Sprintf("dismiss:%s", keySuffix),
		Silent:    true,
		Action:    "dismiss_approval",
	}

	if err := n.sendToAllWithKey(context.Background(), dedupKey, payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyCompleted sends a notification when a cascade completes all steps successfully.
func (n *Notifier) NotifyCompleted(cascadeID, title string, totalSteps int) error {
	if !n.IsEnabled() || !n.AlertPreferences().TaskCompletion || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("done:%s:%d", cascadeID, totalSteps)
	if !n.dedup.TryNotify(dedupKey, 2*time.Hour) {
		return nil
	}

	redacted := n.Redacted()
	buildCompletedCopy := func(lang string) (string, string) {
		if redacted {
			return msgTitleCompletedFor(lang), msgRedactedCompletedBodyFor(lang, totalSteps)
		}
		displayTitle := title
		if displayTitle == "" || displayTitle == MsgUntitledSession {
			displayTitle = msgDefaultTaskFor(lang)
		}
		return msgTitleCompletedFor(lang), msgBodyCompletedFor(lang, displayTitle, totalSteps)
	}
	notifTitle, notifBody := buildCompletedCopy("")

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "active",
		Sound:     n.cfg.SoundComplete,
		Category:  "antigravity_complete",
		CascadeID: cascadeID,
		EventID:   fmt.Sprintf("done:%d", totalSteps),
		Localize:  buildCompletedCopy,
	}

	if err := n.sendToAllWithKey(terminalDeliveryContext(), dedupKey, payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyFailed sends a notification when a cascade fails or terminates abnormally.
func (n *Notifier) NotifyFailed(cascadeID, title string, totalSteps int) error {
	if !n.IsEnabled() || !n.AlertPreferences().TaskCompletion || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("fail:%s:%d", cascadeID, totalSteps)
	if !n.dedup.TryNotify(dedupKey, 2*time.Hour) {
		return nil
	}

	redacted := n.Redacted()
	buildFailedCopy := func(lang string) (string, string) {
		if redacted {
			return msgTitleFailedFor(lang), msgRedactedFailedBodyFor(lang)
		}
		displayTitle := title
		if displayTitle == "" || displayTitle == MsgUntitledSession {
			displayTitle = msgDefaultTaskFor(lang)
		}
		return msgTitleFailedFor(lang), msgBodyFailedFor(lang, displayTitle)
	}
	notifTitle, notifBody := buildFailedCopy("")

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "timeSensitive",
		Sound:     "failure",
		Category:  "antigravity_error",
		CascadeID: cascadeID,
		EventID:   fmt.Sprintf("fail:%d", totalSteps),
		Localize:  buildFailedCopy,
	}

	if err := n.sendToAllWithKey(terminalDeliveryContext(), dedupKey, payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyCockpitAlert sends a notification when Cockpit Tools fails to respond after launch retries.
func (n *Notifier) NotifyCockpitAlert(title, message string) error {
	rawTitle, rawMessage := title, message
	return n.notifyCockpitAlert(func(lang string, redacted bool) (string, string) {
		if redacted {
			return msgTitleCockpitOfflineFor(lang), msgRedactedCockpitBodyFor(lang)
		}
		t := rawTitle
		if t == "" {
			t = msgTitleCockpitOfflineFor(lang)
		}
		m := rawMessage
		if m == "" {
			m = msgBodyCockpitOfflineFor(lang)
		}
		return t, m
	})
}

// NotifyCockpitStatus sends a per-device localized notification when Cockpit Tools is offline or timing out.
func (n *Notifier) NotifyCockpitStatus(port int, timedOut bool) error {
	if port <= 0 {
		port = 18081
	}
	return n.notifyCockpitAlert(func(lang string, redacted bool) (string, string) {
		if redacted {
			if timedOut {
				return msgTitleCockpitTimeoutFor(lang), msgRedactedCockpitBodyFor(lang)
			}
			return msgTitleCockpitOfflineFor(lang), msgRedactedCockpitBodyFor(lang)
		}
		if timedOut {
			return msgTitleCockpitTimeoutFor(lang), msgBodyCockpitTimeoutPortFor(lang, port)
		}
		return msgTitleCockpitOfflineFor(lang), msgBodyCockpitOfflinePortFor(lang, port)
	})
}

// Each cooldown starts a new reminder. A retry within that cycle keeps
// its event ID so already successful devices (including behind a Hub) skip it.
func (n *Notifier) sendReminder(key string, cooldown time.Duration, payload PushPayload) error {
	started, ok := n.dedup.reserveReminder(key, cooldown)
	if !ok {
		return nil
	}
	payload.EventID = fmt.Sprintf("reminder:%d", started.UnixNano())
	if err := n.sendToAllWithKey(context.Background(), key+":"+payload.EventID, payload); err != nil {
		n.dedup.retryReminder(key, started)
		return err
	}
	return nil
}

func (n *Notifier) notifyCockpitAlert(build func(lang string, redacted bool) (string, string)) error {
	if !n.IsEnabled() {
		return nil
	}

	dedupKey := "cockpit:offline"

	redacted := n.Redacted()
	buildCockpitCopy := func(lang string) (string, string) {
		return build(lang, redacted)
	}
	notifTitle, notifBody := buildCockpitCopy("")

	payload := PushPayload{
		Title:    notifTitle,
		Body:     notifBody,
		Icon:     n.cfg.IconURL,
		Group:    n.cfg.Group,
		Level:    "timeSensitive",
		Sound:    "failure",
		Category: "cockpit_alert",
		Localize: buildCockpitCopy,
	}

	return n.sendReminder(dedupKey, time.Hour, payload)
}

// NotifyQuotaAlert pushes a low-quota alert. key identifies the (account, reset cycle) so a flaky sender retry
// cannot double-send; the alerter itself already guarantees one push per level per cycle.
func (n *Notifier) NotifyQuotaAlert(key, title, body string, critical bool) error {
	level := "warn"
	if critical {
		level = "critical"
	}
	return n.notifyQuotaAlertWithLevel(level, key, title, body, critical, nil)
}

func (n *Notifier) notifyQuotaAlert(key, title, body string, critical bool, localize func(lang string) (string, string)) error {
	level := "warn"
	if critical {
		level = "critical"
	}
	return n.notifyQuotaAlertWithLevel(level, key, title, body, critical, localize)
}

func (n *Notifier) notifyQuotaAlertWithLevel(level, key, title, body string, critical bool, localize func(lang string) (string, string)) error {
	if !n.IsEnabled() {
		return nil
	}
	dedupKey := "quota:" + key
	if critical {
		dedupKey += ":critical"
	}
	if !n.dedup.TryNotify(dedupKey, 6*time.Hour) {
		return nil
	}
	if n.Redacted() {
		normLevel := strings.ToLower(strings.TrimSpace(level))
		title, body = msgRedactedQuotaCopyFor("", normLevel)
		localize = func(lang string) (string, string) {
			return msgRedactedQuotaCopyFor(lang, normLevel)
		}
	}

	payload := PushPayload{
		Title:     title,
		Body:      body,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       "antigravity://quota",
		Level:     "active",
		Category:  "quota_alert",
		AdminOnly: true,
		Localize:  localize,
	}
	if critical {
		// 紧急一档：时效性通知 + 告警音，能穿透专注模式（但不用 critical，那会无视静音开关）
		payload.Level = "timeSensitive"
		payload.Sound = n.cfg.SoundAction
	}
	if err := n.sendToAllWithKey(context.Background(), dedupKey, payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyQuotaAlertWithLevel filters a quota alert against user-configured category preferences
// ("warn"/"critical" -> quota_low, "bonus_reset" -> quota_bonus_reset, "anomaly" -> quota_anomaly).
func (n *Notifier) NotifyQuotaAlertWithLevel(level, key, title, body string) error {
	return n.NotifyQuotaAlertLocalized(level, key, title, body, nil)
}

// NotifyQuotaAlertLocalized behaves like NotifyQuotaAlertWithLevel and optionally localizes title/body per recipient device.
func (n *Notifier) NotifyQuotaAlertLocalized(level, key, title, body string, localize func(lang string) (string, string)) error {
	prefs := n.AlertPreferences()
	normLevel := strings.ToLower(strings.TrimSpace(level))
	switch normLevel {
	case "bonus_reset":
		if !prefs.QuotaBonusReset {
			return nil
		}
	case "anomaly":
		if !prefs.QuotaAnomaly {
			return nil
		}
	default:
		if !prefs.QuotaLow {
			return nil
		}
	}
	return n.notifyQuotaAlertWithLevel(normLevel, key, title, body, normLevel == "critical", localize)
}

func pickModelName(details *proxy.TrajectoryDetails, meter *proxy.ContextMeterItem) string {
	if meter != nil && strings.TrimSpace(meter.ModelName) != "" {
		return strings.TrimSpace(meter.ModelName)
	}
	if details != nil {
		for _, candidate := range []string{details.ActiveModelName, details.ModelDisplayName, details.ActiveModel} {
			if s := strings.TrimSpace(candidate); s != "" {
				return s
			}
		}
	}
	return ""
}

func buildCacheMissObservation(
	cascadeID, title, model, source string,
	stepCount int,
	meter *proxy.ContextMeterItem,
	now time.Time,
) CacheMissObservation {
	obs := CacheMissObservation{
		CascadeID:    strings.TrimSpace(cascadeID),
		SessionTitle: title,
		Model:        model,
		Source:       source,
		StepCount:    stepCount,
		Now:          now,
	}
	if meter != nil {
		obs.Streak = meter.CacheMissStreak
		obs.MissTokens = meter.CacheMissTokens
		obs.UsedTokens = meter.UsedTokens
		obs.MaxTokens = meter.MaxTokens
		obs.ContextPct = meter.Percentage
		obs.InputTokens = meter.InputTokens
		obs.CacheReadTokens = meter.CacheReadTokens
		obs.TTFTSeconds = meter.TimeToFirstToken
		if meter.CacheHitRate != nil {
			hr := *meter.CacheHitRate
			obs.CacheHitRate = &hr
		}
	}
	return obs
}

// ObserveCacheMiss feeds a real-time prompt-cache telemetry sample into the shadow auditor.
// In default "shadow" mode, it records triggers, peak miss metrics, and self-recovery outcomes
// to background storage & the Private Docs report without sending any user-facing push notification.
// In explicit "live" mode (CACHE_MISS_ALERT_MODE=live), it also dispatches deduplicated push alerts.
func (n *Notifier) ObserveCacheMiss(obs CacheMissObservation) error {
	if n == nil {
		return nil
	}
	obs.CascadeID = strings.TrimSpace(obs.CascadeID)
	mode := CacheMissAlertMode()
	if mode == CacheMissModeOff || obs.CascadeID == "" {
		return nil
	}
	if mode == CacheMissModeLive && !n.AlertPreferences().CacheMiss {
		return nil
	}
	obs.Mode = mode

	if aud := n.CacheMissAuditor(); aud != nil {
		isNew, wouldNotify := aud.Observe(obs)
		if isNew && mode == CacheMissModeShadow {
			slog.Info("[CacheMissShadow] 🕵️ 影子审计命中（仅后台记录，不向用户推送）",
				"cascade", shortID(obs.CascadeID),
				"title", truncateString(SanitizePushText(obs.SessionTitle), 40),
				"model", normalizeAuditModel(obs.Model),
				"streak", obs.Streak,
				"miss_tokens", formatCompactTokens(obs.MissTokens),
				"would_have_notified", wouldNotify,
				"report", aud.ReportPath(),
			)
		}
	}

	if mode != CacheMissModeLive {
		return nil
	}
	if obs.Streak < cacheMissAlertMinStreak || obs.MissTokens < cacheMissAlertMinTokens {
		return nil
	}
	return n.sendCacheMissPush(obs.CascadeID, obs.SessionTitle, obs.Streak, obs.MissTokens)
}

// FinalizeCacheMissSession closes any active shadow audit episode when a session leaves RUNNING.
func (n *Notifier) FinalizeCacheMissSession(cascadeID, terminalStatus string, totalSteps int, now time.Time) {
	if n == nil {
		return
	}
	if aud := n.CacheMissAuditor(); aud != nil {
		aud.FinalizeSession(cascadeID, terminalStatus, totalSteps, now)
	}
}

// NotifyCacheMissAlert handles a cache-miss alert trigger.
// Under the default "shadow" mode, it records the trigger in the background shadow auditor
// and suppresses all user-facing push notifications. Real pushes only fire in explicit "live" mode.
func (n *Notifier) NotifyCacheMissAlert(cascadeID, title string, streak int, missTokens int64) error {
	cascadeID = strings.TrimSpace(cascadeID)
	mode := CacheMissAlertMode()
	if mode == CacheMissModeOff || cascadeID == "" {
		return nil
	}
	if mode == CacheMissModeLive && !n.AlertPreferences().CacheMiss {
		return nil
	}
	if streak < cacheMissAlertMinStreak || missTokens < cacheMissAlertMinTokens {
		return nil
	}

	return n.ObserveCacheMiss(CacheMissObservation{
		CascadeID:    cascadeID,
		SessionTitle: title,
		Source:       "direct",
		Mode:         mode,
		Streak:       streak,
		MissTokens:   missTokens,
	})
}

func (n *Notifier) sendCacheMissPush(cascadeID, title string, streak int, missTokens int64) error {
	if !n.IsEnabled() || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("cache_miss:%s", cascadeID)

	compactTokens := formatCompactTokens(missTokens)
	cleanSessionTitle := SanitizePushText(title)
	redacted := n.Redacted()
	buildCacheMissCopy := func(lang string) (string, string) {
		nb := msgBodyCacheMissAlertFor(lang, streak, compactTokens)
		if !redacted && cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
			nb = formatSessionPrefixFor(lang, truncateString(cleanSessionTitle, 60), nb)
		}
		return msgTitleCacheMissAlertFor(lang), nb
	}
	notifTitle, notifBody := buildCacheMissCopy("")

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "timeSensitive",
		Sound:     n.cfg.SoundAction,
		Category:  "cache_miss_alert",
		CascadeID: cascadeID,
		Localize:  buildCacheMissCopy,
	}

	return n.sendReminder(dedupKey, cacheMissAlertCooldown, payload)
}

// NotifyStallAlert sends a deduplicated alert when a running session has produced no step,
// text, thinking, or plan progress for an extended period.
func (n *Notifier) NotifyStallAlert(cascadeID, title string, stalledMinutes, totalSteps int) error {
	cascadeID = strings.TrimSpace(cascadeID)
	if !n.IsEnabled() || !n.AlertPreferences().TaskStall || cascadeID == "" || stalledMinutes <= 0 || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("stall:%s:%d", cascadeID, totalSteps)

	cleanSessionTitle := SanitizePushText(title)
	redacted := n.Redacted()
	buildStallCopy := func(lang string) (string, string) {
		nb := msgBodyStallAlertFor(lang, stalledMinutes)
		if !redacted && cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
			nb = formatSessionPrefixFor(lang, truncateString(cleanSessionTitle, 60), nb)
		}
		return msgTitleStallAlertFor(lang), nb
	}
	notifTitle, notifBody := buildStallCopy("")

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "timeSensitive",
		Sound:     n.cfg.SoundAction,
		Category:  "task_stall_alert",
		CascadeID: cascadeID,
		Localize:  buildStallCopy,
	}

	return n.sendReminder(dedupKey, stallAlertCooldown, payload)
}

// OnTrajectoryUpdate handles a real-time trajectory snapshot from WebSocket or polling asynchronously
// to prevent blocking streaming connections if the push server experiences latency.
func (n *Notifier) OnTrajectoryUpdate(details *proxy.TrajectoryDetails) {
	if details == nil || details.CascadeID == "" {
		return
	}

	// Sync Live Activity state via per-cascade single-slot latest-wins coalescer (excluding subagents).
	if n.HasLiveActivityTargets() && details.Status == "CASCADE_RUN_STATUS_RUNNING" && strings.TrimSpace(details.ParentConversation) == "" {
		n.EmitLiveUpdate(details)
	}

	// 2. Shadow-audit (or live-alert when explicitly opted in) repeated large-context prompt cache misses.
	// Runs even when push delivery is inactive so background shadow reports remain complete.
	if details.Status == "CASCADE_RUN_STATUS_RUNNING" &&
		strings.TrimSpace(details.ParentConversation) == "" &&
		details.ContextMeter != nil &&
		n.IsCacheMissMonitoringActive() {
		meetsTrigger := details.ContextMeter.CacheMissStreak >= cacheMissAlertMinStreak &&
			details.ContextMeter.CacheMissTokens >= cacheMissAlertMinTokens
		aud := n.CacheMissAuditor()
		hasOngoing := aud != nil && aud.HasOngoingEpisode(details.CascadeID)
		if meetsTrigger || hasOngoing {
			obs := buildCacheMissObservation(
				details.CascadeID,
				details.Title,
				pickModelName(details, details.ContextMeter),
				"trajectory_update",
				details.TotalSteps,
				details.ContextMeter,
				time.Now(),
			)
			go func() {
				if err := n.ObserveCacheMiss(obs); err != nil {
					slog.Warn(fmt.Sprintf("[Notifier] Async ObserveCacheMiss error for cascade %s", obs.CascadeID), "err", err)
				}
			}()
		}
	}

	if !n.IsEnabled() {
		return
	}

	// 1. Check for Pending Interaction (only while the cascade is actively RUNNING)
	if details.Status == "CASCADE_RUN_STATUS_RUNNING" && details.PendingInteraction != nil {
		dedupKey := fmt.Sprintf("action:%s:%d:%s", details.CascadeID, details.PendingInteraction.StepIndex, details.PendingInteraction.Type)
		if !n.dedup.IsNotified(dedupKey, 2*time.Hour) {
			cascadeID := details.CascadeID
			title := details.Title
			pi := *details.PendingInteraction
			go func() {
				if err := n.NotifyAction(cascadeID, title, &pi); err != nil {
					slog.Warn(fmt.Sprintf("[Notifier] Async NotifyAction error for cascade %s", cascadeID), "err", err)
				}
			}()
		}
	}

	// Terminal completion (Completed/Failed) and Plan Proceed notifications are handled
	// strictly by the background Watcher's state transition engine (detecting RUNNING -> IDLE/COMPLETED).
	// This avoids spurious notifications when users open or view historical/idle conversations.
}

// OnCascadeAlertCleared implements proxy.CascadeAlertClearSink to immediately dismiss
// delivered approval banners and end active Live Activities when a conversation is archived
// or its plan-proceed reminder is explicitly dismissed.
func (n *Notifier) OnCascadeAlertCleared(cascadeID, dismissKey, finalStatus string) {
	if n == nil || strings.TrimSpace(cascadeID) == "" {
		return
	}
	if n.IsEnabled() {
		_ = n.NotifyDismissApproval(cascadeID, dismissKey)
	}
	if la := n.LiveActivity(); la != nil && la.HasStateForCascade(cascadeID) {
		if strings.TrimSpace(finalStatus) == "" {
			finalStatus = "COMPLETED"
		}
		la.EndSessionImmediate(context.Background(), cascadeID, "", finalStatus, 0)
	}
}

func truncateString(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-3]) + "..."
}
