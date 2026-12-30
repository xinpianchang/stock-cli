package commands

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/xinpianchang/stock-cli/internal/client"
)

func (a *App) stockCommands() []*cobra.Command {
	return []*cobra.Command{
		a.searchCmd(),
		a.hotCmd(),
		a.quotaCmd(),
		a.itemsGroupCmd(),
		a.cartGroupCmd(),
		a.favoritesGroupCmd(),
		a.purchasesGroupCmd(),
		a.vipGroupCmd(),
	}
}

func addWriteFlags(cmd *cobra.Command, dryRun, yes *bool, idemKey *string) {
	cmd.Flags().BoolVar(dryRun, "dry-run", false, "只预览将要执行的操作，不实际写入")
	cmd.Flags().BoolVar(yes, "yes", false, "确认执行写操作")
	cmd.Flags().StringVar(idemKey, "idempotency-key", "", "写操作幂等键（超时重试时复用同一键值）")
}

func ensureIdemKey(dryRun, yes bool, idemKey string) string {
	if !dryRun && yes && strings.TrimSpace(idemKey) == "" {
		b := make([]byte, 12)
		if _, err := rand.Read(b); err == nil {
			return hex.EncodeToString(b)
		}
	}
	return strings.TrimSpace(idemKey)
}

func (a *App) callAndEmit(ctx context.Context, req client.Request) error {
	s, err := a.session()
	if err != nil {
		return err
	}
	out, err := s.Call(ctx, req)
	if err != nil {
		return err
	}
	return a.emit(out)
}

// ---------- 顶层高频直达：search / hot / quota ----------

func (a *App) searchCmd() *cobra.Command {
	var q, typ, aspectRatio, isAi, duration, resolution, secondCat, vipArea string
	var page, pageSize int
	var realOnly bool
	cmd := &cobra.Command{
		Use:   "search",
		Short: "搜索素材（每页最多 60 条，单个关键词最多看前 1,000 条）",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(q) == "" {
				return client.Failure("invalid_argument", "--q 不能为空", client.ExitUsage)
			}
			qv := url.Values{"q": {strings.TrimSpace(q)}}
			if typ != "" {
				qv.Set("type", typ)
			}
			if page > 0 {
				qv.Set("page", strconv.Itoa(page))
			}
			if pageSize > 0 {
				qv.Set("page_size", strconv.Itoa(pageSize))
			}
			if realOnly {
				qv.Set("real_only", "1")
			}
			if aspectRatio != "" {
				qv.Set("aspectRatio", aspectRatio)
			}
			if isAi != "" {
				qv.Set("isAi", isAi)
			}
			if duration != "" {
				qv.Set("duration", duration)
			}
			if resolution != "" {
				qv.Set("resolution", resolution)
			}
			if secondCat != "" {
				qv.Set("secondCategoryId", secondCat)
			}
			if vipArea != "" {
				qv.Set("vipAreaType", vipArea)
			}
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/search", Query: qv})
		},
	}
	cmd.Flags().StringVar(&q, "q", "", "搜索关键词（≤60 字，长句建议拆成短词）")
	cmd.Flags().StringVar(&typ, "type", "footage", "素材类型：footage / ae / music / photo / illustration / sfx / template")
	cmd.Flags().IntVar(&page, "page", 1, "页码")
	cmd.Flags().IntVar(&pageSize, "page-size", 20, "每页条数（最大 60）")
	cmd.Flags().BoolVar(&realOnly, "real-only", false, "只要实拍，排除 AI 生成")
	cmd.Flags().StringVar(&aspectRatio, "aspect-ratio", "", "画幅，如 16:9 / 9:16")
	cmd.Flags().StringVar(&isAi, "is-ai", "", "0 实拍 / 1 AI")
	cmd.Flags().StringVar(&duration, "duration", "", "时长档，同网页筛选")
	cmd.Flags().StringVar(&resolution, "resolution", "", "分辨率档，同网页筛选")
	cmd.Flags().StringVar(&secondCat, "second-category-id", "", "二级分类 ID")
	cmd.Flags().StringVar(&vipArea, "vip-area-type", "", "会员专区筛选，如 personVip / all")
	return cmd
}

