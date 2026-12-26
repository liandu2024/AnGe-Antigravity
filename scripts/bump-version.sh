#!/usr/bin/env bash
set -euo pipefail

# Atomically bump AnGe-Gravity version + native build numbers across:
#   - cmd/gateway/main.go                        (var Version = "X.Y.Z")
#   - ios/Multigravity.xcodeproj/project.pbxproj (MARKETING_VERSION & CURRENT_PROJECT_VERSION + 1)
#   - android/app/build.gradle.kts               (versionName & versionCode + 1)
#   - .github/workflows/release.yml              (default workflow_dispatch tag)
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
import errno
import os
import re
import stat
import subprocess
import sys
from pathlib import Path

arg = sys.argv[1].strip().lstrip("v")
dry_run = sys.argv[2] == "1"

main_go = Path("cmd/gateway/main.go")
pbxproj = Path("ios/Multigravity.xcodeproj/project.pbxproj")
gradle = Path("android/app/build.gradle.kts")
workflow = Path(".github/workflows/release.yml")
targets = [main_go, pbxproj, gradle, workflow]

orig_bytes = {}
orig_modes = {}
for p in targets:
    if not p.is_file():
        sys.exit(f"ERROR: target file not found: {p}")
    st = p.stat()
    orig_modes[p] = stat.S_IMODE(st.st_mode)
    orig_bytes[p] = p.read_bytes()

main_text = orig_bytes[main_go].decode("utf-8")
m = re.search(r'^var\s+Version\s*=\s*"(\d+)\.(\d+)\.(\d+)"', main_text, re.M)
if not m:
    sys.exit("ERROR: could not parse var Version in cmd/gateway/main.go")
cur_maj, cur_min, cur_pat = map(int, m.groups())
cur_tuple = (cur_maj, cur_min, cur_pat)
cur_ver = f"{cur_maj}.{cur_min}.{cur_pat}"

if arg == "patch":
    new_tuple = (cur_maj, cur_min, cur_pat + 1)
elif arg == "minor":
    new_tuple = (cur_maj, cur_min + 1, 0)
elif arg == "major":
    new_tuple = (cur_maj + 1, 0, 0)
elif re.fullmatch(r"\d+\.\d+\.\d+", arg):
    new_tuple = tuple(int(x) for x in arg.split("."))
else:
    sys.exit(f"ERROR: invalid version/bump argument: {arg}")

new_ver = f"{new_tuple[0]}.{new_tuple[1]}.{new_tuple[2]}"

if new_tuple == cur_tuple:
    sys.exit(f"ERROR: target version {new_ver} is identical to current version {cur_ver}; version must strictly increase.")
if new_tuple < cur_tuple:
    sys.exit(f"ERROR: target version {new_ver} is older than current version {cur_ver}; version downgrade is not allowed.")

tag_proc = subprocess.run(
    ["git", "tag", "-l", "v[0-9]*.[0-9]*.[0-9]*"],
    capture_output=True,
    text=True,
    check=False,
)
if tag_proc.returncode == 0:
    raw_tags = [line.strip() for line in tag_proc.stdout.splitlines() if line.strip()]
    target_tag = f"v{new_ver}"
    if target_tag in raw_tags:
        sys.exit(f"ERROR: git tag {target_tag} already exists; target version must be unused.")
    stable_tags = []
    for tg in raw_tags:
        tm = re.fullmatch(r"v(\d+)\.(\d+)\.(\d+)", tg)
        if tm:
            stable_tags.append(((int(tm.group(1)), int(tm.group(2)), int(tm.group(3))), tg))
    if stable_tags:
        max_tag_tuple, max_tag_name = max(stable_tags, key=lambda item: item[0])
        if new_tuple <= max_tag_tuple:
            sys.exit(
                f"ERROR: target version {new_ver} must be strictly greater than highest existing release tag {max_tag_name}."
            )

