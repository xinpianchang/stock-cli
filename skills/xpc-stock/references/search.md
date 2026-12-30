# 检索与挑选素材

1. **拆分短词效果更好**：用户描述较长画面（如「夜晚城市车流延时航拍」）时，拆成 2–4 个短关键词分别运行 `xpc-stock search --q <短词>`。
2. **常用筛选**：只要实拍加 `--real-only`；竖屏加 `--aspect-ratio 9:16`；素材类型 `--type footage|ae|music|photo|illustration|sfs|template`；个人会员免费 `--vip-area-type personVip`。
3. **查看详情与价格**：单个用 `xpc-stock items get <stock_id>`，批量用 `xpc-stock items batch --ids a,b,c`（最多 20 个），查全部授权方案和 `sku_id` 用 `xpc-stock items license <stock_id>`。
4. **预览与小样**：`xpc-stock items preview <stock_id> --out <目录>`、`xpc-stock items demo <stock_id> --out <目录>`，均落盘本机，不打印下载地址。
5. **翻页上限**：单个关键词最多查看前 1,000 条（`result_window_exceeded`），超出后应换词或加筛选条件。
