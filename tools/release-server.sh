#!/bin/bash
set -euo pipefail

if [[ -n $(git status --porcelain) ]]; then
  echo "Use a clean checkout / 请使用干净的工作区" >&2
  exit 1
fi
out="$PWD/dist/release"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

# Only committed files may become embedded assets.
git clone -q --local --no-hardlinks . "$work/src"
cd "$work/src"
tree=$(git rev-parse 'HEAD^{tree}')
arch=${GOARCH:-$("$GO" env GOHOSTARCH)}
unset GOOS GOARCH NODE_ENV
name="ourfruit-linux-$arch-${tree:0:12}"
version=$(git describe --tags --exact-match --match 'v[0-9]*' 2>/dev/null || echo "${tree:0:12}")
make checks lint docs-check
ENABLE_SOURCEMAP=false NODE_ENV=production make build GOOS=linux GOARCH="$arch" CGO_ENABLED=0 \
  EXTRA_GOFLAGS="-trimpath -buildvcs=false" OURFRUIT_VERSION="${version#v}"
if find public/assets -name '*.map' -print -quit | grep -q .; then
  echo "Unexpected source maps / 发布资源含有 Source Map" >&2
  exit 1
fi
"$GO" run "$GOVULNCHECK_PACKAGE" -mode=binary bin/ourfruit
git diff --exit-code HEAD

pkg="$work/$name"
mkdir "$pkg"
install -m 755 bin/ourfruit contrib/service/linux/{install,backup,check}.sh "$pkg/"
install -m 644 LICENSE contrib/service/systemd/ourfruit.service \
  contrib/service/linux/{app.ini,nginx.conf,production.conf,ourfruit-alert@.service} \
  contrib/service/linux/ourfruit-{backup,check}.{service,timer} "$pkg/"
install -m 644 docs/guide/linux.md "$pkg/README.zh-CN.md"
install -m 644 docs/guide/en/linux.md "$pkg/README.md"
echo "$tree" > "$pkg/SOURCE_TREE"
cd "$pkg"
sha256sum -- * > SHA256SUMS
cd "$work"
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime=@0 -czf "$name.tar.gz" "$name"
sha256sum "$name.tar.gz" > "$name.tar.gz.sha256"
mkdir -p "$out"
mv "$name.tar.gz" "$name.tar.gz.sha256" "$out/"
echo "$out/$name.tar.gz"