func (a *App) hotCmd() *cobra.Command {
	var typ string
	cmd := &cobra.Command{
		Use:   "hot",
		Short: "获取热门搜索词",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			qv := url.Values{}
			if typ != "" {
				qv.Set("type", typ)
			}
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/hot", Query: qv})
		},
	}
	cmd.Flags().StringVar(&typ, "type", "", "素材类型筛选")
	return cmd
}

func (a *App) quotaCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "quota",
		Short: "查看今日各项操作配额与剩余次数",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/quota"})
		},
	}
}

// ---------- items 组 ----------

func (a *App) itemsGroupCmd() *cobra.Command {
	g := &cobra.Command{Use: "items", Short: "素材详情、批量详情、授权价与预览/小样下载"}

	get := &cobra.Command{
		Use:   "get <stock_id>",
		Short: "查看素材详情（时长、分辨率、画幅、起价与网页地址）",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/items/" + url.PathEscape(args[0])})
		},
	}

	var ids string
	batch := &cobra.Command{
		Use:   "batch",
		Short: "批量查看素材详情（最多 20 个）",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(ids) == "" {
				return client.Failure("invalid_argument", "--ids 必填（逗号分隔，最多 20 个）", client.ExitUsage)
			}
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/items", Query: url.Values{"ids": {ids}}})
		},
	}
	batch.Flags().StringVar(&ids, "ids", "", "素材 ID，逗号分隔，最多 20 个")

	license := &cobra.Command{
		Use:   "license <stock_id>",
		Short: "查看素材授权类型与价格（返回加购/领取所需的 sku_id）",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/items/" + url.PathEscape(args[0]) + "/license"})
		},
	}

	var previewOut string
	preview := &cobra.Command{
		Use:   "preview <stock_id>",
		Short: "下载带水印预览到本机（不输出文件地址）",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.downloadFile(cmd.Context(), client.Request{Method: "GET", Path: "/items/" + url.PathEscape(args[0]) + "/preview"}, previewOut)
		},
	}
	preview.Flags().StringVar(&previewOut, "out", "", "保存目录或文件路径，默认当前目录")

	var demoOut string
	demo := &cobra.Command{
		Use:   "demo <stock_id>",
		Short: "下载带水印小样到本机，用于剪辑试放",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.downloadFile(cmd.Context(), client.Request{Method: "POST", Path: "/items/" + url.PathEscape(args[0]) + "/demo"}, demoOut)
		},
	}
	demo.Flags().StringVar(&demoOut, "out", "", "保存目录或文件路径，默认当前目录")

	g.AddCommand(get, batch, license, preview, demo)
	return g
}

// ---------- cart 组 ----------

func (a *App) cartGroupCmd() *cobra.Command {
	g := &cobra.Command{Use: "cart", Short: "管理素材购物车与获取网页结算地址（不下单、不付款）"}

	list := &cobra.Command{
		Use:   "list",
		Short: "查看我的素材购物车",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/cart"})
		},
	}

	var skuIDs, keyword, addIdem string
	var addDry, addYes bool
	add := &cobra.Command{
		Use:   "add",
		Short: "加入购物车（不下单、不付款）",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(skuIDs) == "" {
				return client.Failure("invalid_argument", "--sku-ids 必填（用 xpc-stock items license 查）", client.ExitUsage)
			}
			body := map[string]interface{}{"sku_ids": splitCSV(skuIDs)}
			if keyword != "" {
				body["keyword"] = keyword
			}
			return a.callAndEmit(cmd.Context(), client.Request{
				Method: "POST", Path: "/cart", Body: body,
				DryRun: addDry, Confirm: addYes, IdempotencyKey: ensureIdemKey(addDry, addYes, addIdem),
			})
		},
	}
	add.Flags().StringVar(&skuIDs, "sku-ids", "", "sku_id，逗号分隔，最多 20 个")
	add.Flags().StringVar(&keyword, "keyword", "", "找到该素材时使用的搜索词（可选）")
	addWriteFlags(add, &addDry, &addYes, &addIdem)

	var cartItemIDs, rmIdem string
	var rmDry, rmYes bool
	remove := &cobra.Command{
		Use:   "remove",
		Short: "移出购物车",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(cartItemIDs) == "" {
				return client.Failure("invalid_argument", "--cart-item-ids 必填", client.ExitUsage)
			}
			return a.callAndEmit(cmd.Context(), client.Request{
				Method: "POST", Path: "/cart/remove", Body: map[string]interface{}{"cart_item_ids": splitCSV(cartItemIDs)},
				DryRun: rmDry, Confirm: rmYes, IdempotencyKey: ensureIdemKey(rmDry, rmYes, rmIdem),
			})
		},
	}
	remove.Flags().StringVar(&cartItemIDs, "cart-item-ids", "", "购物车条目 ID，逗号分隔")
	addWriteFlags(remove, &rmDry, &rmYes, &rmIdem)

	var checkoutSku string
	checkout := &cobra.Command{
		Use:   "checkout-url",
		Short: "获取网页结算地址（授权主体、优惠券与付款在网页完成）",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			qv := url.Values{}
			if checkoutSku != "" {
				qv.Set("sku_id", checkoutSku)
			}
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/cart/checkout-url", Query: qv})
		},
	}
	checkout.Flags().StringVar(&checkoutSku, "sku-id", "", "可选，直达单品结算页")

	g.AddCommand(list, add, remove, checkout)
	return g
}

