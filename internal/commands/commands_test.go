package commands

import (
	"bytes"
	"context"
	"encoding/json"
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

	// 5. Non-HTTPS non-loopback download URL must be rejected
	out.Reset()
	code = Run(context.Background(), []string{"items", "preview", "FO_INSECURE", "--out", outDir}, app)
	if code != client.ExitGeneral || !strings.Contains(out.String(), "download_unavailable") {
		t.Fatalf("expected download_unavailable for non-HTTPS URL, got %d: %s", code, out.String())
	}
}
