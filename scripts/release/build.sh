#!/bin/sh
# 打正式发布包。用法：sh scripts/release/build.sh 0.1.0 xinpianchang/stock-cli
set -eu
cd "$(dirname "$0")/../.."
VERSION="$1"
REPO="${2:-xinpianchang/stock-cli}"
OUT="dist/release-v${VERSION}"
PKG="xpc-stock-cli-v${VERSION}"
STAGE="$OUT/${PKG}"

LDF="-s -w -X github.com/xinpianchang/stock-cli/internal/commands.Version=${VERSION} -X github.com/xinpianchang/stock-cli/internal/commands.DefaultServer=https://stock.xinpianchang.com"
if [ "${REPO}" != "@REPO@" ]; then
  LDF="$LDF -X github.com/xinpianchang/stock-cli/internal/commands.VersionManifestURL=https://raw.githubusercontent.com/${REPO}/main/distribution.json"
  LDF="$LDF -X github.com/xinpianchang/stock-cli/internal/commands.VersionInstallURL=https://github.com/${REPO}/blob/main/INSTALL.md"
fi

rm -rf "$OUT"
mkdir -p "$STAGE/bin"
for t in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do
  os=${t%/*}; arch=${t#*/}; ext=""
  [ "$os" = windows ] && ext=".exe"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "$LDF" -o "$STAGE/bin/xpc-stock-$os-$arch$ext" ./cmd/xpc-stock
done
cp -R skills "$STAGE/skills"
printf '%s\n' "${VERSION}" > "$STAGE/skills/xpc-stock/VERSION"
cp scripts/release/install.sh scripts/release/install.ps1 "$STAGE/"
chmod +x "$STAGE/install.sh"
cat > "$STAGE/README.txt" <<EOF
新片场素材 CLI（xpc-stock）v${VERSION}，连接正式环境 https://stock.xinpianchang.com

安装：macOS / Linux 运行  sh install.sh
     Windows 运行  powershell -ExecutionPolicy Bypass -File install.ps1
登录：xpc-stock auth login --begin ，按提示在浏览器里授权（需要手动输入终端显示的验证码）
完整说明见发行仓库的 INSTALL.md。
EOF

(cd "$OUT" && zip -qr -X "${PKG}.zip" "${PKG}")
SHA=$(shasum -a 256 "$OUT/${PKG}.zip" | cut -d' ' -f1)
(cd "$STAGE/bin" && shasum -a 256 xpc-stock-*) > "$OUT/checksums.txt"
echo "${SHA}  ${PKG}.zip" >> "$OUT/checksums.txt"

cat > "$OUT/distribution.json" <<EOF
{
  "schemaVersion": 1,
  "name": "xpc-stock",
  "version": "${VERSION}",
  "server": "https://stock.xinpianchang.com",
  "install_url": "https://github.com/${REPO}/blob/main/INSTALL.md",
  "assets": {
    "${PKG}.zip": {
      "url": "https://github.com/${REPO}/releases/download/v${VERSION}/${PKG}.zip",
      "sha256": "${SHA}"
    }
  }
}
EOF
sed -e "s#@VERSION@#${VERSION}#g" -e "s#@REPO@#${REPO}#g" scripts/release/INSTALL.md.tmpl > "$OUT/INSTALL.md"
cp "$OUT/distribution.json" ./distribution.json
cp "$OUT/INSTALL.md" ./INSTALL.md
rm -rf "$STAGE"
ls -la "$OUT"
