#!/bin/sh
# 新片场素材 CLI（xpc-stock）安装：macOS / Linux。在解压后的目录里运行  sh install.sh
set -eu
cd "$(dirname "$0")"

os=$(uname -s | tr 'A-Z' 'a-z')
arch=$(uname -m)
case "$arch" in
  arm64|aarch64) arch=arm64 ;;
  x86_64|amd64) arch=amd64 ;;
  *) echo "不支持的 CPU：$arch" >&2; exit 1 ;;
esac
src="bin/xpc-stock-$os-$arch"
[ -f "$src" ] || { echo "没有适合 $os/$arch 的安装文件" >&2; exit 1; }

dest="$HOME/.local/bin"
mkdir -p "$dest"
cp "$src" "$dest/xpc-stock.tmp"
chmod 0755 "$dest/xpc-stock.tmp"
mv -f "$dest/xpc-stock.tmp" "$dest/xpc-stock"
[ "$os" = darwin ] && xattr -d com.apple.quarantine "$dest/xpc-stock" 2>/dev/null || true

claude_dir="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/skills"
for d in "$claude_dir" "$HOME/.agents/skills"; do
  mkdir -p "$d"
  rm -rf "$d/xpc-stock.tmp"
  cp -R skills/xpc-stock "$d/xpc-stock.tmp"
  rm -rf "$d/xpc-stock"
  mv "$d/xpc-stock.tmp" "$d/xpc-stock"
done

echo "已安装：$("$dest/xpc-stock" --version)"
echo "Skill：$claude_dir/xpc-stock（Claude Code）、$HOME/.agents/skills/xpc-stock（Codex）"
case ":$PATH:" in
  *":$dest:"*) ;;
  *) echo "提示：$dest 不在 PATH 里，请在 ~/.zshrc 或 ~/.bashrc 加一行  export PATH=\"\$HOME/.local/bin:\$PATH\"" ;;
esac
echo "下一步：运行  xpc-stock auth login --begin  ，按提示在浏览器里授权。"
