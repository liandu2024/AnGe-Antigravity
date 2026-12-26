package inspector

import (
	"fmt"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
)

// ProbeAntigravityPreflight evaluates whether the local host satisfies the runtime prerequisites
// for enabling the Antigravity engine in /admin.
func ProbeAntigravityPreflight(insp UpstreamDiscoverer, cliBinOverride string) auth.EnginePreflightResult {
	nowMs := time.Now().UnixMilli()

	var cur *InstanceInfo
	if insp != nil {
		cur = insp.Current()
	}
	lsOnline := cur != nil && cur.IsHealthy && cur.Port > 0

	appPath := DetectDesktopAppPath()
	hasDesktop := strings.TrimSpace(appPath) != ""
	cliPath, cliErr := ResolveCLIBinary(cliBinOverride)
	hasCLI := cliErr == nil && strings.TrimSpace(cliPath) != ""

	if lsOnline {
		ver := strings.TrimSpace(cur.Version)
		summary := "运行条件就绪 · Antigravity 服务在线"
		if ver != "" {
			summary = fmt.Sprintf("运行条件就绪 · Antigravity 服务在线 (v%s)", strings.TrimPrefix(ver, "v"))
		}
		return auth.EnginePreflightResult{
			Engine:    auth.EngineAntigravity,
			CanEnable: true,
			State:     "ready",
			Summary:   summary,
			Version:   ver,
			CheckedAt: nowMs,
		}
	}

	if hasDesktop || hasCLI {
		return auth.EnginePreflightResult{
			Engine:    auth.EngineAntigravity,
			CanEnable: true,
			State:     "installed_idle",
			Summary:   "运行条件就绪 · 已检测到客户端（当前未启动，支持工作台远程唤醒）",
			CheckedAt: nowMs,
		}
	}

	return auth.EnginePreflightResult{
		Engine:     auth.EngineAntigravity,
		CanEnable:  false,
		State:      "unavailable",
		ReasonCode: "ANTIGRAVITY_NOT_FOUND",
		Summary:    "未检测到本机 Antigravity 客户端或 agy CLI",
		CheckedAt:  nowMs,
	}
}
