# AnGe-Antigravity Release Notes

- Private-network (LAN / Tailscale / WireGuard) and reverse-proxy (Nginx / Caddy / Traefik) first architecture.
- Removed built-in public tunnel / relay modules and third-party community links.
- Added `MULTIGRAVITY_PUBLIC_URL` (`-public-url`) and `MULTIGRAVITY_TRUSTED_PROXIES` support, high-port reverse-proxy CSRF/WS fixes, and `/admin` setup boundary protection.
