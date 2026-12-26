# AnGe-Antigravity (`aggy`)

<p align="center">
  <strong>Private-Network &amp; Reverse-Proxy Dual-Engine Remote Gateway and Unified Workbench (AnGe-Gravity) — Connect Antigravity and ChatGPT · Codex Together</strong>
</p>

<p align="center">
  <a href="README.md">简体中文</a> &nbsp;|&nbsp;
  <a href="README_EN.md">English</a> &nbsp;|&nbsp;
  <a href="docs/README.md">Docs</a> &nbsp;|&nbsp;
  <a href="SECURITY.md">Security</a>
</p>

---

## Screenshots

### Desktop Dual-Engine Workbench (Antigravity + Instant Switch to ChatGPT · Codex)

![Desktop Dual-Engine Workbench](docs/screenshots/desktop-workbench.png)

### Desktop ChatGPT · Codex Workbench (Live Takeover of Local `ChatGPT.app` Tasks)

![Desktop ChatGPT · Codex Workbench](docs/screenshots/chatgpt-workbench.png)

### Gateway Settings Console (`/admin` — Dual-Engine Toggles &amp; Preflight Gate)

![Gateway Settings Console /admin](docs/screenshots/admin-console.png)

### Main Conversation Fullscreen &amp; Single-Row Floating Composer

![Main Conversation Fullscreen](docs/screenshots/desktop-fullscreen.png)

### Unified Control Center (Gateway · AntiGravity · ChatGPT &amp; Quota Monitoring)

![Unified Control Center](docs/screenshots/control-center.png)

### Mobile Dual-Engine Workbench

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-home.png" alt="Mobile Home & Tasks" width="260" />
      <br />
      <sub>Mobile Home &amp; Task List (top-left engine switcher, installable as <code>AnGe-Gravity</code>)</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-workbench.png" alt="Mobile Antigravity Workbench" width="260" />
      <br />
      <sub>Mobile Antigravity Workbench (file diff review, compact <code>^ turn v</code> nav, context ring)</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-chatgpt-workbench.png" alt="Mobile ChatGPT · Codex Workbench" width="260" />
      <br />
      <sub>Mobile ChatGPT · Codex Workbench (live desktop task takeover, Git branch bar &amp; sandbox selector)</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-control-center.png" alt="Mobile Unified Control Center" width="260" />
      <br />
      <sub>Mobile Control Center (Gateway / AntiGravity / ChatGPT scopes &amp; real-time quotas)</sub>
    </td>
  </tr>
</table>

---

## Overview

**AnGe-Antigravity** is a single-binary Go gateway (`aggy`) that brings your local AI coding workbenches to desktop, tablet, mobile browsers, and native iOS / Android apps under one web app named **`AnGe-Gravity`**.

With the new **configurable dual-engine architecture**, a single gateway can now connect to **Antigravity**, **ChatGPT · Codex** (local `ChatGPT.app` Work/Codex tasks), or **both at the same time**.

All public tunnels, third-party cloud relays, and default external push relays have been removed. The gateway is built strictly for **private networks (LAN / Tailscale / WireGuard / ZeroTier)** and **self-hosted reverse proxies (Nginx / Caddy / Traefik / Lucky)** so your conversations, files, and credentials stay on your own machines.

---

## Dual-Engine Support: Antigravity + ChatGPT · Codex

Open `/admin` → **Platforms** to turn either engine on or off independently:

| Mode | When to use | Behavior |
| :--- | :--- | :--- |
| **Both engines enabled (Recommended)** | Your host runs both Antigravity and `ChatGPT.app` | Pick a default entry engine in `/admin`. A top-left platform dropdown in both desktop and mobile views switches between `Antigravity` and `ChatGPT · Codex` and shows live health plus pending approval counts from the other engine. |
| **Antigravity only** | You only run Antigravity | Identical to previous releases; no Codex daemon processes are started. |
| **ChatGPT · Codex only** | Antigravity is not installed or running | Antigravity process polling and inspection stay completely off; the gateway serves the built-in `/chatgpt` workbench directly. |

### Native ChatGPT · Codex Capabilities

- **Preflight Gate in `/admin`**: Enabling `Antigravity` or `ChatGPT · Codex` checks local app/binary installation, same-bundle `codex` protocol capabilities, login state, and desktop takeover attachment. Missing hard requirements block enablement and explain what to fix.
- **Live macOS `ChatGPT.app` Takeover**: Uses the bundled `codex` binary inside `/Applications/ChatGPT.app` to run a shared `codex app-server daemon` (`proxy --sock` + `CODEX_APP_SERVER_USE_LOCAL_DAEMON=1`). Start a task on your Mac and pick it up on your phone:
  - Stream live output, reasoning steps, command execution logs, and file diffs;
  - Send mid-turn guidance with `turn/steer` or stop runs with `turn/interrupt`;
  - Approve command executions and file patches remotely with idempotent CAS sync (approving on your phone closes the desktop approval prompt);
  - Includes a 3-state takeover indicator, one-click reattach for standalone desktop sessions, and a bundle sentinel that rolls the daemon cleanly when `ChatGPT.app` auto-updates.
