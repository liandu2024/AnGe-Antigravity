# AnGe-Antigravity (`agy` / `mgy`) Installation, Testing & Operations Guide

> 🌐 [简体中文](installation_and_testing_guide.md) | **English**

This guide covers the full lifecycle of the **AnGe-Antigravity (Private-Network & Reverse-Proxy Edition)** gateway across **macOS, Linux, and Windows**, including one-line installation and self-updates, configuration layout, private-network / reverse-proxy verification workflows, background daemons, clean uninstallation, and troubleshooting.

---

## Table of Contents

1. [One-Line Installation, Self-Updates & How It Works](#1-one-line-installation-self-updates--how-it-works)
2. [Configuration & Data Directory Layout](#2-configuration--data-directory-layout)
3. [Local Verification & Testing Playbook](#3-local-verification--testing-playbook)
4. [Complete Uninstallation](#4-complete-uninstallation)
5. [Official Release Asset Matrix](#5-official-release-asset-matrix)
6. [FAQ & Troubleshooting](#6-faq--troubleshooting)

---

## 1. One-Line Installation, Self-Updates & How It Works

### 1.1 Recommended Install Commands

Both installers provide native **English / 简体中文 / 日本語** output (override via `MGY_LANG=en|zh|ja` or `--lang`), detect OS/CPU architecture and local proxies automatically, and fall back gracefully if needed:

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)
```bash
# Official GitHub source (recommended globally)
curl -fsSL https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.sh | bash

# Mainland China mirror acceleration
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.sh | bash
```

#### 🪟 Windows (PowerShell / Windows Terminal)
```powershell
# Official GitHub source
irm https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.ps1 | iex

# Mainland China mirror acceleration
irm https://ghfast.top/https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.ps1 | iex
```

#### 🔄 Self-Update Existing Installations
```bash
mgy update                  # Fetch latest stable release with SHA-256 verification
mgy update v1.3.0           # Install a specific version (add -force to re-download the same tag)
mgy service restart         # Restart the background daemon after updating
```
> You can also trigger remote desktop gateway updates directly from the mobile app under **Settings → About → Host Updates**.

#### 💻 Build & Install from Source (Requires Go 1.26+)
```bash
# Recommended: automatically embeds latest Git tag version & ad-hoc signs on macOS
make install-local

# Or build manually:
# macOS / Linux
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o ~/.local/bin/mgy ./cmd/gateway
codesign -s - -f ~/.local/bin/mgy 2>/dev/null || true

# Windows (PowerShell)
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o "$HOME\.local\bin\mgy.exe" ./cmd/gateway
```

---

### 1.2 Installer Architecture

```mermaid
flowchart TD
    Start([Start Install]) --> CheckOS{Detect OS & CPU Arch}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy[Probe Local Proxy & Network]
    DetectProxy --> Download[Download Single-Arch Binary & Verify]
    Download -- Timeout / Error --> FallbackMirror[Auto-Fallback to Mirror / Universal Binary]

    Download & FallbackMirror --> Extract["Install to ~/.local/bin/mgy"]
    Extract --> Security{Platform Security Setup}
    Security -- macOS --> Codesign["Strip xattr quarantine + Ad-hoc codesign"]
    Security -- Windows --> WinApps["Register User PATH"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Initialize ~/.multigravity/.env"]
    CheckEnv --> Done([Install Complete])
```

---

## 2. Configuration & Data Directory Layout

All gateway configuration, credentials, and logs reside in `~/.multigravity/` (`%USERPROFILE%\.multigravity\` on Windows; automatically migrates legacy `~/.antigravity-mobile/`):

| Path | Purpose | Permissions |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Unified gateway binary (with embedded Web/PWA assets) | `0755` |
| `~/.multigravity/.env` | Global environment configuration | `0600` |
| `~/.multigravity/admin_token` | Admin secret token (auto-generated on first launch) | `0600` |
| `~/.multigravity/auth_salt` | Salted hash secret for paired device tokens | `0600` |
| `~/.multigravity/auth_store.json` | Authorized device registry (name, E2EE key, locale, activity) | `0600` |
| `~/.multigravity/hub_*.json` | Multi-host `mgy hub` / `mgy node` state and authorizations | `0600` |
| `~/.multigravity/logs/` | Rotating daemon logs (`service.log`) | `0755` |

### Core Environment Variables (`~/.multigravity/.env`)

| Variable | Default | Description |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Primary HTTP / WebSocket listen port |
| `MULTIGRAVITY_HOST` | `""` | Bind address (empty = all IPv4 interfaces; `127.0.0.1` = loopback only) |
| `MGY_LANG` | auto | CLI & log language (`en` / `zh` / `zh-Hant` / `ja`) |
| `MULTIGRAVITY_PUBLIC_URL` | empty | Public reverse-proxy URL (e.g. `https://agy.example.com` or `https://agy.example.com:8443`) for QR pairing & auto Origin allowlisting |
| `MULTIGRAVITY_TRUSTED_PROXIES` | loopback | Comma-separated trusted reverse-proxy IPs/CIDRs (e.g. `192.168.1.1,172.17.0.0/16`) for accurate client IP extraction |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Enable IPv4/IPv6 dual-stack listening (see [Reverse Proxy & IPv6 Guide](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | empty / `58943` | Native gateway HTTPS cert chain, private key & dedicated TLS port |
| `MGY_FORCE_E2EE` | `0` | Set to `1` to enforce application-layer AES-256-GCM E2EE over reverse-proxy connections |
| `APNS_ENABLED` / `APNS_RELAY_URL` | `0` / empty | Disabled by default (no third-party relays); enable only with your own self-hosted APNs forwarder |
| `MGY_PUSH_REDACT` | `0` | Set to `1` to redact titles, commands, and paths from push payloads |
| `MGY_PREVENT_SLEEP` | `1` | Task-time idle-sleep prevention (allows display sleep; releases after 2m idle) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Log verbosity (`debug` / `info` / `warn` / `error`) |

---

## 3. Local Verification & Testing Playbook

### Scenario 1: Fresh Online Install & Version Check
```bash
rm -f ~/.local/bin/mgy
curl -fsSL https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.sh | bash
which mgy
mgy version
```

### Scenario 2: Clean-Slate First Run
```bash
rm -rf ~/.multigravity
mgy
```
Expected behavior:
- Automatically generates `.env` and `admin_token`;
- Starts with **zero third-party public tunnels or relay outbound connections**;
- Prints your LAN / Tailscale URLs (plus `MULTIGRAVITY_PUBLIC_URL` if configured) and a one-time pairing QR code.

### Scenario 3: Private Network & Reverse Proxy Verification
1. **Private network test**: Connect from another LAN or Tailscale (`100.64.0.0/10` / `*.ts.net`) device, scan the QR code or enter the 6-char pairing code, and verify live chat and terminal streaming;
2. **Reverse proxy test**: Configure `MULTIGRAVITY_PUBLIC_URL=https://agy.example.com` (and `MULTIGRAVITY_TRUSTED_PROXIES` for off-host proxies), open the proxy URL in a browser, and verify WebSocket upgrades and file previews;
3. **Optional E2EE over reverse proxy**: With `MGY_FORCE_E2EE=1`, verify unencrypted proxied API calls return `HTTP 426` while the Web UI and mobile apps transparently communicate via `/api/v1/e2ee/*`.

### Scenario 4: Core CLI & Auto-Start Background Service
```bash
mgy pair                   # Generate a new 5-minute QR & 6-char code (-hub for Hub code)
mgy list                   # List paired mobile/web devices
mgy clear all              # Revoke all paired devices (or: mgy clear <dev_id>)
mgy cockpit                # Configure Cockpit quota reporting & low-risk refresh policy
mgy hub scan               # Discover LAN mgy hosts for multi-host Hub aggregation

# Native OS auto-start daemon (macOS launchd / Linux systemd / Windows Task Scheduler with zero-admin fallback)
mgy service install        # Register and start the background service
mgy service status         # Check service state and local health probe
mgy service logs -f        # Tail ~/.multigravity/logs/service.log
mgy service restart        # Restart after upgrading or editing .env
mgy service uninstall      # Stop and remove the background service
```

---

## 4. Complete Uninstallation

### Option A: One-Line Online Uninstaller (Recommended)
```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/uninstall.sh | bash
```
```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/uninstall.ps1 | iex
```
*(In Mainland China, prepend `https://ghfast.top/` to the URL.)*

### Option B: Local Uninstaller Flags
```bash
# macOS / Linux / Git Bash
./scripts/uninstall.sh                # Full clean uninstall
./scripts/uninstall.sh --keep-config  # Keep config directory

# Windows PowerShell
.\scripts\uninstall.ps1
.\scripts\uninstall.ps1 -KeepConfig
```

### Option C: Manual Cleanup
```bash
mgy service uninstall 2>/dev/null || true
pkill -f mgy || true
rm -f ~/.local/bin/mgy /usr/local/bin/mgy /opt/homebrew/bin/mgy 2>/dev/null || true
rm -rf ~/.multigravity
```

### Clean Up Shell PATH (Optional)
Edit `~/.zshrc` or `~/.bashrc` and remove the `# Multigravity CLI PATH` and `export PATH="$HOME/.local/bin:$PATH"` lines if no other tools use `~/.local/bin`.

---

## 5. Official Release Asset Matrix

Every official release built by [`.github/workflows/release.yml`](../.github/workflows/release.yml) publishes **8 verified assets**:

| Asset | Target Platform | Notes |
| :--- | :--- | :--- |
| `Multigravity-v<ver>.apk` | Android | Direct release APK signed with our private release key (in-app SHA-256 updater & Obtainium supported) |
| `Multigravity-v<ver>-unsigned.ipa` | iOS | Unsigned IPA for developer sideloading |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Single-arch binary |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Single-arch binary |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Combined arm64 + amd64 fat binary |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Desktop, NAS & headless server support |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Contains `mgy.exe` (untested Windows ARM64 is intentionally excluded) |

---

## 6. FAQ & Troubleshooting

### Q1: `mgy: command not found` right after installation?
Open a new terminal tab or reload your shell profile (`source ~/.zshrc` or `source ~/.bashrc`).

### Q2: `bind: address already in use` on port `58900`?
Another `mgy` instance (often `mgy service`) is already running. Inspect with `mgy service status` or `lsof -i :58900`, and run `mgy service stop` before launching in the foreground.

### Q3: macOS Gatekeeper warning or Linux permission denied after manual copy?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: Pairing times out or reverse proxy returns 403 / WebSocket errors?
1. **Private LAN / VPN**: Ensure client and host are on the same LAN or Tailscale/WireGuard network, router AP isolation is disabled, and firewall allows port `58900`;
2. **Reverse proxy**: Set `MULTIGRAVITY_PUBLIC_URL=https://your-domain(:port)`, forward `Host: $http_host`, `X-Forwarded-Proto`, `X-Forwarded-Host`, `Upgrade`, and `Connection`, and configure `MULTIGRAVITY_TRUSTED_PROXIES` for off-host proxies;
3. **Further reverse-proxy & IPv6 guidance**: See [Reverse Proxy & IPv6 Direct Guide](ipv6_direct_guide_en.md).
