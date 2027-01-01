#!/usr/bin/env bash
set -euo pipefail

cat >&2 <<'NOTICE'
AnGe-Gravity v2 已停用设备扫码配对。请升级客户端，输入网关地址后用账号密码或 OIDC 登录。
首次在网关 /admin 设置 admin 密码。Hub 节点组网仍可用 aggy pair -hub。
Device QR pairing was retired in v2. Update the app and sign in at the gateway URL.
Set the initial admin password at /admin. Hub nodes still use aggy pair -hub.
NOTICE
exit 2
