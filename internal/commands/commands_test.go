package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xinpianchang/stock-cli/internal/client"
)

type memSecrets struct {
	data map[string]string
}

func (m *memSecrets) Get(k string) (string, error) {
	if v, ok := m.data[k]; ok {
		return v, nil
	}
	return "", client.ErrSecretNotFound
}
func (m *memSecrets) Set(k, v string) error { m.data[k] = v; return nil }
func (m *memSecrets) Delete(k string) error { delete(m.data, k); return nil }
func (m *memSecrets) Backend() string       { return "memory" }

func newTestApp(t *testing.T, srvURL string) (*App, *bytes.Buffer, *memSecrets) {
	t.Helper()
	var out bytes.Buffer
	sec := &memSecrets{data: map[string]string{}}
	app := &App{
		Server:   srvURL,
		Timeout:  5 * time.Second,
		StateDir: t.TempDir(),
		Secrets:  sec,
		Out:      &out,
		Err:      &bytes.Buffer{},
		Now:      func() time.Time { return time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC) },
	}
	return app, &out, sec
}

func seedAuth(t *testing.T, app *App, sec *memSecrets) {
	t.Helper()
	cred := client.Credentials{
		Version:          1,
		Server:           app.Server,
		UserID:           1001,
		Username:         "tester",
		DeviceID:         "dev1",
		Scopes:           AllScopes,
		AccessToken:      "xstk_at_test",
		RefreshToken:     "xstk_rt_test",
		AccessExpiresAt:  app.Now().Add(time.Hour).Unix(),
		RefreshExpiresAt: app.Now().Add(24 * time.Hour).Unix(),
	}
	if err := client.SaveJSON(sec, client.CredentialKey(app.Server), cred); err != nil {
		t.Fatal(err)
	}
}

func decodeEnv(t *testing.T, buf *bytes.Buffer) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("failed to decode json output %q: %v", buf.String(), err)
	}
	return m
}

