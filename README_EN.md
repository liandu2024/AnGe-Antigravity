# AnGe-Antigravity (`agy`)

<p align="center">
  <strong>Private-Network & Reverse-Proxy First Remote Gateway and Unified Enhanced Workbench (AnGe-Gravity)</strong>
</p>

<p align="center">
  <a href="README.md">简体中文</a> &nbsp;|&nbsp;
  <a href="README_EN.md">English</a> &nbsp;|&nbsp;
  <a href="docs/README.md">Docs</a> &nbsp;|&nbsp;
  <a href="SECURITY.md">Security</a>
</p>

---

## Screenshots

### Desktop Unified Workbench

![Desktop Unified Workbench](docs/screenshots/desktop-workbench.png)

### Main Conversation Fullscreen & Single-Row Floating Composer

![Main Conversation Fullscreen](docs/screenshots/desktop-fullscreen.png)

### Unified Control Center (Quotas · Token Stats · AI Translation · Appearance)

![Unified Control Center](docs/screenshots/control-center.png)

### Mobile Unified Workbench

<table>
  <tr>
    <td align="center" width="33%">
      <img src="docs/screenshots/mobile-home.png" alt="Mobile Home & Tasks" width="260" />
      <br />
      <sub>Mobile Home & Task List (installable as <code>AnGe-Gravity</code> Home Screen app)</sub>
    </td>
    <td align="center" width="33%">
      <img src="docs/screenshots/mobile-workbench.png" alt="Mobile Conversation Workbench" width="260" />
      <br />
      <sub>Mobile Conversation View (compact <code>^ turn v</code> nav, roaming drafts, context ring)</sub>
    </td>
    <td align="center" width="33%">
      <img src="docs/screenshots/mobile-control-center.png" alt="Mobile Unified Control Center" width="260" />
      <br />
      <sub>Mobile Control Center (account quotas, token stats, AI translation, appearance)</sub>
    </td>
  </tr>
</table>

### Gateway Admin Console (`/admin`)

![Gateway Admin Console /admin](docs/screenshots/admin-console.png)

---

## Overview

**AnGe-Antigravity** is a single-binary Go gateway that enhances and serves your local Antigravity workbench seamlessly across desktop, tablet, and mobile browsers under a single unified web app named **`AnGe-Gravity`**.

All built-in public tunnels, cloud relay servers, and default third-party push relays have been removed. The gateway is designed strictly for **private networks (LAN / Tailscale / WireGuard / ZeroTier)** and **self-hosted reverse proxies (Nginx / Caddy / Traefik / Lucky)** so all conversations, files, and credentials stay under your own infrastructure.

## Key Features

- **Unified Single Workbench Across All Devices**:
  - Desktop, tablet, and mobile browsers share one unified enhanced workbench (legacy duplicate PWA removed) with installable Home Screen / Desktop Web App support named **`AnGe-Gravity`**;
  - **Main Pane Fullscreen & Floating Composer**: One-click distraction-free fullscreen mode with a uniform-8px single-row floating composer pill (`[live indicator] Working... | Ask anything`), dynamic bottom scroll clearance when expanded, and unobstructed code/file fullscreen;
  - **Document-Level Smart Artifact Translation**: Automatically translates non-target-language artifacts on open while accurately detecting whole-document language to keep the translate button disabled when the document is already in your target language;
  - **Power Tools**: Unified Control Center (account quotas, token history, AI assist, global corner radius & theme), turn outline & rounded dashed jump highlight, compact mobile `^ cur/total v` turn nav, cross-device roaming drafts, and unlimited direct LAN file preview/download.
- **Zero Third-Party Public Relays**: No Cloudflare Tunnel auto-downloads, no public relay pool, and no default outbound APNs relay.
- **First-Class Private Networking**:
  - Works seamlessly across RFC 1918 LANs, **Tailscale CGNAT (`100.64.0.0/10`)**, `*.ts.net`, `.local`, and IPv6 ULA;
  - Dual-stack IPv4/IPv6 (`-ipv6`) and optional native TLS (`-tls-cert` / `-tls-key`, with 30s automatic cert hot-reload);
  - Private multi-host aggregation (`agy hub` / `agy node`).
- **Production Reverse-Proxy Support**:
  - `MULTIGRAVITY_PUBLIC_URL` (`-public-url`) drives pairing QR codes, endpoint discovery, and origin allowlisting (including custom high ports);
  - `MULTIGRAVITY_TRUSTED_PROXIES` accepts comma-separated proxy IPs/CIDRs (loopback trusted by default) to extract real client IPs from `X-Forwarded-For`, `X-Real-IP`, RFC 7239 `Forwarded`, `X-Forwarded-Host`, and PROXY protocol v1/v2;
  - Automatic proxy-header guard: proxied traffic never receives loopback or LAN implicit trust;
  - Safe `/admin` bootstrap: initial password setup is restricted to direct local/private-network access (or a valid `MULTIGRAVITY_ADMIN_TOKEN`);
  - Optional `MGY_FORCE_E2EE=1` adds AES-256-GCM end-to-end encryption on top of HTTPS behind untrusted proxies or CDNs.

## Quick Start

```bash
git clone https://github.com/liandu2024/AnGe-Antigravity.git
cd AnGe-Antigravity

make build
make install-local

# Run locally (binds all IPv4 interfaces on :58900)
agy

# Or bind loopback-only behind a local reverse proxy
agy -host 127.0.0.1 -port 58900 -public-url https://agy.example.com
```

Open `http://127.0.0.1:58900/admin` locally to initialize the admin console, select your LAN/Tailscale IP, configure your reverse-proxy URL, and scan the pairing QR code.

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

## Testing

```bash
go vet ./...
go test ./...
for f in web/js/*.js web/sw.js web/admin.js internal/proxy/*.js; do node --check "$f"; done
```

## License

Released under the [MIT License](LICENSE).
