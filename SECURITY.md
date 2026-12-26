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

- **Private-network & reverse-proxy first**: No built-in public tunnel, third-party relay server, or external push relay is enabled by default. All conversations, files, and credentials stay on your own host and paired devices.
- **Anti-proxy trust-bypass protection**: Requests carrying reverse-proxy forwarding headers never qualify for loopback or private-LAN implicit trust; real client IP extraction honors only loopback peers or explicitly configured `MULTIGRAVITY_TRUSTED_PROXIES`.
- **Safe `/admin` bootstrap**: Initial administrator password setup is restricted to direct local/private-network access (or a valid `MULTIGRAVITY_ADMIN_TOKEN`), preventing takeover when exposed behind a reverse proxy.
- **Optional reverse-proxy E2EE (`MGY_FORCE_E2EE=1`)**: Supports end-to-end AES-256-GCM encryption on top of HTTPS for untrusted reverse proxies or CDNs.