func TestSearchCartAndDownloadSafety(t *testing.T) {
	var gotFileReferer string
	var fileSrv *httptest.Server
	fileSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotFileReferer = r.Header.Get("Referer")
		if gotFileReferer == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte("fake-mp4-binary-payload"))
	}))
	defer fileSrv.Close()

	var gotMethod, gotPath, gotToken, gotConfirm, gotDryRun, gotUA string
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotToken = r.Header.Get("X-Stock-CLI-Token")
		gotConfirm = r.Header.Get("X-Stock-Confirm")
		gotDryRun = r.Header.Get("X-Stock-Dry-Run")
		gotUA = r.Header.Get("User-Agent")

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/cli/v1/search":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok":   true,
				"data": map[string]interface{}{"items": []interface{}{map[string]interface{}{"id": "FO123456"}}},
			})
		case "/api/cli/v1/cart":
			if gotDryRun == "1" {
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": map[string]interface{}{"dry_run": true}})
				return
			}
			if gotConfirm != "yes" {
				w.WriteHeader(http.StatusPreconditionRequired)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"ok":    false,
					"error": map[string]interface{}{"code": "confirmation_required", "message": "need --yes"},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": map[string]interface{}{"results": []interface{}{}}})
		case "/api/cli/v1/items/FO123456/preview":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok": true,
				"data": map[string]interface{}{
					"url":         fileSrv.URL + "/secret-signed-preview.mp4?auth_key=abc",
					"file_name":   "FO123456-preview.mp4",
					"watermarked": true,
					"web_url":     "https://stock.xinpianchang.com/footage/details/FO123456.html",
				},
			})
		case "/api/cli/v1/items/FO_TRAVERSAL/preview":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok": true,
				"data": map[string]interface{}{
					"url":       fileSrv.URL + "/safe-name.mp4?auth_key=xyz",
					"file_name": "../../etc/evil.mp4",
				},
			})
		case "/api/cli/v1/items/FO_INSECURE/preview":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok": true,
				"data": map[string]interface{}{
					"url":       "http://evil.example.com/a.mp4",
					"file_name": "a.mp4",
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer apiSrv.Close()

	// 1. Search
	app, out, sec := newTestApp(t, apiSrv.URL)
	seedAuth(t, app, sec)
	code := Run(context.Background(), []string{"search", "--q", "城市夜景", "--real-only"}, app)
	if code != 0 {
		t.Fatalf("search failed (exit %d): %s", code, out.String())
	}
	if gotPath != "/api/cli/v1/search" || gotToken != "xstk_at_test" || !strings.HasPrefix(gotUA, "xpc-stock-cli/") {
		t.Fatalf("unexpected request: path=%s token=%s ua=%s", gotPath, gotToken, gotUA)
	}

	// 2. Cart add without --yes -> confirmation_required (exit 2)
	out.Reset()
	code = Run(context.Background(), []string{"cart", "add", "--sku-ids", "SKU1"}, app)
	if code != client.ExitUsage || !strings.Contains(out.String(), "confirmation_required") {
		t.Fatalf("expected confirmation_required exit 2, got %d: %s", code, out.String())
	}

	// 3. Cart add with --dry-run -> ok
	out.Reset()
	code = Run(context.Background(), []string{"cart", "add", "--sku-ids", "SKU1", "--dry-run"}, app)
	if code != 0 || gotDryRun != "1" || gotMethod != "POST" {
		t.Fatalf("expected dry-run success, got %d: %s", code, out.String())
	}

	// 4. Preview downloads locally, does NOT leak raw signed URL, and refuses overwrite with file_exists
	outDir := t.TempDir()
	out.Reset()
	code = Run(context.Background(), []string{"items", "preview", "FO123456", "--out", outDir}, app)
	if code != 0 {
		t.Fatalf("preview failed (exit %d): %s", code, out.String())
	}
	if gotFileReferer != apiSrv.URL+"/" {
		t.Fatalf("expected Referer %q, got %q", apiSrv.URL+"/", gotFileReferer)
	}
	if strings.Contains(out.String(), "secret-signed-preview") || strings.Contains(out.String(), "auth_key") {
		t.Fatalf("preview output leaked signed URL: %s", out.String())
	}
	saved := filepath.Join(outDir, "FO123456-preview.mp4")
	b, err := os.ReadFile(saved)
	if err != nil || string(b) != "fake-mp4-binary-payload" {
		t.Fatalf("unexpected downloaded file: %v %q", err, string(b))
	}
	out.Reset()
	code = Run(context.Background(), []string{"items", "preview", "FO123456", "--out", outDir}, app)
	if code != client.ExitUsage || !strings.Contains(out.String(), "file_exists") {
		t.Fatalf("expected file_exists exit 2 on overwrite, got %d: %s", code, out.String())
	}

	// 5. Path traversal in file_name must fall back to filepath.Base(u.Path)
	out.Reset()
	code = Run(context.Background(), []string{"items", "preview", "FO_TRAVERSAL", "--out", outDir}, app)
	if code != 0 {
		t.Fatalf("traversal fallback preview failed (%d): %s", code, out.String())
	}
	if _, err := os.Stat(filepath.Join(outDir, "safe-name.mp4")); err != nil {
		t.Fatalf("expected sanitized filename safe-name.mp4, got %v", err)
	}

	// 6. Non-HTTPS non-loopback download URL must be rejected
	out.Reset()
	code = Run(context.Background(), []string{"items", "preview", "FO_INSECURE", "--out", outDir}, app)
	if code != client.ExitGeneral || !strings.Contains(out.String(), "download_unavailable") {
		t.Fatalf("expected download_unavailable for non-HTTPS URL, got %d: %s", code, out.String())
	}
}

