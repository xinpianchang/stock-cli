---
name: xpc-stock
description: 使用 xpc-stock（新片场素材 CLI）在 stock.xinpianchang.com 检索正版视频/音乐/图片/AE 模板素材、查看授权价、下载带水印预览和小样、管理购物车与收藏夹、用会员免费额度领取 0 元素材以及下载已购原片与授权书。不用于社区作品发布（用 xinpianchang），不用于片场盘（用 pan）。
---

# 新片场素材 CLI（`xpc-stock`）

`xpc-stock` 是 [新片场素材](https://stock.xinpianchang.com) 的官方命令行客户端。先运行 `xpc-stock --help`，具体参数以 `xpc-stock <组> <命令> --help` 为准。

## 核心原则（服务端强制，Skill 必须遵守）

1. **下单、付款、领券、填写授权主体都在网页完成**：CLI 只负责检索、比价、加购、收藏、会员 0 元领取和下载已购，绝不扣款。
2. **实名准入与配额限制**：需要完成支付宝实名认证（`realname_required` 时给出 `web_url`）。每日/每分钟配额受账号分档保护（`xpc-stock quota` 查看）；遇 `quota_exceeded` 如实告知恢复时间，不得绕过。
3. **预览、小样、原片、授权书只落盘本机**：CLI 直接将文件保存到本机路径，不输出远端文件签名 URL。未购买素材只能给 `web_url` 让用户去网页购买，不得用预览/小样替代原片交付。
4. **写操作必须先预览再确认**：所有写操作（`cart add/remove`、`favorites add/remove`、`vip claim`）必须先加 `--dry-run`，用自然语言向用户确认后再去掉 `--dry-run` 加 `--yes` 执行。

## 命令组一览

| 组 / 命令 | 子命令 | 说明 |
| --- | --- | --- |
| `auth` | `login` / `status` / `devices` / `revoke-device` / `logout` | 设备码登录与授权管理 |
| `search` / `hot` / `quota` | 顶层直达 | 检索素材、热词、配额剩余 |
| `items` | `get` / `batch` / `license` / `preview` / `demo` | 详情、批量详情、授权价 SKU、带水印预览与小样 |
| `cart` | `list` / `add` / `remove` / `checkout-url` | 购物车管理与网页结算链接 |
| `favorites` | `list` / `add` / `remove` | 素材收藏夹管理 |
| `purchases` | `list` / `download` / `download-sku` / `certificate` | 已购素材列表、原片下载、授权书下载 |
| `vip` | `status` / `claim` | 会员免费额度查询与 0 元领取 |
| `self` | `version` / `update` | 版本与更新检查 |

## 参考文档

- [登录与授权](references/auth.md)
- [检索与挑选](references/search.md)
- [加购、会员领取与已购下载](references/trade.md)

## 错误码与退出码

| 错误码 | 退出码 | 处理 |
| --- | --- | --- |
| `invalid_argument` / `license_required` / `result_window_exceeded` / `too_many_items` / `file_exists` | 2 | 按提示调整参数或换更具体的关键词 |
| `confirmation_required` | 2 | 先 `--dry-run` 展示内容，用户确认后加 `--yes` |
| `auth_required` / `session_expired` | 3 | 重新 `xpc-stock auth login --begin` |
| `scope_insufficient` | 4 | 说明缺哪组权限，需要时 `xpc-stock auth login --force` 重授 |
| `realname_required` | 4 | 提供错误里的 `web_url`，请用户完成实名认证 |
| `quota_exceeded` | 4（分钟上限为 5） | 告知哪项用完及 `reset_at` 恢复时间 |
| `purchase_required` / `not_free` / `license_info_required` | 4 | 提供 `web_url` 引导去网页购买或填写授权主体 |
| `rate_limited` / `network_error` / `service_unavailable` | 5 | 稍后重试 |
