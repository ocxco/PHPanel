#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: bash scripts/package-linux.sh --version 0.1.0 [--skip-build] [--output-directory dist] [--binaries-directory build/bin]
EOF
}

version=""
skip_build=0
output_directory="dist"
binaries_directory="build/bin"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --version) version="${2:-}"; shift 2 ;;
    --skip-build) skip_build=1; shift ;;
    --output-directory) output_directory="${2:-}"; shift 2 ;;
    --binaries-directory) binaries_directory="${2:-}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "未知参数: $1" >&2; usage >&2; exit 1 ;;
  esac
done

if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "版本必须为 主版本.次版本.修订版本 格式" >&2
  exit 1
fi

project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$project_root"

package_version="$(sed -n 's/^[[:space:]]*"version": "\([^"]*\)".*/\1/p' frontend/package.json | head -n1)"
if [[ "$package_version" != "$version" ]]; then
  echo "Package version $version does not match frontend/package.json $package_version. Update package.json before building a release." >&2
  exit 1
fi

if [[ "$skip_build" -eq 0 ]]; then
  bash scripts/build.sh
fi

if [[ "$output_directory" = /* ]]; then
  output_root="$output_directory"
else
  output_root="$project_root/$output_directory"
fi
if [[ "$binaries_directory" = /* ]]; then
  binary_root="$binaries_directory"
else
  binary_root="$project_root/$binaries_directory"
fi
mkdir -p "$output_root"

for binary in PHPanel phpanel-cli phpanel-service; do
  if [[ ! -f "$binary_root/$binary" ]]; then
    echo "Missing release binary: $binary_root/$binary" >&2
    exit 1
  fi
done

work_root="$(mktemp -d "${TMPDIR:-/tmp}/php-anel-package.XXXXXX")"
trap 'rm -rf "$work_root"' EXIT
base_name="PHPanel-${version}-linux-x64"
payload="$work_root/$base_name"
mkdir -p "$payload"
cp "$binary_root/PHPanel" "$binary_root/phpanel-cli" "$binary_root/phpanel-service" "$payload/"
chmod 0755 "$payload/PHPanel" "$payload/phpanel-cli" "$payload/phpanel-service"
sed 's#](docs/#](https://github.com/ocxco/PHPanel/blob/main/docs/#g' README.md > "$payload/README.md"
chmod 0644 "$payload/README.md"
: > "$payload/portable.flag"
chmod 0644 "$payload/portable.flag"

archive="$output_root/$base_name.tar.gz"
tar -C "$work_root" --sort=name --mtime='UTC 1970-01-01' --owner=0 --group=0 --numeric-owner -cf - "$base_name" | gzip -n > "$archive"
(
  cd "$output_root"
  sha256sum "$base_name.tar.gz" > "$base_name-SHA256SUMS.txt"
)
printf 'Release artifacts:\n%s\n%s\n' "$archive" "$output_root/$base_name-SHA256SUMS.txt"