func TestAuthLifecycleStatusDevicesRevokeAndLogout(t *testing.T) {
	tokenState := "pending" // pending -> denied -> success
	var logoutCalled bool
	var revokedID string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/cli/v1/auth/device-sessions":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok": true,
				"data": map[string]interface{}{
					"session_id":       "sess-1",
					"device_code":      "devcode-1",
					"user_code":        "ABCD-EFGH",
					"verification_url": "https://stock.xinpianchang.com/cli-authorize?session=sess-1",
					"expires_at":       time.Date(2026, 12, 30, 12, 10, 0, 0, time.UTC).Unix(),
					"interval":         5,
				},
			})
		case r.Method == "POST" && r.URL.Path == "/api/cli/v1/auth/token":
			switch tokenState {
			case "pending":
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"ok":    false,
					"error": map[string]interface{}{"code": "authorization_pending", "message": "waiting"},
				})
			case "denied":
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"ok":    false,
					"error": map[string]interface{}{"code": "access_denied", "message": "denied"},
				})
			default:
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"ok": true,
					"data": map[string]interface{}{
						"access_token":       "xstk_at_live",
						"refresh_token":      "xstk_rt_live",
						"access_expires_at":  time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC).Unix(),
						"refresh_expires_at": time.Date(2027, 1, 29, 12, 0, 0, 0, time.UTC).Unix(),
						"device_id":          "dev-live",
						"scopes":             []string{"stock.search", "stock.purchases"},
						"user":               map[string]interface{}{"id": 88, "username": "alice"},
					},
				})
			}
		case r.Method == "GET" && r.URL.Path == "/api/cli/v1/auth/devices":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok":   true,
				"data": map[string]interface{}{"devices": []interface{}{map[string]interface{}{"device_id": "dev-live", "current": true}}},
			})
		case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/api/cli/v1/auth/devices/") && strings.HasSuffix(r.URL.Path, "/revoke"):
			revokedID = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/cli/v1/auth/devices/"), "/revoke")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": map[string]interface{}{"revoked": true, "device_id": revokedID}})
		case r.Method == "POST" && r.URL.Path == "/api/cli/v1/auth/logout":
			logoutCalled = true
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": map[string]interface{}{"revoked": true}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	app, out, sec := newTestApp(t, srv.URL)

	// 1. Conflicting flags --begin + --complete -> exit 2
	if code := Run(context.Background(), []string{"auth", "login", "--begin", "--complete"}, app); code != client.ExitUsage {
		t.Fatalf("expected exit 2 for --begin --complete, got %d: %s", code, out.String())
	}

	// 2. Complete before begin -> no_pending_login (exit 3)
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "login", "--complete"}, app); code != client.ExitAuth || !strings.Contains(out.String(), "no_pending_login") {
		t.Fatalf("expected no_pending_login exit 3, got %d: %s", code, out.String())
	}

	// 3. Begin creates QR PNG + pending status
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "login", "--begin"}, app); code != 0 {
		t.Fatalf("login --begin failed (%d): %s", code, out.String())
	}
	qrPath := filepath.Join(app.StateDir, "login-qr.png")
	if st, err := os.Stat(qrPath); err != nil || st.Size() == 0 {
		t.Fatalf("expected login-qr.png to exist, got err=%v", err)
	}

	// 4. Status shows pending_login=true, credential_status=missing
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "status"}, app); code != 0 {
		t.Fatalf("auth status failed (%d): %s", code, out.String())
	}
	env := decodeEnv(t, out)
	data := env["data"].(map[string]interface{})
	if data["credential_status"] != "missing" || data["pending_login"] != true {
		t.Fatalf("unexpected status while pending: %+v", data)
	}

	// 5. Complete while pending -> status: pending (exit 0)
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "login", "--complete"}, app); code != 0 || !strings.Contains(out.String(), `"pending"`) {
		t.Fatalf("expected pending exit 0, got %d: %s", code, out.String())
	}

	// 6. Denied clears pending login
	tokenState = "denied"
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "login", "--complete"}, app); code != client.ExitForbidden {
		t.Fatalf("expected exit 4 on access_denied, got %d: %s", code, out.String())
	}
	if _, found, _ := client.LoadJSON[client.PendingLogin](sec, client.PendingKey(app.Server)); found {
		t.Fatalf("expected pending login cleared after access_denied")
	}

	// 7. Re-begin + approve -> complete succeeds, status valid + missing_scopes populated
	tokenState = "success"
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "login", "--begin"}, app); code != 0 {
		t.Fatalf("re-begin failed: %s", out.String())
	}
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "login", "--complete"}, app); code != 0 || !strings.Contains(out.String(), `"success"`) {
		t.Fatalf("complete failed (%d): %s", code, out.String())
	}

	// Reuse existing login without --force
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "login"}, app); code != 0 || !strings.Contains(out.String(), `"reused": true`) {
		t.Fatalf("expected reused login, got %d: %s", code, out.String())
	}

	// --force starts a new pending session
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "login", "--force", "--begin"}, app); code != 0 || !strings.Contains(out.String(), `"pending"`) {
		t.Fatalf("expected --force --begin pending, got %d: %s", code, out.String())
	}

	// Status checks: valid, access_expired, expired
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "status"}, app); code != 0 {
		t.Fatalf("status failed: %s", out.String())
	}
	data = decodeEnv(t, out)["data"].(map[string]interface{})
	if data["credential_status"] != "valid" || data["logged_in"] != true {
		t.Fatalf("unexpected valid status: %+v", data)
	}
	if ms, _ := data["missing_scopes"].([]interface{}); len(ms) != 3 {
		t.Fatalf("expected 3 missing_scopes, got %+v", ms)
	}

	// Access expired -> still logged_in=true, credential_status=access_expired
	app.Now = func() time.Time { return time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC) }
	out.Reset()
	_ = Run(context.Background(), []string{"auth", "status"}, app)
	if decodeEnv(t, out)["data"].(map[string]interface{})["credential_status"] != "access_expired" {
		t.Fatalf("expected access_expired: %s", out.String())
	}
	// Refresh expired -> logged_in=false, credential_status=expired
	app.Now = func() time.Time { return time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC) }
	out.Reset()
	_ = Run(context.Background(), []string{"auth", "status"}, app)
	data = decodeEnv(t, out)["data"].(map[string]interface{})
	if data["credential_status"] != "expired" || data["logged_in"] != false {
		t.Fatalf("expected expired + logged_in=false: %+v", data)
	}

	// Restore Now and verify devices, revoke-device, logout
	app.Now = func() time.Time { return time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC) }
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "devices"}, app); code != 0 || !strings.Contains(out.String(), "dev-live") {
		t.Fatalf("auth devices failed (%d): %s", code, out.String())
	}
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "revoke-device", "dev-other"}, app); code != 0 || revokedID != "dev-other" {
		t.Fatalf("auth revoke-device failed (%d, id=%q): %s", code, revokedID, out.String())
	}
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "logout"}, app); code != 0 || !logoutCalled {
		t.Fatalf("auth logout failed (%d, called=%v): %s", code, logoutCalled, out.String())
	}
	if _, found, _ := client.LoadJSON[client.Credentials](sec, client.CredentialKey(app.Server)); found {
		t.Fatalf("expected credentials deleted on logout")
	}
}

