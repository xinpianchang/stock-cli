# 加购、会员领取与已购下载

1. **加购（不付款）**：
   - 先运行 `xpc-stock cart add --sku-ids <sku_id> --dry-run`，向用户说明素材标题、授权类型与价格。
   - 用户确认后加 `--yes` 执行，再运行 `xpc-stock cart checkout-url` 将网页结算链接给用户。
2. **会员 0 元领取**：
   - `xpc-stock vip status` 查看当期剩余额度。
   - `xpc-stock vip claim --sku-ids <sku_id> --dry-run` 试算确认合计为 0 元并告知用户会消耗当期额度，确认后加 `--yes`。
   - 合计非 0 元会返回 `not_free` 且不会生成订单，请引导用户加购后到网页付款。
3. **下载已购原片与授权书**：
   - `xpc-stock purchases list` 获取 `cid` 和 `order_no`。
   - `xpc-stock purchases download <cid> --order-no <order_no> --out <目录>` 下载原片；会员领取后也可直接 `xpc-stock purchases download-sku <sku_id> --out <目录>`。
   - `xpc-stock purchases certificate <cid> --order-no <order_no> --out <目录>` 下载授权书。
   - 遇到 `license_info_required` 时把错误里的 `web_url` 给用户，请其先在网页填写授权主体。
