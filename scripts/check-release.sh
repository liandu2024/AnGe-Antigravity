#!/usr/bin/env bash
set -euo pipefail

# Validate the checked-out release before using its tag for native assets or
# injecting it into the gateway. A prerelease shares the native base version.
cd "$(dirname "${BASH_SOURCE[0]}")/.."
tag="${1:-}"
if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$ ]] || [ "${#tag}" -gt 64 ]; then
    echo "Invalid release tag: $tag" >&2
    exit 1
fi
base="${tag%%-*}"
source_version="$(sed -nE 's/^var[[:space:]]+Version[[:space:]]*=[[:space:]]*"([0-9]+\.[0-9]+\.[0-9]+)".*/v\1/p' cmd/gateway/main.go)"
if [ "$base" != "$source_version" ]; then
    echo "Release tag $tag does not match gateway $source_version" >&2
    exit 1
fi

# Reuse the version script's validation for all iOS, Android and workflow
# entries. With the full tag history it also rejects a stale source release.
./scripts/bump-version.sh --dry-run patch >/dev/null
if [ "$tag" != "$base" ] && git show-ref --verify --quiet "refs/tags/$base"; then
    echo "Prerelease $tag must precede the stable tag $base" >&2
    exit 1
fi
if git show-ref --verify --quiet "refs/tags/$tag" && [ "$(git rev-list -n 1 "refs/tags/$tag")" != "$(git rev-parse HEAD)" ]; then
    echo "Tag $tag belongs to a different commit" >&2
    exit 1
fi