func TestAllStockSubcommandsAndRequestContract(t *testing.T) {
	fileSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("binary-content"))
	}))
	defer fileSrv.Close()

	type captured struct {
		method  string
		path    string
		query   string
		body    string
		idemKey string
		confirm string
		dryRun  string
	}
	var last captured

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		last = captured{
			method:  r.Method,
			path:    r.URL.Path,
			query:   r.URL.RawQuery,
			body:    string(b),
			idemKey: r.Header.Get("X-Stock-Idempotency-Key"),
			confirm: r.Header.Get("X-Stock-Confirm"),
			dryRun:  r.Header.Get("X-Stock-Dry-Run"),
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/demo") || strings.HasSuffix(r.URL.Path, "/download") || strings.HasSuffix(r.URL.Path, "/certificate"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok":   true,
				"data": map[string]interface{}{"url": fileSrv.URL + "/asset.bin", "file_name": "asset.bin"},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": map[string]interface{}{"ok": true}})
		}
	}))
	defer apiSrv.Close()

	app, out, sec := newTestApp(t, apiSrv.URL)
	seedAuth(t, app, sec)

	// Validation errors (exit 2)
	usageErrs := [][]string{
		{"search"},
		{"items", "batch"},
		{"cart", "add"},
		{"cart", "remove"},
		{"purchases", "download", "100"},
		{"purchases", "certificate", "100"},
		{"vip", "claim"},
		{"--output", "text", "self", "version"},
		{"--timeout", "0s", "self", "version"},
		{"--timeout", "10m", "self", "version"},
		{"unknown-cmd"},
		{"items", "unknown-sub"},
		{"hot", "extra-arg"},
	}
	for _, argv := range usageErrs {
		out.Reset()
		app.Output = "json"
		app.Timeout = 5 * time.Second
		if code := Run(context.Background(), argv, app); code != client.ExitUsage {
			t.Fatalf("args %v: expected exit 2, got %d: %s", argv, code, out.String())
		}
	}
	app.Output = "json"
	app.Timeout = 5 * time.Second

	// Relative XPC_STOCK_AUTH_DIR rejected
	t.Setenv("XPC_STOCK_AUTH_DIR", "relative/dir")
	appRel := &App{Server: apiSrv.URL, Timeout: 5 * time.Second, StateDir: t.TempDir(), Out: out, Err: &bytes.Buffer{}}
	out.Reset()
	if code := Run(context.Background(), []string{"auth", "status"}, appRel); code != client.ExitUsage || !strings.Contains(out.String(), "invalid_auth_dir") {
		t.Fatalf("expected invalid_auth_dir exit 2, got %d: %s", code, out.String())
	}

	// Full command matrix
	dlDir := t.TempDir()
	cases := []struct {
		argv        []string
		wantMethod  string
		wantPath    string
		wantQueryIn string
		wantIdem    string // "auto" / exact / ""
	}{
		{[]string{"search", "--q", "海边", "--type", "music", "--page", "2", "--page-size", "10", "--aspect-ratio", "16:9", "--is-ai", "0", "--duration", "10-30", "--resolution", "4K", "--second-category-id", "5", "--vip-area-type", "personVip"}, "GET", "/api/cli/v1/search", "vipAreaType=personVip", ""},
		{[]string{"hot", "--type", "footage"}, "GET", "/api/cli/v1/hot", "type=footage", ""},
		{[]string{"quota"}, "GET", "/api/cli/v1/quota", "", ""},
		{[]string{"items", "get", "FO123456"}, "GET", "/api/cli/v1/items/FO123456", "", ""},
		{[]string{"items", "batch", "--ids", "FO1,FO2"}, "GET", "/api/cli/v1/items", "ids=FO1%2CFO2", ""},
		{[]string{"items", "license", "FO123456"}, "GET", "/api/cli/v1/items/FO123456/license", "", ""},
		{[]string{"items", "demo", "FO123456", "--out", filepath.Join(dlDir, "demo.mp4")}, "POST", "/api/cli/v1/items/FO123456/demo", "", ""},
		{[]string{"cart", "list"}, "GET", "/api/cli/v1/cart", "", ""},
		{[]string{"cart", "add", "--sku-ids", "S1,S2", "--keyword", "夜景", "--yes"}, "POST", "/api/cli/v1/cart", "", "auto"},
		{[]string{"cart", "remove", "--cart-item-ids", "101", "--yes", "--idempotency-key", "custom-k1"}, "POST", "/api/cli/v1/cart/remove", "", "custom-k1"},
		{[]string{"cart", "checkout-url", "--sku-id", "S1"}, "GET", "/api/cli/v1/cart/checkout-url", "sku_id=S1", ""},
		{[]string{"favorites", "list", "--type", "photo", "--page", "2", "--page-size", "15"}, "GET", "/api/cli/v1/favorites", "type=photo", ""},
		{[]string{"favorites", "add", "FO123456", "--yes"}, "POST", "/api/cli/v1/favorites", "", "auto"},
		{[]string{"favorites", "remove", "FO123456", "--yes"}, "POST", "/api/cli/v1/favorites/remove", "", "auto"},
		{[]string{"purchases", "list", "--type", "footage", "--page", "1", "--page-size", "5"}, "GET", "/api/cli/v1/purchases", "type=footage", ""},
		{[]string{"purchases", "download", "1001", "--order-no", "ORD1", "--out", filepath.Join(dlDir, "orig.mov")}, "GET", "/api/cli/v1/purchases/1001/download", "order_no=ORD1", ""},
		{[]string{"purchases", "download-sku", "SKU1", "--out", filepath.Join(dlDir, "sku.mov")}, "POST", "/api/cli/v1/skus/SKU1/download", "", ""},
		{[]string{"purchases", "certificate", "1001", "--order-no", "ORD1", "--out", filepath.Join(dlDir, "cert.pdf")}, "GET", "/api/cli/v1/purchases/1001/certificate", "order_no=ORD1", ""},
		{[]string{"vip", "status"}, "GET", "/api/cli/v1/vip", "", ""},
		{[]string{"vip", "claim", "--sku-ids", "SKU_FREE", "--dry-run"}, "POST", "/api/cli/v1/vip/claim", "", ""},
		{[]string{"vip", "claim", "--sku-ids", "SKU_FREE", "--yes"}, "POST", "/api/cli/v1/vip/claim", "", "auto"},
	}
	for _, tc := range cases {
		out.Reset()
		code := Run(context.Background(), tc.argv, app)
		if code != 0 {
			t.Fatalf("args %v failed (exit %d): %s", tc.argv, code, out.String())
		}
		if last.method != tc.wantMethod || last.path != tc.wantPath {
			t.Fatalf("args %v: got %s %s, want %s %s", tc.argv, last.method, last.path, tc.wantMethod, tc.wantPath)
		}
		if tc.wantQueryIn != "" && !strings.Contains(last.query, tc.wantQueryIn) {
			t.Fatalf("args %v: query %q missing %q", tc.argv, last.query, tc.wantQueryIn)
		}
		switch tc.wantIdem {
		case "auto":
			if len(last.idemKey) != 24 {
				t.Fatalf("args %v: expected auto 24-hex idempotency key, got %q", tc.argv, last.idemKey)
			}
		case "":
		default:
			if last.idemKey != tc.wantIdem {
				t.Fatalf("args %v: idemKey = %q, want %q", tc.argv, last.idemKey, tc.wantIdem)
			}
		}
	}
}

