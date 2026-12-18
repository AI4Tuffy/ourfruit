#!/bin/bash
set -euo pipefail
export TZ=UTC LC_ALL=C
unset ZIPOPT
version=$1
[[ $version =~ ^[0-9a-zA-Z][0-9a-zA-Z.+_-]*$ && $version != latest ]] || {
  echo "Invalid CLI version / CLI 版本无效" >&2
  exit 1
}

stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
install -m 644 LICENSE assets/go-licenses.json "$stage/"
touch -t 198001010000 "$stage"/{LICENSE,go-licenses.json}
for os in linux darwin windows; do
  exe=ourfruit
  if [[ $os == windows ]]; then exe=ourfruit.exe; fi
  for arch in amd64 arm64; do
    name="ourfruit-cli-$version-$os-$arch.zip"
    echo "$name"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" "$GO" build -trimpath -buildvcs=false \
      -ldflags "-s -w -X main.Version=$version" -o "$stage/$exe" ./cmd/ourfruit
    chmod 755 "$stage/$exe"
    touch -t 198001010000 "$stage/$exe"
    (cd "$stage"; zip -qX "$name" "$exe" LICENSE go-licenses.json)
  done
done

echo "$version" > "$stage/VERSION"
(
  cd "$stage"
  hasher=(sha256sum)
  if ! command -v sha256sum >/dev/null; then hasher=(shasum -a 256); fi
  "${hasher[@]}" ourfruit-cli-*.zip > SHA256SUMS
  "${hasher[@]}" --check --quiet SHA256SUMS
)
mkdir -p dist/cli
rm -f modules/clirelease/files/ourfruit-cli-*.zip
for dir in modules/clirelease/files dist/cli; do
  install -m 644 "$stage"/{ourfruit-cli-*.zip,SHA256SUMS,VERSION} "$dir/"
done