pbx_text = orig_bytes[pbxproj].decode("utf-8")
raw_ios_marketing = re.findall(r"MARKETING_VERSION\s*=\s*([^;]+);", pbx_text)
re_ios_marketing = re.compile(r'(MARKETING_VERSION\s*=\s*)("?)(\d+\.\d+\.\d+)\2(\s*;)')
matched_ios_marketing = re_ios_marketing.findall(pbx_text)
if not raw_ios_marketing or len(matched_ios_marketing) != len(raw_ios_marketing):
    sys.exit("ERROR: could not parse all MARKETING_VERSION entries consistently in project.pbxproj")
for _, _, iv, _ in matched_ios_marketing:
    if iv != cur_ver:
        sys.exit(
            f"ERROR: version drift detected in {pbxproj}: MARKETING_VERSION={iv!r} does not match cmd/gateway/main.go ({cur_ver})"
        )

raw_ios_builds = re.findall(r"CURRENT_PROJECT_VERSION\s*=\s*([^;]+);", pbx_text)
re_ios_build = re.compile(r'(CURRENT_PROJECT_VERSION\s*=\s*)("?)(\d+)\2(\s*;)')
matched_ios_builds = re_ios_build.findall(pbx_text)
if not raw_ios_builds or len(matched_ios_builds) != len(raw_ios_builds):
    sys.exit("ERROR: could not parse all CURRENT_PROJECT_VERSION entries consistently in project.pbxproj")
ios_builds = [int(tok) for _, _, tok, _ in matched_ios_builds]
if any(b <= 0 for b in ios_builds):
    sys.exit("ERROR: CURRENT_PROJECT_VERSION must be a positive integer in project.pbxproj")
if len(set(ios_builds)) != 1:
    sys.exit(f"ERROR: inconsistent CURRENT_PROJECT_VERSION values in {pbxproj}: {sorted(set(ios_builds))}")
cur_ios_build = ios_builds[0]
new_ios_build = cur_ios_build + 1

gradle_text = orig_bytes[gradle].decode("utf-8")
raw_gradle_vname_assigns = re.findall(r"\bversionName\s*=", gradle_text)
re_gradle_vname = re.compile(r'(\bversionName\s*=\s*")([^"]+)(")')
matched_gradle_vnames = re_gradle_vname.findall(gradle_text)
if not matched_gradle_vnames or len(matched_gradle_vnames) != len(raw_gradle_vname_assigns):
    sys.exit("ERROR: could not parse all versionName assignments consistently in android/app/build.gradle.kts")
for _, gv, _ in matched_gradle_vnames:
    if gv != cur_ver:
        sys.exit(
            f"ERROR: version drift detected in {gradle}: versionName={gv!r} does not match cmd/gateway/main.go ({cur_ver})"
        )

raw_gradle_vcode_assigns = re.findall(r"\bversionCode\s*=", gradle_text)
re_gradle_vcode = re.compile(r"(\bversionCode\s*=\s*)(-?[0-9]+)(?=[ \t]*(?:;|}|//|\r?$))", re.M)
matched_gradle_vcodes = re_gradle_vcode.findall(gradle_text)
if not matched_gradle_vcodes or len(matched_gradle_vcodes) != len(raw_gradle_vcode_assigns):
    sys.exit("ERROR: could not parse all versionCode assignments consistently in android/app/build.gradle.kts")
gradle_code_ints = [int(c) for _, c in matched_gradle_vcodes]
if any(c <= 0 for c in gradle_code_ints) or len(set(gradle_code_ints)) != 1:
    sys.exit("ERROR: invalid or drifting versionCode values in android/app/build.gradle.kts")
cur_android_code = gradle_code_ints[0]
new_android_code = cur_android_code + 1

wf_text = orig_bytes[workflow].decode("utf-8")
re_wf_default = re.compile(r"(default:\s*'v)([^']+)(')")
re_wf_fallback = re.compile(r'(TAG_NAME="\$\{INPUT_TAG:-v)([^}]+)(\}")')
wf_defaults = [m[1] for m in re_wf_default.findall(wf_text)]
wf_fallbacks = [m[1] for m in re_wf_fallback.findall(wf_text)]
if not wf_defaults or not wf_fallbacks:
    sys.exit("ERROR: could not parse release tag defaults in .github/workflows/release.yml")
