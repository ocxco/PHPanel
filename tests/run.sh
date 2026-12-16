#!/usr/bin/env bash
set -euo pipefail

project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$project_root"
overlay="$(mktemp "${TMPDIR:-/tmp}/phpanel-tests.XXXXXX.json")"
trap 'rm -f "$overlay"' EXIT

python3 - "$project_root" "$overlay" <<'PY'
import json, pathlib, sys
root = pathlib.Path(sys.argv[1])
replace = {}
for source, target in [("app", ""), ("panel", "internal/panel"), ("release", "internal/release"), ("updater", "internal/updater")]:
    directory = root / "tests" / source
    for path in directory.glob("*_test.go"):
        virtual = root / target / path.name
        replace[str(virtual)] = str(path)
pathlib.Path(sys.argv[2]).write_text(json.dumps({"Replace": replace}), encoding="utf-8")
PY

exec go test -overlay "$overlay" ./... -count=1 -timeout "${TIMEOUT:-90s}" "$@"
