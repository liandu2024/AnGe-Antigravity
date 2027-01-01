# Security Policy

## Supported Versions

Security fixes are shipped on the latest minor release line of **AnGe-Antigravity** (`aggy` gateway and Web/PWA client):

| Version | Supported |
| :--- | :---: |
| `1.3.x` (latest) | :white_check_mark: |
| `< 1.3.0` | :x: (please upgrade to the latest release) |

## Reporting a Vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Instead, report vulnerabilities privately through GitHub Private Vulnerability Reporting:

- https://github.com/liandu2024/AnGe-Antigravity/security/advisories/new

Please include:
- Affected component (`gateway/aggy`, `web`, `android`, or `ios`) and version/commit
- Steps to reproduce or proof of concept
- Potential security impact

## Security Architecture Highlights

- **Private networks and reverse proxies.** No built-in public tunnel, third-party relay server, or external push relay is enabled by default. Conversations, workspace files and local credentials remain on your host and connected devices.
- **Account sessions.** Local, LAN and reverse-proxy users sign in with a password or a configured OIDC provider. The gateway uses revocable sessions. Hub node pairing remains separate from user login. Forwarded client IPs are accepted only from loopback peers or explicitly configured `MULTIGRAVITY_TRUSTED_PROXIES`.
- **Initial setup.** Before opening network access, set the initial `admin` password at `/admin` or run `aggy reset-password` on the gateway host. The setup page is available through every configured entry point until initialization completes.
- **Transport.** Use HTTPS for external access. Version 2 retires the legacy application-layer E2EE relay.