for wv in wf_defaults + wf_fallbacks:
    if wv != cur_ver:
        sys.exit(
            f"ERROR: version drift detected in {workflow}: tag v{wv} does not match cmd/gateway/main.go (v{cur_ver})"
        )

new_main, n_main = re.subn(
    r'^(var\s+Version\s*=\s*")\d+\.\d+\.\d+(")',
    rf'\g<1>{new_ver}\g<2>',
    main_text,
    count=1,
    flags=re.M,
)
if n_main != 1:
    sys.exit("ERROR: expected exactly 1 var Version replacement in cmd/gateway/main.go")

new_pbx, n_pbx_ver = re_ios_marketing.subn(
    rf"\g<1>\g<2>{new_ver}\g<2>;",
    pbx_text,
)
new_pbx, n_pbx_build = re_ios_build.subn(
    rf"\g<1>\g<2>{new_ios_build}\g<2>;",
    new_pbx,
)
if n_pbx_ver != len(raw_ios_marketing) or n_pbx_build != len(raw_ios_builds):
    sys.exit("ERROR: replacement count mismatch for MARKETING_VERSION or CURRENT_PROJECT_VERSION in project.pbxproj")

new_gradle, n_gradle_code = re_gradle_vcode.subn(
    rf"\g<1>{new_android_code}",
    gradle_text,
)
new_gradle, n_gradle_name = re_gradle_vname.subn(
    rf"\g<1>{new_ver}\g<3>",
    new_gradle,
)
if n_gradle_code != len(matched_gradle_vcodes) or n_gradle_name != len(matched_gradle_vnames):
    sys.exit("ERROR: replacement count mismatch for versionCode or versionName in android/app/build.gradle.kts")

new_wf, n_wf_default = re_wf_default.subn(
    rf"\g<1>{new_ver}\g<3>",
    wf_text,
)
new_wf, n_wf_fallback = re_wf_fallback.subn(
    rf"\g<1>{new_ver}\g<3>",
    new_wf,
)
if n_wf_default != len(wf_defaults) or n_wf_fallback != len(wf_fallbacks):
    sys.exit("ERROR: replacement count mismatch for release version tag in .github/workflows/release.yml")

# Post-replacement verification barrier: ensure zero stale values remain before writing any file.
post_ios_vers = [v.strip().strip('"') for v in re.findall(r"MARKETING_VERSION\s*=\s*([^;]+);", new_pbx)]
post_ios_builds = [v.strip().strip('"') for v in re.findall(r"CURRENT_PROJECT_VERSION\s*=\s*([^;]+);", new_pbx)]
post_gradle_vers = [m[1] for m in re_gradle_vname.findall(new_gradle)]
post_gradle_codes = [m[1] for m in re_gradle_vcode.findall(new_gradle)]
post_wf_vers = [m[1] for m in re_wf_default.findall(new_wf)] + [m[1] for m in re_wf_fallback.findall(new_wf)]
if (
    len(post_ios_vers) != len(raw_ios_marketing)
    or any(v != new_ver for v in post_ios_vers)
    or len(post_ios_builds) != len(raw_ios_builds)
    or any(b != str(new_ios_build) for b in post_ios_builds)
    or len(post_gradle_vers) != len(matched_gradle_vnames)
    or any(v != new_ver for v in post_gradle_vers)
    or len(post_gradle_codes) != len(matched_gradle_vcodes)
    or any(c != str(new_android_code) for c in post_gradle_codes)
    or any(v != new_ver for v in post_wf_vers)
):
    sys.exit("ERROR: post-replacement verification failed; aborting without modifying target files")

new_payloads = {
    main_go: new_main.encode("utf-8"),
    pbxproj: new_pbx.encode("utf-8"),
    gradle: new_gradle.encode("utf-8"),
    workflow: new_wf.encode("utf-8"),
}

