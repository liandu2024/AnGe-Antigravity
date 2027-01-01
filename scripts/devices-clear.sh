#!/usr/bin/env bash
set -euo pipefail

cat >&2 <<'NOTICE'
AnGe-Gravity v2 已停用设备配对。本次操作没有删除数据。
请登录 /admin，在个人设置中下线设备。管理员可在「用户与权限」中清除指定成员的会话。
Device pairing was retired in v2. No data was removed.
Use /admin to sign out devices in personal settings. Administrators can revoke member sessions under Users & Permissions.
NOTICE
exit 2