// ---------- favorites 组 ----------

func (a *App) favoritesGroupCmd() *cobra.Command {
	g := &cobra.Command{Use: "favorites", Short: "管理我的素材收藏夹"}

	var typ string
	var page, pageSize int
	list := &cobra.Command{
		Use:   "list",
		Short: "查看我收藏的素材",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			qv := url.Values{}
			if typ != "" {
				qv.Set("type", typ)
			}
			if page > 0 {
				qv.Set("page", strconv.Itoa(page))
			}
			if pageSize > 0 {
				qv.Set("page_size", strconv.Itoa(pageSize))
			}
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/favorites", Query: qv})
		},
	}
	list.Flags().StringVar(&typ, "type", "footage", "素材类型")
	list.Flags().IntVar(&page, "page", 1, "页码")
	list.Flags().IntVar(&pageSize, "page-size", 20, "每页条数")

	var addDry, addYes bool
	var addIdem string
	add := &cobra.Command{
		Use:   "add <stock_id>",
		Short: "收藏素材到默认收藏夹",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.callAndEmit(cmd.Context(), client.Request{
				Method: "POST", Path: "/favorites", Body: map[string]interface{}{"id": args[0]},
				DryRun: addDry, Confirm: addYes, IdempotencyKey: ensureIdemKey(addDry, addYes, addIdem),
			})
		},
	}
	addWriteFlags(add, &addDry, &addYes, &addIdem)

	var rmDry, rmYes bool
	var rmIdem string
	remove := &cobra.Command{
		Use:   "remove <stock_id>",
		Short: "取消收藏素材",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.callAndEmit(cmd.Context(), client.Request{
				Method: "POST", Path: "/favorites/remove", Body: map[string]interface{}{"id": args[0]},
				DryRun: rmDry, Confirm: rmYes, IdempotencyKey: ensureIdemKey(rmDry, rmYes, rmIdem),
			})
		},
	}
	addWriteFlags(remove, &rmDry, &rmYes, &rmIdem)

	g.AddCommand(list, add, remove)
	return g
}

// ---------- purchases 组 ----------

