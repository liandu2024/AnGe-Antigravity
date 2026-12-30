# Contributing to AnGe-Antigravity

Thank you for your interest in contributing to **AnGe-Antigravity** (`https://github.com/liandu2024/AnGe-Antigravity`).

## Repository Map

| Path | Description |
| :--- | :--- |
| `cmd/gateway/` | Local `aggy` gateway CLI entrypoint, pairing, service manager, updater, and runtime bootstrap |
| `internal/` | Go gateway core (`auth`, `proxy`, `e2ee`, `hub`, `cockpit`, `notifier`, `inspector`, `netutil`, `localtls`, `updater`, etc.) |
| `web/` | Embedded PC Desktop Workbench, Mobile Web/PWA, and `/admin` console (vanilla HTML/CSS/JS) |
| `android/` | Native Kotlin + Jetpack Compose Android client |
| `ios/` | Native SwiftUI iOS / iPadOS client |
| `scripts/` | Installers and operational scripts |
| `docs/` | Deployment, reverse-proxy, IPv6, Hub, and RPC integration guides |

## Core Principles

1. **Private-Network & Reverse-Proxy First**: Do not introduce mandatory public tunnels, third-party cloud relays, analytics, or telemetry.
2. **Proxy & Auth Safety**: Never grant loopback or private-LAN implicit trust to requests carrying reverse-proxy headers (`X-Forwarded-*`, `Forwarded`, etc.).
3. **Clean Verification**: Never commit secrets, `.env` files, tokens, signing keystores, or local machine paths.

## Local Verification

```bash
# Go gateway
go vet ./...
go build ./...
go test -race -count=1 ./...

# Web / Workbench
for f in web/js/*.js web/sw.js web/admin.js web/_chatgpt/assets/*.js internal/proxy/*.js; do node --check "$f" || exit 1; done
node --test web/*_test.mjs

# Android
(cd android && ./gradlew compileReleaseKotlin testDirectDebugUnitTest testPlayDebugUnitTest --no-daemon)
```
