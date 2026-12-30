# 新片场素材 CLI（`xpc-stock`）

简体中文 | [English](README.en.md)

[新片场素材](https://stock.xinpianchang.com) 官方命令行客户端，面向终端用户与 AI 助手（Claude Code、Codex 等）设计，内置配套 Agent Skill（`skills/xpc-stock`）。

## 能力与安全边界

1. **检索与比价**：按关键词、类型（实拍/AE/音乐/图片/插画/音效/模板）、画幅、时长、分辨率与会员专区检索素材，查看详情与分账号实时授权价。
2. **预览与小样落盘**：直接将带水印预览和小样下载到本机，不在 JSON 输出中暴露签名源地址。
3. **加购、收藏与会员 0 元领取**：支持管理素材购物车与收藏夹，支持用会员免费额度领取合计 0 元的素材；**下单、付款、领券与填写授权主体均在网页完成，CLI 绝不扣款**。
4. **已购下载与授权书**：支持查看已购素材并下载无水印原片与授权书（未购买素材仅返回网页地址）。
5. **安全护栏**：设备授权码网页确认登录、细粒度 Scope 授权、系统凭据库（macOS Keychain / Windows 凭据管理器 / Linux Secret Service）存储、支付宝实名准入、分档日/分钟配额、所有写操作强制 `--dry-run` 预览与 `--yes` 确认及幂等保护。

## 安装

### 方式一：让 AI 助手自动安装（推荐）

将以下提示词发给 Claude Code、Codex 等 AI 助手：

```text
帮我在这台电脑上配置新片场素材 CLI（xpc-stock）正式版，让当前 Agent 可以帮我检索新片场素材、比价、加购、会员领取与下载已购素材。

1. 阅读长期有效的安装说明：
   https://raw.githubusercontent.com/xinpianchang/stock-cli/main/INSTALL.md
2. 按说明读取公开的 distribution.json，下载并校验最新正式版 xpc-stock 和配套 Skill，安装到当前 Agent 对应的技能目录。
3. 执行 xpc-stock auth login --begin，展示授权链接和验证码，等待我在网页核对账号、手动输入验证码并完成授权，再执行 xpc-stock auth login --complete。
4. 验证版本与登录状态（xpc-stock --version / xpc-stock auth status）。
```

### 方式二：手动下载预编译发布包

从 [GitHub Releases](https://github.com/xinpianchang/stock-cli/releases) 下载 `xpc-stock-cli-v<版本>.zip`，解压后运行安装脚本：

- **macOS / Linux**：`sh ./xpc-stock-cli-v<版本>/install.sh`
- **Windows (PowerShell)**：`powershell -ExecutionPolicy Bypass -File .\xpc-stock-cli-v<版本>\install.ps1`

### 方式三：通过 `go install` 安装

需要 Go 1.25+：

```sh
go install github.com/xinpianchang/stock-cli/cmd/xpc-stock@latest
```

## 快速开始

```sh
# 登录授权
xpc-stock auth login                 # 终端交互式等待确认
xpc-stock auth login --begin         # AI Agent 非阻塞两段式登录
xpc-stock auth login --complete

# 检索与挑选
xpc-stock search --q 城市夜景航拍 --real-only --aspect-ratio 16:9
xpc-stock items get <素材ID>
xpc-stock items license <素材ID>
xpc-stock items preview <素材ID> --out ~/Downloads

# 加购与结算（先预览再确认）
xpc-stock cart add --sku-ids <sku_id> --dry-run
xpc-stock cart add --sku-ids <sku_id> --yes
xpc-stock cart checkout-url

# 会员 0 元领取与已购下载
xpc-stock vip status
xpc-stock vip claim --sku-ids <sku_id> --dry-run
xpc-stock vip claim --sku-ids <sku_id> --yes
xpc-stock purchases list
xpc-stock purchases download <cid> --order-no <order_no> --out ~/Downloads
```

## 命令一览

| 组 / 命令 | 子命令 |
| --- | --- |
| `auth` | `login`（`--begin` / `--complete` / `--force`） / `status` / `devices` / `revoke-device` / `logout` |
| 顶层高频 | `search` / `hot` / `quota` |
| `items` | `get` / `batch` / `license` / `preview` / `demo` |
| `cart` | `list` / `add` / `remove` / `checkout-url` |
| `favorites` | `list` / `add` / `remove` |
| `purchases` | `list` / `download` / `download-sku` / `certificate` |
| `vip` | `status` / `claim` |
| `self` | `version` / `update` |

## 许可证

[MIT License](LICENSE)