func (a *App) purchasesGroupCmd() *cobra.Command {
	g := &cobra.Command{Use: "purchases", Short: "查看已购/已领取素材并下载原片与授权书"}

	var typ string
	var page, pageSize int
	list := &cobra.Command{
		Use:   "list",
		Short: "列出已购与已领取素材（含 cid 与 order_no）",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			qv := url.Values{}
			if typ != "" {
				qv.Set("type", typ)
			}
			if page > 0 {
				qv.Set("page", strconv.Itoa(page))
			}
			if pageSize > 0 {
				qv.Set("page_size", strconv.Itoa(pageSize))
			}
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/purchases", Query: qv})
		},
	}
	list.Flags().StringVar(&typ, "type", "", "按素材类型筛选")
	list.Flags().IntVar(&page, "page", 1, "页码")
	list.Flags().IntVar(&pageSize, "page-size", 20, "每页条数")

	var dlOrderNo, dlOut string
	download := &cobra.Command{
		Use:   "download <cid>",
		Short: "下载已购素材原片到本机",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(dlOrderNo) == "" {
				return client.Failure("invalid_argument", "--order-no 必填（见 xpc-stock purchases list）", client.ExitUsage)
			}
			return a.downloadFile(cmd.Context(), client.Request{
				Method: "GET", Path: "/purchases/" + url.PathEscape(args[0]) + "/download",
				Query: url.Values{"order_no": {dlOrderNo}},
			}, dlOut)
		},
	}
	download.Flags().StringVar(&dlOrderNo, "order-no", "", "订单编号（必填）")
	download.Flags().StringVar(&dlOut, "out", "", "保存目录或文件路径，默认当前目录")

	var skuOut string
	downloadSku := &cobra.Command{
		Use:   "download-sku <sku_id>",
		Short: "按 sku_id 下载已领取或已购素材原片到本机",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.downloadFile(cmd.Context(), client.Request{
				Method: "POST", Path: "/skus/" + url.PathEscape(args[0]) + "/download",
			}, skuOut)
		},
	}
	downloadSku.Flags().StringVar(&skuOut, "out", "", "保存目录或文件路径，默认当前目录")

	var certOrderNo, certOut string
	cert := &cobra.Command{
		Use:   "certificate <cid>",
		Short: "下载已购素材授权书到本机",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(certOrderNo) == "" {
				return client.Failure("invalid_argument", "--order-no 必填（见 xpc-stock purchases list）", client.ExitUsage)
			}
			return a.downloadFile(cmd.Context(), client.Request{
				Method: "GET", Path: "/purchases/" + url.PathEscape(args[0]) + "/certificate",
				Query: url.Values{"order_no": {certOrderNo}},
			}, certOut)
		},
	}
	cert.Flags().StringVar(&certOrderNo, "order-no", "", "订单编号（必填）")
	cert.Flags().StringVar(&certOut, "out", "", "保存目录或文件路径，默认当前目录")

	g.AddCommand(list, download, downloadSku, cert)
	return g
}

// ---------- vip 组 ----------

func (a *App) vipGroupCmd() *cobra.Command {
	g := &cobra.Command{Use: "vip", Short: "查询会员免费额度与领取 0 元素材"}

	status := &cobra.Command{
		Use:   "status",
		Short: "查看当前会员免费领取剩余额度",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.callAndEmit(cmd.Context(), client.Request{Method: "GET", Path: "/vip"})
		},
	}

	var skuIDs, idem string
	var dry, yes bool
	claim := &cobra.Command{
		Use:   "claim",
		Short: "用会员额度领取合计 0 元的免费素材（最多 5 个，绝不扣款）",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(skuIDs) == "" {
				return client.Failure("invalid_argument", "--sku-ids 必填（最多 5 个）", client.ExitUsage)
			}
			return a.callAndEmit(cmd.Context(), client.Request{
				Method: "POST", Path: "/vip/claim", Body: map[string]interface{}{"sku_ids": splitCSV(skuIDs)},
				DryRun: dry, Confirm: yes, IdempotencyKey: ensureIdemKey(dry, yes, idem),
			})
		},
	}
	claim.Flags().StringVar(&skuIDs, "sku-ids", "", "会员免费的 sku_id，逗号分隔，最多 5 个")
	addWriteFlags(claim, &dry, &yes, &idem)

	g.AddCommand(status, claim)
	return g
}

// ---------- 文件安全下载落盘（不向 stdout 暴露远端 URL） ----------