- **Zero-Build Self-Hosted `/chatgpt` Workbench**: Served directly from the Go binary using the same design tokens, corner-radius settings, and light/dark themes as the Antigravity workbench. Supports Tasks / Completed / Projects views, scheduled Automations, Plugins, model &amp; reasoning-effort pickers, sandbox caps, 5h/7d Codex rate-limit tracking, turn navigation, and fullscreen floating composer mode.
- **Shared Gateway Infrastructure**:
  - Works with the same QR pairing flow, reverse-proxy auth guards, and optional `MGY_FORCE_E2EE=1` end-to-end encryption;
  - Cross-engine notification deep links (`cx_<threadId>`) route APNs, WebPush, and Android lock-screen alerts straight to the right engine and thread;
  - Shares roaming drafts, large attachment uploads, host workspace/Git branch switching, reference-counted sleep prevention (`power.Guard`), and heterogeneous `aggy hub` / `aggy node` multi-host clustering.

> **Scope note**: The `ChatGPT · Codex` engine connects to local project tasks in `ChatGPT.app` (Work / Codex), not cloud-only `chatgpt.com` web chats. Desktop shared-daemon takeover requires Unix domain sockets (macOS/POSIX) and is not available on Windows.

---

## Key Features

- **Unified Workbench Across Every Device**:
  - Desktop, tablet, mobile web, and native iOS / Android shells share one workbench installable as **`AnGe-Gravity`**;
  - **Main Pane Fullscreen &amp; Floating Composer**: One-click distraction-free fullscreen mode with a single-row floating composer pill and unobstructed file/code fullscreen;
  - **Document-Level Smart Artifact Translation**: Automatically translates non-target-language artifacts on open and keeps the translate button disabled when the document already matches your target language;
  - **Power Tools**: 3-scope Unified Control Center (`Gateway / AntiGravity / ChatGPT`), multi-account quotas, token history, turn outline &amp; compact mobile `^ cur/total v` nav, cross-device roaming drafts, and unlimited LAN file preview/download.
- **Zero Third-Party Public Relays**: No Cloudflare Tunnel auto-downloads, no public relay pool, and no default outbound APNs relay.
- **First-Class Private Networking**:
  - Recognizes RFC 1918 LANs, **Tailscale CGNAT (`100.64.0.0/10`)**, `*.ts.net`, `.local`, and IPv6 ULA out of the box;
  - Dual-stack IPv4/IPv6 (`-ipv6`), optional native TLS (`-tls-cert` / `-tls-key` with 30s cert hot-reload), and private multi-host aggregation (`aggy hub` / `aggy node`).
- **Production Reverse-Proxy Support**:
  - `MULTIGRAVITY_PUBLIC_URL` (`-public-url`) drives pairing QR codes, endpoint discovery, and origin allowlists (including custom ports);
  - `MULTIGRAVITY_TRUSTED_PROXIES` extracts real client IPs from `X-Forwarded-For`, `X-Real-IP`, RFC 7239 `Forwarded`, `X-Forwarded-Host`, and PROXY protocol v1/v2;
  - Proxied requests always require device pairing credentials and never inherit loopback or LAN trust;
  - `/admin` initial password setup is restricted to direct local/private-network access (or a valid `MULTIGRAVITY_ADMIN_TOKEN`);
  - Optional `MGY_FORCE_E2EE=1` layers AES-256-GCM end-to-end encryption over HTTPS.
- **Signed macOS App Bundle &amp; Transactional Self-Update**: `make install-local` and `aggy update` install `~/Applications/AnGe-Gravity.app` (symlinked to `~/.local/bin/aggy`) with stable code signing to prevent repeated macOS TCC prompts, health checks on restart, and automatic rollback on failure.

---

## Quick Start

```bash
git clone https://github.com/liandu2024/AnGe-Antigravity.git
cd AnGe-Antigravity

make build
make install-local

# Run locally (binds all IPv4 interfaces on :58900)
aggy

# Or bind loopback-only behind a local reverse proxy
aggy -host 127.0.0.1 -port 58900 -public-url https://agy.example.com
```

Open `http://127.0.0.1:58900/admin` locally to set your admin password, verify engine preflight checks, enable **Antigravity** and/or **ChatGPT · Codex**, configure your LAN/reverse-proxy address, and scan the pairing QR code.

---

## Reverse Proxy Examples

### Caddy

```caddyfile
agy.example.com {
    reverse_proxy 127.0.0.1:58900
}
```

### Nginx

```nginx
server {
    listen 443 ssl http2;
    listen [::]:443 ssl http2;
    server_name agy.example.com;

    ssl_certificate     /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;
    client_max_body_size 200m;

    location / {
        proxy_pass http://127.0.0.1:58900;
        proxy_http_version 1.1;
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $http_host;
        proxy_set_header X-Forwarded-Port $server_port;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        proxy_buffering off;
    }
}
```

If the reverse proxy runs on a separate host or container network, set `MULTIGRAVITY_TRUSTED_PROXIES` in `~/.agy/.env` (see [env.example](env.example)).

---

## Testing

```bash
go vet ./...
go test -race -count=1 ./...
for f in web/js/*.js web/sw.js web/admin.js web/_chatgpt/assets/*.js internal/proxy/*.js; do node --check "$f"; done
node --test web/media_render_test.mjs web/chatgpt_workbench_test.mjs web/chatgpt_ui_parity_test.mjs web/desktop_drafts_p0_test.mjs
```

---

## License

Released under the [MIT License](LICENSE).
