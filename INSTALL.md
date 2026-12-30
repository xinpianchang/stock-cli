# 安装新片场素材 CLI（`xpc-stock`）

本说明长期有效；AI 助手可直接读取本文件与同仓库的 `distribution.json` 完成最新正式版下载、SHA-256 校验与安装。

## 1. 读取最新版本清单

```sh
curl -fsSL https://raw.githubusercontent.com/xinpianchang/stock-cli/main/distribution.json
```

清单中包含当前最新正式版本号（如 `0.1.1`）、发布包 `xpc-stock-cli-v<版本>.zip` 下载地址与 `sha256` 校验值。

## 2. 下载、校验并安装

```sh
# 1) 从 distribution.json 取出 assets["xpc-stock-cli-v<版本>.zip"].url 和 sha256，下载并校验
curl -fsSL -o xpc-stock-cli.zip "<assets[\"xpc-stock-cli-v<版本>.zip\"].url>"
shasum -a 256 xpc-stock-cli.zip   # 核对与 distribution.json 中对应条目的 sha256 一致

# 2) 解压并运行安装脚本（无需 sudo）
unzip -q xpc-stock-cli.zip
sh ./xpc-stock-cli-v*/install.sh
```

Windows PowerShell 用户解压后运行：

```powershell
powershell -ExecutionPolicy Bypass -File .\xpc-stock-cli-v*\install.ps1
```

## 3. 登录授权与验证

```sh
xpc-stock auth login --begin
# 在浏览器打开返回的 verification_url，核对账号并手动输入 user_code 完成授权后：
xpc-stock auth login --complete

xpc-stock --version
xpc-stock auth status
```
