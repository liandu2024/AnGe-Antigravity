# AnGe-Antigravity (`aggy`)

<p align="center">
  <strong>Private-Network &amp; Reverse-Proxy Multi-User Dual-Engine Gateway and Unified Workbench (AnGe-Gravity) — Connect Antigravity and ChatGPT · Codex with OIDC SSO and Project-Level RBAC</strong>
</p>

<p align="center">
  <a href="README.md">简体中文</a> &nbsp;|&nbsp;
  <a href="README_EN.md">English</a> &nbsp;|&nbsp;
  <a href="docs/README.md">Docs</a> &nbsp;|&nbsp;
  <a href="SECURITY.md">Security</a>
</p>

---

## Screenshots

### Unified Login (Local Accounts + OIDC SSO)

![Unified Login Page](docs/screenshots/auth-login.png)

### Desktop Antigravity Workbench (Native i18n · Dual-Engine Switcher · Project Isolation)

![Desktop Antigravity Workbench](docs/screenshots/desktop-workbench.png)

### Desktop ChatGPT · Codex Workbench (Live Shared-Daemon Takeover)

![Desktop ChatGPT · Codex Workbench](docs/screenshots/chatgpt-workbench.png)

### Unified Control Center (Gateway · AntiGravity · ChatGPT)

![Unified Control Center](docs/screenshots/control-center.png)

### Multi-User RBAC, OIDC Settings &amp; Member Profile

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/admin-console.png" alt="Gateway Platforms & Preflight" />
      <br />
      <sub>Admin Console (`/admin`): dual-engine toggles, live preflight checks, and default engine</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/admin-users.png" alt="Users & Project RBAC" />
      <br />
      <sub>Users &amp; Permissions: per-member platforms, project allowlists, and execution/sandbox caps</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/admin-oidc.png" alt="OIDC Provider Settings" />
      <br />
      <sub>OIDC SSO: Authentik / Keycloak / Authelia support with locally sealed Client Secrets</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/my-profile.png" alt="Member Personal Settings" />
      <br />
      <sub>Member Settings: display name, email, OIDC linking, password changes, and active sessions</sub>
    </td>
  </tr>
</table>

### Mobile Responsive Workbench (Web / PWA / iOS / Android)

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-auth.png" alt="Mobile Login" width="260" />
      <br />
      <sub>Mobile Login (local password and system-browser PKCE OIDC sign-in)</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-workbench.png" alt="Mobile Antigravity Workbench" width="260" />
      <br />
      <sub>Mobile Antigravity Workbench (engine switcher, project filtering, compact composer)</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-chatgpt-workbench.png" alt="Mobile ChatGPT · Codex Workbench" width="260" />
      <br />
      <sub>Mobile ChatGPT · Codex Workbench (live desktop task takeover &amp; sandbox selector)</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-control-center.png" alt="Mobile Personal Settings" width="260" />
      <br />
      <sub>Mobile Personal Settings (profile details, OIDC binding status, and active devices)</sub>
    </td>
  </tr>
</table>

---

## Overview

**AnGe-Antigravity** is a single-binary Go gateway (`aggy`) that brings your local AI coding workbenches to desktop, tablet, mobile browsers, and native iOS / Android apps under one web app named **`AnGe-Gravity`**.

One gateway can connect to **Antigravity**, **ChatGPT · Codex** (local `ChatGPT.app` Work/Codex tasks), or **both at the same time**. There are no public tunnels, cloud relays, or default external push relays: it runs strictly on **private networks (LAN / Tailscale / WireGuard / ZeroTier)** and **self-hosted reverse proxies (Nginx / Caddy / Traefik / Lucky)** so your conversations, files, and credentials remain on your own machines.

---

## Multi-User Accounts, OIDC SSO &amp; Project RBAC (v2.0)

Starting with **v2.0.0**, the gateway uses a multi-user account and role-based access control model (`accounts_v2`), replacing single-device QR pairing and passwordless LAN trust:

