package notifier

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"strings"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/proxy"
)

const codexCascadePrefix = "cx_"

// EngineTaskNotification describes an engine-agnostic task lifecycle event (e.g. from internal/codex)
// delivered across APNs, FCM, WebPush, Hub relay, and Web /gateway/events alert frames.
type EngineTaskNotification struct {
	Engine       string // "chatgpt"
	Kind         string // "action" | "done" | "error"
	RawThreadID  string
	SessionTitle string
	Summary      string
	StepCount    int
	IsHighRisk   bool
	DedupSuffix  string
	SourceNodeID string
}

// NotifyEngineTaskEvent delivers a `[ChatGPT · Codex]` push notification with a `cx_<threadId>`
// deep-link session ID and `/chatgpt?thread=<threadId>` jump URL, reusing DedupCache, SanitizePushText,
// privacy redaction, and multi-channel APNs/FCM/WebPush/WebSocket delivery with zero native app changes.
func (n *Notifier) NotifyEngineTaskEvent(ev EngineTaskNotification) error {
	if n == nil || !n.IsEnabled() {
		return nil
	}
	rawID := strings.TrimPrefix(strings.TrimSpace(ev.RawThreadID), codexCascadePrefix)
	if rawID == "" {
		return nil
	}
	cascadeID := codexCascadePrefix + rawID
	if proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	kind := strings.ToLower(strings.TrimSpace(ev.Kind))
	switch kind {
	case "action":
		// Action approvals always bypass TaskCompletion opt-out.
	case "done", "error":
		if !n.AlertPreferences().TaskCompletion {
			return nil
		}
	default:
		return nil
	}

	explicitSuffix := strings.TrimSpace(ev.DedupSuffix)
	suffix := explicitSuffix
	if suffix == "" {
		sum := sha256.Sum256([]byte(strings.TrimSpace(ev.Summary)))
		suffix = fmt.Sprintf("%d:%x", ev.StepCount, sum[:12])
	}
	sourceNodeID := strings.TrimSpace(ev.SourceNodeID)
	if sourceNodeID == "" || strings.EqualFold(sourceNodeID, "local") {
		sourceNodeID = "local"
	}
	dedupKey := fmt.Sprintf("engine:%s:%s:%s:%s:%s", firstNonEmptyEngine(ev.Engine), sourceNodeID, kind, cascadeID, suffix)
	if n.dedup.IsNotified(dedupKey, 2*time.Hour) {
		return nil
	}

	redacted := n.Redacted()
	cleanTitle := SanitizePushText(strings.TrimSpace(ev.SessionTitle))
	cleanSummary := SanitizePushText(strings.TrimSpace(ev.Summary))

	buildCopy := func(lang string) (string, string) {
		const brand = "[ChatGPT · Codex] "
		switch kind {
		case "action":
			var head string
			if ev.IsHighRisk {
				head = brand + localize5(lang,
					"⚠️ 高危操作待确认",
					"⚠️ 高危操作待確認",
					"⚠️ High-risk action awaiting approval",
					"⚠️ 高リスク操作の承認待ち",
					"⚠️ Yüksek riskli işlem onayı bekleniyor",
				)
			} else {
				head = brand + localize5(lang,
					"等待审批确认",
					"等待審批確認",
					"Action awaiting approval",
					"承認待ちの操作があります",
					"Onay bekleyen işlem",
				)
			}
			if redacted {
				return head, msgRedactedActionBodyFor(lang, "command", ev.IsHighRisk)
			}
			body := truncateString(cleanSummary, 100)
			if body == "" {
				body = localize5(lang, "任务需要您的确认才能继续", "任務需要您的確認才能繼續", "Task requires your confirmation to continue", "続行するには確認が必要です", "Devam etmek için onayınız gerekiyor")
			}
			if cleanTitle != "" {
				body = formatSessionPrefixFor(lang, truncateString(cleanTitle, 50), body)
			}
			return head, body

		case "error":
			head := brand + localize5(lang,
				"任务执行异常",
				"任務執行異常",
				"Task failed",
				"タスクエラー",
				"Görev başarısız oldu",
			)
			if redacted {
				return head, msgRedactedFailedBodyFor(lang)
			}
			body := truncateString(cleanSummary, 100)
			if body == "" {
				body = cleanTitle
			}
			if body == "" {
				body = msgDefaultTaskFor(lang)
			} else if cleanTitle != "" && body != cleanTitle {
				body = formatSessionPrefixFor(lang, truncateString(cleanTitle, 50), body)
			}
			return head, body

		default: // "done"
			head := brand + localize5(lang,
				"任务已完成",
				"任務已完成",
				"Task completed",
				"タスクが完了しました",
				"Görev tamamlandı",
			)
			if redacted {
				return head, msgRedactedCompletedBodyFor(lang, ev.StepCount)
			}
			body := truncateString(cleanSummary, 100)
			if body == "" {
				if cleanTitle != "" {
					body = cleanTitle
				} else {
					body = msgDefaultTaskFor(lang)
				}
			} else if cleanTitle != "" && body != cleanTitle {
				body = formatSessionPrefixFor(lang, truncateString(cleanTitle, 50), body)
			}
			return head, body
		}
	}

	category := "antigravity_complete"
	level := "active"
	sound := n.cfg.SoundComplete
	switch kind {
	case "action":
		level = "timeSensitive"
		sound = n.cfg.SoundAction
		if ev.IsHighRisk {
			category = "antigravity_action_high"
		} else {
			category = "antigravity_action"
		}
	case "error":
		level = "timeSensitive"
		sound = "failure"
		category = "antigravity_error"
	}

	notifTitle, notifBody := buildCopy("")
	jumpURL := "/chatgpt?thread=" + url.QueryEscape(rawID) + "&node=" + url.QueryEscape(sourceNodeID)

	payload := PushPayload{
		Title:        notifTitle,
		Body:         notifBody,
		Icon:         n.cfg.IconURL,
		Group:        n.cfg.Group,
		URL:          jumpURL,
		Level:        level,
		Sound:        sound,
		Category:     category,
		CascadeID:    cascadeID,
		EventID:      suffix,
		SourceNodeID: sourceNodeID,
		Localize:     buildCopy,
	}

	if err := n.sendToAllWithKey(context.Background(), dedupKey, payload); err != nil {
		return err
	}
	n.dedup.Record(dedupKey)
	return nil
}

func firstNonEmptyEngine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "chatgpt"
	}
	return s
}

func localize5(lang, zh, zhHant, en, ja, tr string) string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZhHant:
		return zhHant
	case i18n.LangEn:
		return en
	case i18n.LangJa:
		return ja
	case i18n.LangTr:
		return tr
	case i18n.LangZh:
		return zh
	default:
		return i18n.T5(zh, zhHant, en, ja, tr)
	}
}