func TestDownloadRefererTrustResolveDestAndSelfUpdate(t *testing.T) {
	// Trusted vs untrusted Referer hosts
	if !isTrustedRefererHost("us-stock5.xpccdn.com", "https://stock.xinpianchang.com") {
		t.Fatal("expected *.xpccdn.com trusted")
	}
	if !isTrustedRefererHost("stock.xinpianchang.com", "https://stock.xinpianchang.com") {
		t.Fatal("expected *.xinpianchang.com trusted")
	}
	if isTrustedRefererHost("evil-xpccdn.com", "https://stock.xinpianchang.com") {
		t.Fatal("suffix bypass host must NOT be trusted")
	}
	if isTrustedRefererHost("bucket.s3.amazonaws.com", "https://stock.xinpianchang.com") {
		t.Fatal("third-party S3 host must NOT receive Referer")
	}

	// resolveDestPath cases
	tmpDir := t.TempDir()
	if got := resolveDestPath("", "a.mp4"); got != "a.mp4" {
		t.Fatalf("empty outPath = %q", got)
	}
	if got := resolveDestPath(tmpDir, "a.mp4"); got != filepath.Join(tmpDir, "a.mp4") {
		t.Fatalf("existing dir outPath = %q", got)
	}
	if got := resolveDestPath(filepath.Join(tmpDir, "newdir")+"/", "a.mp4"); got != filepath.Join(tmpDir, "newdir", "a.mp4") {
		t.Fatalf("trailing slash outPath = %q", got)
	}
	if got := resolveDestPath(filepath.Join(tmpDir, "noextdir"), "a.mp4"); got != filepath.Join(tmpDir, "noextdir", "a.mp4") {
		t.Fatalf("extensionless outPath = %q", got)
	}
	if got := resolveDestPath(filepath.Join(tmpDir, "custom.mov"), "a.mp4"); got != filepath.Join(tmpDir, "custom.mov") {
		t.Fatalf("explicit file outPath = %q", got)
	}

	// compareVersion
	if compareVersion("0.1.1", "0.1.0") <= 0 || compareVersion("v0.2.0-rc1", "0.1.9") <= 0 || compareVersion("0.1.1", "0.1.1") != 0 || compareVersion("0.1.0", "0.1.1") >= 0 {
		t.Fatal("compareVersion ordering mismatch")
	}

	// self version & non-HTTPS manifest rejection
	app, out, _ := newTestApp(t, "https://stock.xinpianchang.com")
	if code := Run(context.Background(), []string{"self", "version"}, app); code != 0 || !strings.Contains(out.String(), `"version"`) {
		t.Fatalf("self version failed (%d): %s", code, out.String())
	}

	prevManifest := VersionManifestURL
	t.Cleanup(func() { VersionManifestURL = prevManifest })
	VersionManifestURL = "http://insecure.example.com/distribution.json"
	out.Reset()
	if code := Run(context.Background(), []string{"self", "update", "--check"}, app); code != client.ExitGeneral || !strings.Contains(out.String(), "invalid_manifest") {
		t.Fatalf("expected invalid_manifest for HTTP manifest, got %d: %s", code, out.String())
	}
}

func TestSearchHelpExcludesTemplateType(t *testing.T) {
	app, out, _ := newTestApp(t, "https://stock.xinpianchang.com")
	if code := Run(context.Background(), []string{"search", "--help"}, app); code != 0 {
		t.Fatalf("search --help failed (%d): %s", code, out.String())
	}
	help := out.String()
	if strings.Contains(help, "template") {
		t.Fatalf("search --help must not advertise unsupported type template:\n%s", help)
	}
	for _, typ := range []string{"footage", "ae", "music", "photo", "illustration", "sfx"} {
		if !strings.Contains(help, typ) {
			t.Fatalf("search --help missing valid type %q:\n%s", typ, help)
		}
	}
}