- **Consistent authentication across all origins**: Local, LAN, reverse-proxy, iOS, and Android clients all authenticate via `/auth` using local passwords or OIDC and hold `HttpOnly` session cookies with CSRF protection.
- **Per-member access control**: Administrators create or disable accounts in `/admin` → **Users &amp; Permissions** and configure:
  - Allowed platforms (Antigravity, ChatGPT · Codex, or both);
  - Visible projects (`none`, selected project allowlist, or `all`), enforced consistently across Antigravity, ChatGPT · Codex, and Hub nodes;
  - Project creation/cloning permission;
  - Execution and sandbox ceilings (`strict / auto / turbo` for Antigravity; `read-only / workspace-write / danger-full-access` for Codex).
- **Immediate revocation**: Updating a member's permissions, resetting their password, or disabling their account closes active WebSocket and SSE streams immediately without restarting the gateway.
- **Standard OIDC SSO (Web &amp; Mobile)**:
  - Works with Authentik, Keycloak, Authelia, and other standard OIDC providers (Authorization Code + S256 PKCE + `state` + `nonce`);
  - Seals `client_secret` on disk with a host-local 32-byte AES-256-GCM key, with audited reveal and live discovery checks in `/admin`;
  - Newly provisioned OIDC accounts start with zero permissions until approved by an administrator, and username/email collisions against existing accounts are rejected instead of auto-merged;
  - iOS (`ASWebAuthenticationSession`) and Android (Chrome Custom Tabs) complete sign-in via single-use PKCE exchange codes, backed by provider caching and disconnect-resilient callback handling.
- **Role-scoped settings**: Administrators keep full platform, user, OIDC, network, and self-update panels, while members see a streamlined personal settings view covering profile details, OIDC linking, password updates, appearance, notifications, active session revocation, and About.

---

## Dual-Engine Support: Antigravity + ChatGPT · Codex

Open `/admin` → **Platforms** to turn either engine on or off independently:

| Mode | When to use | Behavior |
| :--- | :--- | :--- |
| **Both engines enabled (Recommended)** | Your host runs both Antigravity and `ChatGPT.app` | Pick a default entry engine in `/admin`. A top-left platform dropdown switches between `Antigravity` and `ChatGPT · Codex` and displays live health plus pending approval badges from the other engine. |
| **Antigravity only** | You only run Antigravity | No Codex daemon processes are started. |
| **ChatGPT · Codex only** | Antigravity is not installed or running | Antigravity process polling stays off; the gateway serves the built-in `/chatgpt` workbench directly. |

### Native ChatGPT · Codex Capabilities

- **Preflight Gate in `/admin`**: Checks local app/binary installation, same-bundle `codex` protocol capabilities, login state, and desktop takeover status before enabling an engine.
- **Non-Disruptive macOS `ChatGPT.app` Takeover**: Attaches to the shared local `codex app-server daemon` (`CODEX_APP_SERVER_USE_LOCAL_DAEMON=1`) using the `codex` binary bundled with `/Applications/ChatGPT.app`. Restarting or upgrading the gateway does not restart `ChatGPT.app`. Tasks started on your Mac can be continued from your phone or another browser:
  - Stream live output, reasoning steps, command logs, and file diffs;
  - Guide active turns with `turn/steer` or cancel runs with `turn/interrupt`;
  - Approve command executions and file patches remotely with idempotent sync (approving on mobile closes the desktop prompt);
  - Includes a live takeover status indicator, one-click reattach, and update detection for `ChatGPT.app`.
