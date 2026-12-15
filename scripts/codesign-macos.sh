#!/usr/bin/env bash
set -euo pipefail

BIN_PATH="${1:-}"
if [ -z "${BIN_PATH}" ] || [ ! -f "${BIN_PATH}" ]; then
    exit 0
fi

if [ "$(uname -s)" != "Darwin" ] || ! command -v codesign >/dev/null 2>&1; then
    exit 0
fi

IDENTIFIER="${AGY_CODESIGN_IDENTIFIER:-com.ange.gravity.agy}"
SIGN_ID="${AGY_CODESIGN_ID:-}"

# Prefer a valid Apple signing certificate from Keychain so macOS TCC pins folder
# permissions (e.g. Documents) to a stable Designated Requirement (identifier +
# Team ID) rather than a per-build ad-hoc CDHash that triggers prompts on rebuild.
if [ -z "${SIGN_ID}" ] && command -v security >/dev/null 2>&1; then
    IDENTITIES="$(security find-identity -v -p codesigning 2>/dev/null || true)"
    SIGN_ID="$(printf '%s\n' "${IDENTITIES}" | awk '/"Developer ID Application:/ {print $2; exit}')"
    if [ -z "${SIGN_ID}" ]; then
        SIGN_ID="$(printf '%s\n' "${IDENTITIES}" | awk '/"Apple Development:/ {print $2; exit}')"
    fi
fi

if [ -n "${SIGN_ID}" ] && [ "${SIGN_ID}" != "-" ]; then
    if codesign --force --sign "${SIGN_ID}" --identifier "${IDENTIFIER}" --timestamp=none "${BIN_PATH}" 2>/dev/null; then
        exit 0
    fi
fi

# Fallback to ad-hoc signing with a fixed identifier when no Apple certificate is
# available or Keychain access is unavailable in a headless session.
codesign --force --sign - --identifier "${IDENTIFIER}" "${BIN_PATH}" 2>/dev/null || true
