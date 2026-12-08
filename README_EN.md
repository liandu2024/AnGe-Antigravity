# AnGe-Antigravity (`agy`)

<p align="center">
  <strong>Private-Network & Reverse-Proxy First Remote Gateway and Web / PWA Workbench for Antigravity</strong>
</p>

<p align="center">
  <a href="README.md">简体中文</a> &nbsp;|&nbsp;
  <a href="README_EN.md">English</a> &nbsp;|&nbsp;
  <a href="docs/README.md">Docs</a> &nbsp;|&nbsp;
  <a href="SECURITY.md">Security</a>
</p>

---

## Overview

**AnGe-Antigravity** is a single-binary Go gateway with an embedded Web/PWA frontend for accessing and enhancing your local Antigravity workspace across devices.

All built-in public tunnels, cloud relay servers, and default third-party push relays have been removed. The gateway is designed strictly for **private networks (LAN / Tailscale / WireGuard / ZeroTier)** and **self-hosted reverse proxies (Nginx / Caddy / Traefik / Lucky)** so all conversations, files, and credentials stay under your own infrastructure.

## Key Features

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
go test ./cmd/... ./internal/...
node --test web/media_render_test.mjs
```

## License

Released under the [MIT License](LICENSE).
