#!/usr/bin/env bash
set -euo pipefail

cat >&2 <<'NOTICE'
AnGe-Gravity v2 使用账号会话。请登录网关 /admin，在个人设置中查看当前账号的登录会话。
Device pairing was retired in v2. Sign in at /admin and view active sessions in personal settings.
NOTICE
exit 2