func (a *App) downloadFile(ctx context.Context, req client.Request, outPath string) error {
	s, err := a.session()
	if err != nil {
		return err
	}
	raw, err := s.Call(ctx, req)
	if err != nil {
		return err
	}
	m, _ := raw.(map[string]interface{})
	fileURL, _ := m["url"].(string)
	fileName, _ := m["file_name"].(string)
	if fileURL == "" {
		return client.Failure("download_unavailable", "服务端未返回下载地址", client.ExitGeneral)
	}
	u, err := url.Parse(fileURL)
	if err != nil || !isAllowedDownloadURL(u) {
		return client.Failure("download_unavailable", "文件地址不是 HTTPS，已拒绝", client.ExitGeneral)
	}
	if fileName == "" || strings.ContainsAny(fileName, "/\\") || fileName == "." || fileName == ".." {
		fileName = filepath.Base(u.Path)
	}
	if fileName == "" || fileName == "/" || fileName == "." || fileName == ".." {
		fileName = "stock-file"
	}
	dest := resolveDestPath(outPath, fileName)
	if _, err := os.Stat(dest); err == nil {
		return client.Failure("file_exists", "目标文件已存在，为防覆盖已中止："+dest, client.ExitUsage)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return client.Failure("local_error", "无法创建目标目录", client.ExitGeneral)
	}
	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return client.Failure("invalid_response", "下载地址无效", client.ExitGeneral)
	}
	dlReq.Header.Set("User-Agent", client.UserAgent())
	referer := strings.TrimRight(s.Client.Base, "/") + "/"
	if isTrustedRefererHost(u.Hostname(), s.Client.Base) {
		dlReq.Header.Set("Referer", referer)
	}
	dlClient := &http.Client{
		Timeout: 2 * time.Hour,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return client.Failure("download_failed", "下载重定向次数过多", client.ExitGeneral)
			}
			if !isAllowedDownloadURL(req.URL) {
				return client.Failure("download_unavailable", "下载重定向到非 HTTPS 地址，已拒绝", client.ExitGeneral)
			}
			if isTrustedRefererHost(req.URL.Hostname(), s.Client.Base) {
				req.Header.Set("Referer", referer)
			} else {
				req.Header.Del("Referer")
			}
			return nil
		},
	}
	resp, err := dlClient.Do(dlReq)
	if err != nil {
		return &client.Error{Code: "network_error", Message: "下载失败，请检查网络后重试", Retryable: true, Exit: client.ExitRetryable}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return client.Failure("download_failed", "下载失败（HTTP "+strconv.Itoa(resp.StatusCode)+"）", client.ExitGeneral)
	}
	tmp := dest + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return client.Failure("local_error", "无法写入 "+tmp, client.ExitGeneral)
	}
	n, err := io.Copy(f, resp.Body)
	f.Close()
	if err != nil {
		_ = os.Remove(tmp)
		return &client.Error{Code: "network_error", Message: "下载中断", Retryable: true, Exit: client.ExitRetryable}
	}
	if err = os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return client.Failure("local_error", "无法保存文件", client.ExitGeneral)
	}
	abs, _ := filepath.Abs(dest)
	res := map[string]interface{}{"saved_to": abs, "bytes": n}
	if w, ok := m["watermarked"].(bool); ok {
		res["watermarked"] = w
	}
	if web, _ := m["web_url"].(string); web != "" {
		res["web_url"] = web
	}
	return a.emit(res)
}

func resolveDestPath(outPath, fileName string) string {
	if strings.TrimSpace(outPath) == "" {
		return fileName
	}
	outPath = expandHome(strings.TrimSpace(outPath))
	if st, err := os.Stat(outPath); err == nil && st.IsDir() {
		return filepath.Join(outPath, fileName)
	}
	if strings.HasSuffix(outPath, string(os.PathSeparator)) || strings.HasSuffix(outPath, "/") {
		return filepath.Join(outPath, fileName)
	}
	// 无扩展名且不存在时按目录处理
	if filepath.Ext(outPath) == "" {
		return filepath.Join(outPath, fileName)
	}
	return outPath
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}

func isAllowedDownloadURL(u *url.URL) bool {
	if u == nil || u.Host == "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme == "http" {
		h := u.Hostname()
		return h == "127.0.0.1" || h == "localhost" || h == "::1"
	}
	return false
}

func isTrustedRefererHost(host, serverBase string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return false
	}
	if h == "127.0.0.1" || h == "localhost" || h == "::1" {
		return true
	}
	if h == "xpccdn.com" || strings.HasSuffix(h, ".xpccdn.com") || h == "xinpianchang.com" || strings.HasSuffix(h, ".xinpianchang.com") {
		return true
	}
	if su, err := url.Parse(serverBase); err == nil {
		if sh := strings.ToLower(strings.TrimSpace(su.Hostname())); sh != "" && h == sh {
			return true
		}
	}
	return false
}

func splitCSV(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
