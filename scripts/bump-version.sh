#!/usr/bin/env bash
set -euo pipefail

# Atomically bump AnGe-Gravity version + native build numbers across:
#   - cmd/gateway/main.go                    (var Version = "X.Y.Z")
#   - ios/Multigravity.xcodeproj/project.pbxproj (MARKETING_VERSION & CURRENT_PROJECT_VERSION + 1)
#   - android/app/build.gradle.kts           (versionName & versionCode + 1)
#   - .github/workflows/release.yml          (default workflow_dispatch tag)
#
# Usage:
#   ./scripts/bump-version.sh patch
#   ./scripts/bump-version.sh minor
#   ./scripts/bump-version.sh major
#   ./scripts/bump-version.sh 1.6.0
#   ./scripts/bump-version.sh --dry-run minor

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

DRY_RUN=0
if [ "${1:-}" = "--dry-run" ]; then
  DRY_RUN=1
  shift
fi

BUMP_ARG="${1:-}"
if [ -z "$BUMP_ARG" ]; then
  echo "Usage: $0 [--dry-run] <patch|minor|major|X.Y.Z>" >&2
  exit 1
fi

python3 - "$BUMP_ARG" "$DRY_RUN" <<'PY'
import re
import sys
from pathlib import Path

arg = sys.argv[1].strip().lstrip("v")
dry_run = sys.argv[2] == "1"

main_go = Path("cmd/gateway/main.go")
pbxproj = Path("ios/Multigravity.xcodeproj/project.pbxproj")
gradle = Path("android/app/build.gradle.kts")
workflow = Path(".github/workflows/release.yml")

main_text = main_go.read_text(encoding="utf-8")
m = re.search(r'^var\s+Version\s*=\s*"(\d+)\.(\d+)\.(\d+)"', main_text, re.M)
if not m:
    sys.exit("ERROR: could not parse var Version in cmd/gateway/main.go")
cur_maj, cur_min, cur_pat = map(int, m.groups())
cur_ver = f"{cur_maj}.{cur_min}.{cur_pat}"

if arg == "patch":
    new_ver = f"{cur_maj}.{cur_min}.{cur_pat + 1}"
elif arg == "minor":
    new_ver = f"{cur_maj}.{cur_min + 1}.0"
elif arg == "major":
    new_ver = f"{cur_maj + 1}.0.0"
elif re.fullmatch(r"\d+\.\d+\.\d+", arg):
    new_ver = arg
else:
    sys.exit(f"ERROR: invalid version/bump argument: {arg}")

if new_ver == cur_ver:
    sys.exit(f"ERROR: target version {new_ver} is identical to current version {cur_ver}; version must strictly increase.")

pbx_text = pbxproj.read_text(encoding="utf-8")
ios_builds = [int(x) for x in re.findall(r"CURRENT_PROJECT_VERSION\s*=\s*(\d+);", pbx_text)]
if not ios_builds:
    sys.exit("ERROR: could not parse CURRENT_PROJECT_VERSION in project.pbxproj")
cur_ios_build = max(ios_builds)
new_ios_build = cur_ios_build + 1

gradle_text = gradle.read_text(encoding="utf-8")
gm = re.search(r"versionCode\s*=\s*(\d+)", gradle_text)
if not gm:
    sys.exit("ERROR: could not parse versionCode in android/app/build.gradle.kts")
cur_android_code = int(gm.group(1))
new_android_code = cur_android_code + 1

wf_text = workflow.read_text(encoding="utf-8")

new_main = re.sub(
    r'^(var\s+Version\s*=\s*")\d+\.\d+\.\d+(")',
    rf'\g<1>{new_ver}\g<2>',
    main_text,
    count=1,
    flags=re.M,
)
new_pbx = re.sub(
    r"(MARKETING_VERSION\s*=\s*)\d+\.\d+\.\d+(;)",
    rf"\g<1>{new_ver}\g<2>",
    pbx_text,
)
new_pbx = re.sub(
    r"(CURRENT_PROJECT_VERSION\s*=\s*)\d+(;)",
    rf"\g<1>{new_ios_build}\g<2>",
    new_pbx,
)
new_gradle = re.sub(
    r"(versionCode\s*=\s*)\d+",
    rf"\g<1>{new_android_code}",
    gradle_text,
    count=1,
)
new_gradle = re.sub(
    r'(versionName\s*=\s*")\d+\.\d+\.\d+(")',
    rf'\g<1>{new_ver}\g<2>',
    new_gradle,
    count=1,
)
new_wf = re.sub(
    r"(default:\s*'v)\d+\.\d+\.\d+(')",
    rf"\g<1>{new_ver}\g<2>",
    wf_text,
)
new_wf = re.sub(
    r"(TAG_NAME=\"\$\{INPUT_TAG:-v)\d+\.\d+\.\d+(\}\")",
    rf"\g<1>{new_ver}\g<2>",
    new_wf,
)

prefix = "[DRY-RUN] " if dry_run else ""
print(f"{prefix}Version:       {cur_ver} -> {new_ver} (tag v{new_ver})")
print(f"{prefix}iOS Build:     {cur_ios_build} -> {new_ios_build}")
print(f"{prefix}Android Code:  {cur_android_code} -> {new_android_code}")

if not dry_run:
    main_go.write_text(new_main, encoding="utf-8")
    pbxproj.write_text(new_pbx, encoding="utf-8")
    gradle.write_text(new_gradle, encoding="utf-8")
    workflow.write_text(new_wf, encoding="utf-8")
    print("Updated: cmd/gateway/main.go, ios/Multigravity.xcodeproj/project.pbxproj, android/app/build.gradle.kts, .github/workflows/release.yml")
PY
