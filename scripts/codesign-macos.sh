#!/usr/bin/env bash
set -euo pipefail

STRICT="${AGY_REQUIRE_STABLE_SIGNATURE:-0}"
BIN_PATH="${1:-}"
if [ -z "${BIN_PATH}" ] || [ ! -e "${BIN_PATH}" ]; then
    echo "Missing signing input" >&2
    exit 1
fi

if [ "$(uname -s)" != "Darwin" ]; then exit 0; fi
if ! command -v codesign >/dev/null 2>&1; then
    if [ "${STRICT}" = "1" ]; then echo "Missing codesign" >&2; exit 1; fi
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

if [ "${STRICT}" = "1" ]; then
    if [ -z "${SIGN_ID}" ] || [ "${SIGN_ID}" = "-" ] || [ "${IDENTIFIER}" != "com.ange.gravity.agy" ]; then
        echo "A stable Apple signing identity and com.ange.gravity.agy identifier are required for local installation" >&2
        exit 1
    fi
    codesign --force --sign "${SIGN_ID}" --identifier "${IDENTIFIER}" --timestamp=none "${BIN_PATH}"
    codesign --verify --strict -R='identifier "com.ange.gravity.agy" and anchor apple generic' "${BIN_PATH}"
    exit 0
fi

if [ -n "${SIGN_ID}" ] && [ "${SIGN_ID}" != "-" ]; then
    if codesign --force --sign "${SIGN_ID}" --identifier "${IDENTIFIER}" --timestamp=none "${BIN_PATH}" 2>/dev/null; then
        exit 0
    fi
fi

# Fallback to ad-hoc signing with a fixed identifier when no Apple certificate is
# available or Keychain access is unavailable in a headless session.
codesign --force --sign - --identifier "${IDENTIFIER}" "${BIN_PATH}" 2>/dev/null || true
