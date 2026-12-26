#!/usr/bin/env bash
set -euo pipefail

# Shared release archive packager & verifier for AnGe-Gravity.
#
# Why dual regular-file members:
#   The v1.7.0 self-updater only extracts regular files (tar.TypeReg, non-symlink)
#   named agy[.exe], mgy[.exe], or gateway[.exe], while >= v1.7.1 prefers aggy[.exe].
#   Packing byte-identical regular files (`aggy` + `gateway`, or `aggy.exe` + `gateway.exe`)
#   ensures seamless in-place upgrades from v1.7.0 without symlink tar extraction bugs.
#
# Usage:
#   ./scripts/package-release-archive.sh <src_aggy_binary> <out_archive_path>
#   ./scripts/package-release-archive.sh --verify <archive_path> [<archive_path> ...]

if [ "${1:-}" = "--verify" ]; then
  shift
  if [ "$#" -lt 1 ]; then
    echo "Usage: $0 --verify <archive_path> [<archive_path> ...]" >&2
    exit 1
  fi
  python3 - "$@" <<'PY'
import hashlib
import os
import stat
import sys
import tarfile
import zipfile
from pathlib import Path

archives = sys.argv[1:]
for raw_path in archives:
    p = Path(raw_path)
    if not p.is_file():
        sys.exit(f"ERROR: release archive not found: {p}")
    lower = p.name.lower()
    if lower.endswith(".zip"):
        expected = ("aggy.exe", "gateway.exe")
        digests = {}
        with zipfile.ZipFile(p, "r") as zf:
            infos = {os.path.basename(info.filename.replace("\\", "/")): info for info in zf.infolist() if not info.is_dir()}
            for req in expected:
                if req not in infos:
                    sys.exit(f"ERROR: {p} is missing required regular file member '{req}'")
                info = infos[req]
                unix_mode = (info.external_attr >> 16) & 0xFFFF
                if unix_mode and stat.S_ISLNK(unix_mode):
                    sys.exit(f"ERROR: {p} member '{req}' is a symlink; regular file required for v1.7.0 updater")
                data = zf.read(info.filename)
                if not data:
                    sys.exit(f"ERROR: {p} member '{req}' is empty")
                digests[req] = hashlib.sha256(data).hexdigest()
        if digests["aggy.exe"] != digests["gateway.exe"]:
            sys.exit(f"ERROR: {p} SHA-256 mismatch between aggy.exe ({digests['aggy.exe']}) and gateway.exe ({digests['gateway.exe']})")
        print(f"VERIFIED {p.name}: aggy.exe + gateway.exe (sha256={digests['aggy.exe'][:16]}...)")
    elif lower.endswith(".tar.gz") or lower.endswith(".tgz"):
        expected = ("aggy", "gateway")
        digests = {}
        with tarfile.open(p, "r:gz") as tf:
            members = {}
            for m in tf.getmembers():
                base = os.path.basename(m.name)
                if base in expected:
                    if not m.isfile() or m.issym() or m.islnk() or m.type != tarfile.REGTYPE:
                        sys.exit(f"ERROR: {p} member '{base}' has tar type {m.type!r}; regular file required for v1.7.0 updater")
                    fobj = tf.extractfile(m)
                    if fobj is None:
                        sys.exit(f"ERROR: {p} member '{base}' could not be read")
                    data = fobj.read()
                    if not data:
                        sys.exit(f"ERROR: {p} member '{base}' is empty")
                    members[base] = m
                    digests[base] = hashlib.sha256(data).hexdigest()
            for req in expected:
                if req not in digests:
                    sys.exit(f"ERROR: {p} is missing required regular file member '{req}'")
        if digests["aggy"] != digests["gateway"]:
            sys.exit(f"ERROR: {p} SHA-256 mismatch between aggy ({digests['aggy']}) and gateway ({digests['gateway']})")
        print(f"VERIFIED {p.name}: aggy + gateway (sha256={digests['aggy'][:16]}...)")
    else:
        sys.exit(f"ERROR: unsupported archive extension: {p}")
PY
  exit 0
fi

if [ "$#" -ne 2 ]; then
  echo "Usage: $0 <src_aggy_binary> <out_archive_path>" >&2
  echo "   or: $0 --verify <archive_path> [<archive_path> ...]" >&2
  exit 1
fi

SRC_BIN="$1"
OUT_ARCHIVE="$2"

python3 - "$SRC_BIN" "$OUT_ARCHIVE" <<'PY'
import hashlib
import io
import os
import sys
import tarfile
import time
import zipfile
from pathlib import Path

src = Path(sys.argv[1])
out = Path(sys.argv[2])

if not src.is_file() or src.is_symlink():
    sys.exit(f"ERROR: source binary must be an existing regular file: {src}")

payload = src.read_bytes()
if not payload:
    sys.exit(f"ERROR: source binary is empty: {src}")

out.parent.mkdir(parents=True, exist_ok=True)
mtime = int(src.stat().st_mtime) if src.exists() else int(time.time())
lower = out.name.lower()

if lower.endswith(".zip"):
    entries = ("aggy.exe", "gateway.exe")
    tmp_out = out.with_suffix(out.suffix + ".tmp")
    with zipfile.ZipFile(tmp_out, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
        dt = time.gmtime(mtime)[:6]
        for name in entries:
            zi = zipfile.ZipInfo(filename=name, date_time=dt)
            zi.compress_type = zipfile.ZIP_DEFLATED
            # Regular file 0o100755 in upper 16 bits.
            zi.external_attr = (0o100755 & 0xFFFF) << 16
            zf.writestr(zi, payload)
    os.replace(tmp_out, out)
elif lower.endswith(".tar.gz") or lower.endswith(".tgz"):
    entries = ("aggy", "gateway")
    tmp_out = out.with_suffix(out.suffix + ".tmp")
    with open(tmp_out, "wb") as raw_f:
        with tarfile.open(fileobj=raw_f, mode="w:gz", compresslevel=9) as tf:
            for name in entries:
                ti = tarfile.TarInfo(name=name)
                ti.type = tarfile.REGTYPE
                ti.size = len(payload)
                ti.mode = 0o755
                ti.mtime = mtime
                ti.uid = 0
                ti.gid = 0
                ti.uname = "root"
                ti.gname = "root"
                tf.addfile(ti, io.BytesIO(payload))
    os.replace(tmp_out, out)
else:
    sys.exit(f"ERROR: unsupported output archive format: {out}")

digest = hashlib.sha256(payload).hexdigest()
print(f"PACKAGED {out} ({', '.join(entries)}; binary_sha256={digest[:16]}...)")
PY

"$0" --verify "$OUT_ARCHIVE" >/dev/null