- **Zero-Build Self-Hosted `/chatgpt` Workbench**: Served directly from the Go binary using the same design tokens, 6-tier corner radius, light/dark themes, and sidebar footer (`Settings · Language · Account · Sign out`) as Antigravity. Supports Tasks / Completed / Projects views, Automations, Plugins, model &amp; reasoning-effort pickers, sandbox caps, 5h/7d rate-limit tracking, turn navigation, and sandboxed HTML/SVG previews.
- **Shared Gateway Infrastructure**:
  - Cross-engine notification deep links (`cx_<threadId>`) open the matching engine and thread from APNs, WebPush, and Android alerts;
  - Shares roaming drafts, large attachment uploads, workspace/Git branch switching, reference-counted sleep prevention (`power.Guard`), and heterogeneous `aggy hub` / `aggy node` multi-host clusters.

> **Scope note**: The `ChatGPT · Codex` engine connects to local project tasks in `ChatGPT.app` (Work / Codex), not cloud-only `chatgpt.com` web chats. Desktop shared-daemon takeover requires Unix domain sockets (macOS/POSIX) and is not available on Windows.

---

## Key Features

- **Native Antigravity 2.43+ i18n &amp; Leaner Proxy**: Enables Antigravity's built-in `/i18n/<locale>.json` bundles directly and drops legacy static translation patches and full-page DOM observers, keeping `/main.js` in a single shared cross-locale cache.
- **Unified Workbench Power Tools**:
  - Desktop, tablet, mobile web, and native iOS / Android shells share one workbench installable as **`AnGe-Gravity`**;
  - 3-scope Unified Control Center (`Gateway / AntiGravity / ChatGPT`), multi-account quotas, token history, artifact translation, turn outline &amp; compact mobile `^ cur/total v` navigation, cross-device roaming drafts, and LAN file streaming.
- **Zero Third-Party Public Relays**: No Cloudflare Tunnel auto-downloads, no public relay pool, and no default outbound APNs relay.
- **Private Networking &amp; Reverse Proxy**:
  - Recognizes RFC 1918 LANs, **Tailscale CGNAT (`100.64.0.0/10`)**, `*.ts.net`, `.local`, and IPv6 ULA;
  - Supports dual-stack IPv4/IPv6 (`-ipv6`), optional native TLS (`-tls-cert` / `-tls-key` with 30s cert hot-reload), `MULTIGRAVITY_PUBLIC_URL` for OIDC callbacks and origin checks, and `MULTIGRAVITY_TRUSTED_PROXIES` for `X-Forwarded-*`, RFC 7239 `Forwarded`, and PROXY protocol v1/v2.
- **Signed macOS App Bundle &amp; Transactional Self-Update**: `make install-local` and `aggy update` install `~/Applications/AnGe-Gravity.app` (symlinked to `~/.local/bin/aggy`) with stable code signing to prevent repeated macOS TCC prompts, plus health checks and automatic rollback on failure.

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

1. Open `http://127.0.0.1:58900/admin` on the gateway host and set an `admin` password of at least 8 characters. If upgrading from v1.9 with a console password already set, sign in as `admin` with that password.
2. Enable Antigravity or ChatGPT · Codex in **Platforms**, pick a default engine, and create members with platform, project, and execution limits in **Users &amp; Permissions**.
3. For optional OIDC sign-in, enter your provider details in **OIDC** and register the callback URL shown on the page. First-time OIDC users wait for an administrator to assign permissions.
4. Enter the gateway URL in a browser or the v2.0.0+ iOS / Android app and sign in with your password or OIDC. Manage profile details and active sessions in personal settings.

**Upgrading from v1.x**: Back up your data directory (default `~/.agy`) and update the gateway and mobile apps together (minimum client version: `v2.0.0`). QR device pairing, passwordless LAN trust, and the old E2EE relay are removed; all clients need to sign in again.

**Local recovery**: Run `aggy reset-password` (resets `admin`), `aggy reset-password --user alice`, or `aggy oidc disable` on the gateway host. Append `--port <port>` when using a custom HTTP port.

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
for f in web/js/*.js web/sw.js web/auth.js web/admin.js web/_chatgpt/assets/*.js internal/proxy/*.js; do node --check "$f"; done
node --test web/*_test.mjs
```

---

## License

Released under the [MIT License](LICENSE).
