package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNormalizeServer(t *testing.T) {
	t.Setenv("XPC_STOCK_LOCAL_HTTP", "stock.local.vmovier.cc,dev.local")

	valid := []struct {
		in   string
		want string
	}{
		{"https://stock.xinpianchang.com", "https://stock.xinpianchang.com"},
		{"https://stock.xinpianchang.com/", "https://stock.xinpianchang.com"},
		{"https://stock.xinpianchang.com/api/cli/v1", "https://stock.xinpianchang.com"},
		{"https://stock.xinpianchang.com/api/cli/v1/", "https://stock.xinpianchang.com"},
		{"http://localhost:8080/", "http://localhost:8080"},
		{"http://127.0.0.1:8080/api/cli/v1", "http://127.0.0.1:8080"},
		{"http://[::1]:8080/", "http://[::1]:8080"},
		{"http://stock.local.vmovier.cc:8080/", "http://stock.local.vmovier.cc:8080"},
	}
	for _, tc := range valid {
		got, err := NormalizeServer(tc.in)
		if err != nil {
			t.Fatalf("NormalizeServer(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("NormalizeServer(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"",
		"stock.xinpianchang.com",
		"http://stock.xinpianchang.com",
		"https://user:pass@stock.xinpianchang.com",
		"https://stock.xinpianchang.com?foo=1",
		"https://stock.xinpianchang.com#frag",
		"ftp://stock.xinpianchang.com",
	}
	for _, in := range invalid {
		if _, err := NormalizeServer(in); err == nil {
			t.Fatalf("NormalizeServer(%q) expected error, got nil", in)
		} else if AsError(err).Exit != ExitUsage {
			t.Fatalf("NormalizeServer(%q) exit = %d, want %d", in, AsError(err).Exit, ExitUsage)
		}
	}
}

func TestFileSecretsAndSessionLoadValidation(t *testing.T) {
	dir := t.TempDir()
	fs := FileSecrets{Dir: dir}
	if fs.Backend() != "file" {
		t.Fatalf("Backend() = %q, want file", fs.Backend())
	}

	// Missing key returns ErrSecretNotFound; Delete is idempotent
	if _, err := fs.Get("cred:https://stock.xinpianchang.com"); err != ErrSecretNotFound {
		t.Fatalf("expected ErrSecretNotFound, got %v", err)
	}
	if err := fs.Delete("cred:https://stock.xinpianchang.com"); err != nil {
		t.Fatalf("delete missing key failed: %v", err)
	}

	// Write atomic + 0600 permissions
	key := CredentialKey("https://stock.xinpianchang.com")
	if err := fs.Set(key, `{"version":1,"server":"https://stock.xinpianchang.com"}`); err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 secret file, got %v (%v)", len(entries), err)
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(filepath.Join(dir, entries[0].Name()))
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("secret file perm = %o, want 0600", st.Mode().Perm())
		}
	}

	// Corrupted JSON -> credential_invalid
	if err := fs.Set(key, `{not-json`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadJSON[Credentials](fs, key); AsError(err).Code != "credential_invalid" {
		t.Fatalf("expected credential_invalid, got %v", err)
	}

	// Version / server mismatch -> credential_binding_mismatch
	c, err := New("https://stock.xinpianchang.com", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{Client: c, Secrets: fs, LockDir: t.TempDir()}
	if err := SaveJSON(fs, key, Credentials{Version: 99, Server: "https://stock.xinpianchang.com"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(); AsError(err).Code != "credential_binding_mismatch" {
		t.Fatalf("expected credential_binding_mismatch for version, got %v", err)
	}
	if err := SaveJSON(fs, key, Credentials{Version: 1, Server: "https://other.example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(); AsError(err).Code != "credential_binding_mismatch" {
		t.Fatalf("expected credential_binding_mismatch for server, got %v", err)
	}

	if err := fs.Delete(key); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.Load(); err != nil || found {
		t.Fatalf("expected empty after delete, got found=%v err=%v", found, err)
	}
}

func TestSessionAutoRefreshForceRefreshAndFailureModes(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	var refreshCalls atomic.Int32
	var refreshMode atomic.Int32 // 0=ok, 1=auth_required, 2=500
	var searchCalls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/cli/v1/auth/refresh":
			n := refreshCalls.Add(1)
			switch refreshMode.Load() {
			case 1:
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"ok":    false,
					"error": map[string]interface{}{"code": "auth_required", "message": "revoked"},
				})
				return
			case 2:
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"ok":    false,
					"error": map[string]interface{}{"code": "service_unavailable", "message": "down", "retryable": true},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok": true,
				"data": map[string]interface{}{
					"access_token":       "xstk_at_new_" + string(rune('0'+n)),
					"refresh_token":      "xstk_rt_new_" + string(rune('0'+n)),
					"access_expires_at":  now.Add(2 * time.Hour).Unix(),
					"refresh_expires_at": now.Add(30 * 24 * time.Hour).Unix(),
					"device_id":          "dev-1",
					"scopes":             []string{"stock.search"},
					"user":               map[string]interface{}{"id": 42, "username": "alice"},
				},
			})
		case "/api/cli/v1/quota":
			c := searchCalls.Add(1)
			if c == 1 && r.Header.Get("X-Stock-CLI-Token") == "xstk_at_stale_server" {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"ok":    false,
					"error": map[string]interface{}{"code": "token_expired", "message": "expired"},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"ok":   true,
				"data": map[string]interface{}{"token_seen": r.Header.Get("X-Stock-CLI-Token")},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	fs := FileSecrets{Dir: t.TempDir()}
	s := &Session{Client: c, Secrets: fs, LockDir: t.TempDir(), Now: func() time.Time { return now }}

	// 1. Proactive refresh when AccessExpiresAt <= now+60s
	seed := Credentials{
		Version:          1,
		Server:           srv.URL,
		UserID:           42,
		Username:         "alice",
		DeviceID:         "dev-1",
		Scopes:           []string{"stock.search"},
		AccessToken:      "xstk_at_old",
		RefreshToken:     "xstk_rt_old",
		AccessExpiresAt:  now.Add(30 * time.Second).Unix(),
		RefreshExpiresAt: now.Add(24 * time.Hour).Unix(),
	}
	if err := SaveJSON(fs, CredentialKey(srv.URL), seed); err != nil {
		t.Fatal(err)
	}
	cred, err := s.Access(context.Background())
	if err != nil {
		t.Fatalf("proactive refresh failed: %v", err)
	}
	if cred.AccessToken != "xstk_at_new_1" || cred.RefreshToken != "xstk_rt_new_1" {
		t.Fatalf("unexpected refreshed cred: %+v", cred)
	}

	// 2. Reactive ForceRefresh when server returns token_expired
	seed.AccessToken = "xstk_at_stale_server"
	seed.AccessExpiresAt = now.Add(time.Hour).Unix()
	if err := SaveJSON(fs, CredentialKey(srv.URL), seed); err != nil {
		t.Fatal(err)
	}
	out, err := s.Call(context.Background(), Request{Method: "GET", Path: "/quota"})
	if err != nil {
		t.Fatalf("reactive refresh Call failed: %v", err)
	}
	if m, _ := out.(map[string]interface{}); m["token_seen"] != "xstk_at_new_2" {
		t.Fatalf("expected retried request with rotated token, got %+v", out)
	}

	// 3. Transient 5xx refresh error -> auth_refresh_failed, credentials preserved
	refreshMode.Store(2)
	seed.AccessExpiresAt = now.Add(-time.Minute).Unix()
	if err := SaveJSON(fs, CredentialKey(srv.URL), seed); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Access(context.Background()); AsError(err).Code != "auth_refresh_failed" {
		t.Fatalf("expected auth_refresh_failed, got %v", err)
	}
	if _, found, _ := s.Load(); !found {
		t.Fatalf("transient refresh failure must NOT delete local credentials")
	}

	// 4. Refresh returns auth_required -> local credentials cleared
	refreshMode.Store(1)
	if _, err := s.Access(context.Background()); AsError(err).Code != "auth_required" {
		t.Fatalf("expected auth_required, got %v", err)
	}
	if _, found, _ := s.Load(); found {
		t.Fatalf("auth_required during refresh must delete local credentials")
	}
}

func TestDoRequestNoRedirectWriteTimeoutAndExitCodes(t *testing.T) {
	// 1. API client must NOT follow redirects (prevents X-Stock-CLI-Token leakage)
	var redirectTargetHit atomic.Bool
	evilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHit.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer evilSrv.Close()

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/cli/v1/redirect":
			http.Redirect(w, r, evilSrv.URL+"/steal", http.StatusFound)
		case "/api/cli/v1/slow-write":
			time.Sleep(250 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer apiSrv.Close()

	c, err := New(apiSrv.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	err = c.Do(context.Background(), "GET", "/redirect", nil, nil, "xstk_at_secret", nil)
	if err == nil {
		t.Fatal("expected error on 302 redirect response")
	}
	if redirectTargetHit.Load() {
		t.Fatal("API client followed redirect and leaked request!")
	}
	if AsError(err).Code != "unexpected_response" || AsError(err).HTTPStatus != http.StatusFound {
		t.Fatalf("unexpected redirect error: %+v", AsError(err))
	}

	// 2. Confirmed non-dry-run write timeout -> write_outcome_unknown
	prevWriteTimeout := WriteTimeout
	WriteTimeout = 80 * time.Millisecond
	t.Cleanup(func() { WriteTimeout = prevWriteTimeout })
	cShort, _ := New(apiSrv.URL, 80*time.Millisecond)
	err = cShort.DoRequest(context.Background(), Request{
		Method:  "POST",
		Path:    "/slow-write",
		Confirm: true,
		DryRun:  false,
	}, "xstk_at_secret", nil)
	if AsError(err).Code != "write_outcome_unknown" || AsError(err).Exit != ExitGeneral {
		t.Fatalf("expected write_outcome_unknown (exit 1), got %+v", AsError(err))
	}

	// 3. Invalid path rejected before network call
	if err := c.Do(context.Background(), "GET", "../etc/passwd", nil, nil, "", nil); AsError(err).Code != "invalid_path" {
		t.Fatalf("expected invalid_path, got %v", err)
	}

	// 4. Exit code mapping matrix
	cases := []struct {
		status int
		err    *Error
		want   int
	}{
		{400, &Error{Code: "confirmation_required"}, ExitUsage},
		{400, &Error{Code: "result_window_exceeded"}, ExitUsage},
		{400, &Error{Code: "too_many_items"}, ExitUsage},
		{400, &Error{Code: "file_exists"}, ExitUsage},
		{401, &Error{Code: "auth_required"}, ExitAuth},
		{403, &Error{Code: "scope_insufficient"}, ExitForbidden},
		{403, &Error{Code: "realname_required"}, ExitForbidden},
		{402, &Error{Code: "not_free"}, ExitForbidden},
		{429, &Error{Code: "quota_exceeded", Retryable: false}, ExitForbidden},
		{429, &Error{Code: "quota_exceeded", Retryable: true}, ExitRetryable},
		{429, &Error{Code: "rate_limited", Retryable: true}, ExitRetryable},
		{503, &Error{Code: "service_unavailable", Retryable: true}, ExitRetryable},
		{500, &Error{Code: "write_outcome_unknown"}, ExitGeneral},
	}
	for _, tc := range cases {
		if got := exitFor(tc.status, tc.err); got != tc.want {
			t.Fatalf("exitFor(%d, %s) = %d, want %d", tc.status, tc.err.Code, got, tc.want)
		}
	}
	if !strings.HasPrefix(UserAgent(), "xpc-stock-cli/") {
		t.Fatalf("unexpected UserAgent: %q", UserAgent())
	}
}