prefix = "[DRY-RUN] " if dry_run else ""
print(f"{prefix}Version:       {cur_ver} -> {new_ver} (tag v{new_ver})")
print(f"{prefix}iOS Build:     {cur_ios_build} -> {new_ios_build}")
print(f"{prefix}Android Code:  {cur_android_code} -> {new_android_code}")

if dry_run:
    sys.exit(0)

# Pre-flight writability check before creating or modifying any file on disk.
for p in targets:
    cur_mode = stat.S_IMODE(p.stat().st_mode)
    if (cur_mode & 0o222) == 0 or not os.access(p, os.W_OK):
        raise PermissionError(errno.EACCES, "Permission denied", str(p))
    if not os.access(p.parent, os.W_OK):
        raise PermissionError(errno.EACCES, "Directory not writable", str(p.parent))

pid = os.getpid()
staged_paths = {}
backup_paths = {}
replaced = []
fail_after_raw = os.environ.get("AGY_BUMP_FAIL_AFTER_STEP", "").strip()
fail_after_step = int(fail_after_raw) if fail_after_raw.isdigit() else 0


def write_synced_temp(temp_path: Path, payload: bytes, mode: int) -> None:
    fd = os.open(str(temp_path), os.O_WRONLY | os.O_CREAT | os.O_TRUNC, mode)
    try:
        view = memoryview(payload)
        written = 0
        while written < len(payload):
            written += os.write(fd, view[written:])
        os.fsync(fd)
    finally:
        os.close(fd)
    os.chmod(temp_path, mode)


try:
    # 1. Persist same-directory byte backups and fully written temp files before touching any target.
    for p in targets:
        bak = p.parent / f".{p.name}.bump-bak-{pid}"
        stg = p.parent / f".{p.name}.bump-tmp-{pid}"
        write_synced_temp(bak, orig_bytes[p], orig_modes[p])
        backup_paths[p] = bak
        write_synced_temp(stg, new_payloads[p], orig_modes[p])
        staged_paths[p] = stg

    # 2. Replace sequentially; any mid-flight error triggers full byte-for-byte rollback of prior files.
    for idx, p in enumerate(targets, start=1):
        cur_mode = stat.S_IMODE(p.stat().st_mode)
        if (cur_mode & 0o222) == 0 or not os.access(p, os.W_OK):
            raise PermissionError(errno.EACCES, "Permission denied", str(p))
        os.replace(staged_paths[p], p)
        del staged_paths[p]
        replaced.append(p)
        if fail_after_step > 0 and idx == fail_after_step:
            raise OSError(errno.EIO, f"Injected mid-flight bump failure after step {idx}", str(p))

    print(
        "Updated: cmd/gateway/main.go, ios/Multigravity.xcodeproj/project.pbxproj, "
        "android/app/build.gradle.kts, .github/workflows/release.yml"
    )
except BaseException as exc:
    rollback_errors = []
    for p in reversed(replaced):
        try:
            bak = backup_paths.get(p)
            if bak is not None and bak.exists():
                os.replace(bak, p)
                del backup_paths[p]
            else:
                rb_tmp = p.parent / f".{p.name}.bump-rb-{pid}"
                write_synced_temp(rb_tmp, orig_bytes[p], orig_modes[p])
                os.replace(rb_tmp, p)
            os.chmod(p, orig_modes[p])
        except BaseException as rb_exc:
            try:
                os.chmod(p, orig_modes[p] | 0o200)
                p.write_bytes(orig_bytes[p])
                os.chmod(p, orig_modes[p])
            except BaseException:
                rollback_errors.append(f"{p}: {rb_exc}")
    if rollback_errors:
        print(f"CRITICAL: rollback encountered errors: {'; '.join(rollback_errors)}", file=sys.stderr)
    raise exc
finally:
    for tmp_map in (staged_paths, backup_paths):
        for tmp_file in list(tmp_map.values()):
            try:
                if tmp_file.exists():
                    tmp_file.unlink()
            except OSError:
                pass
PY
