# 登录与授权

- AI Agent 使用两段式非阻塞登录：
  1. 运行 `xpc-stock auth login --begin`，向用户展示 `verification_url` 和 `user_code`（验证码）。
  2. 等待用户在浏览器核对账号、输入验证码并点击「授权」。
  3. 运行 `xpc-stock auth login --complete` 完成令牌保存。
- 查看本机登录态：`xpc-stock auth status`（只读本机，不联网）。
- 权限不足（`scope_insufficient`）时运行 `xpc-stock auth login --force --begin` 重新勾选「管理购物车、收藏与会员领取」或「下载我已购和已领取的原片」。
- 退出登录：`xpc-stock auth logout`；管理其他设备：`xpc-stock auth devices`、`xpc-stock auth revoke-device <device_id>`。
