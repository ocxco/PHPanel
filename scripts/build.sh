#!/usr/bin/env bash
set -euo pipefail

project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$project_root"

mkdir -p build/bin
if [[ ! -d frontend/node_modules ]]; then
  npm --prefix frontend ci
fi
npm --prefix frontend run build

go build -trimpath -ldflags '-s -w' -o build/bin/phpanel-cli ./cmd/phpanel-cli
go build -trimpath -ldflags '-s -w' -o build/bin/phpanel-service ./cmd/phpanel-service

wails_args=(build -s -m -nosyncgomod -platform linux/amd64 -o PHPanel)
if command -v wails >/dev/null 2>&1; then
  wails "${wails_args[@]}"
else
  go run github.com/wailsapp/wails/v2/cmd/wails@v2.11.0 "${wails_args[@]}"
fi

for binary in PHPanel phpanel-cli phpanel-service; do
  if [[ ! -f "build/bin/$binary" ]]; then
    echo "构建产物缺失: build/bin/$binary" >&2
    exit 1
  fi
  chmod 0755 "build/bin/$binary"
done
