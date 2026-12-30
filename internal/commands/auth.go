package commands

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/spf13/cobra"

	"github.com/xinpianchang/stock-cli/internal/client"
)

var AllScopes = []string{
	"stock.search",
	"stock.purchases",
	"stock.cart",
	"stock.vip_claim",
	"stock.download",
}

type LoginView struct {
	Status            string   `json:"status"` // pending / success
	VerificationURL   string   `json:"verification_url,omitempty"`
	UserCode          string   `json:"user_code,omitempty"`
	QRImagePath       string   `json:"qr_image_path,omitempty"`
	ExpiresAt         string   `json:"expires_at,omitempty"`
	RetryAfterSeconds int      `json:"retry_after_seconds,omitempty"`
	UserID            uint64   `json:"user_id,omitempty"`
	Username          string   `json:"username,omitempty"`
	Scopes            []string `json:"scopes,omitempty"`
	Reused            bool     `json:"reused,omitempty"`
}

type StatusView struct {
	LoggedIn          bool     `json:"logged_in"`
	CredentialStatus  string   `json:"credential_status"`
	Server            string   `json:"server"`
	UserID            uint64   `json:"user_id,omitempty"`
	Username          string   `json:"username,omitempty"`
	DeviceID          string   `json:"device_id,omitempty"`
	GrantedScopes     []string `json:"granted_scopes,omitempty"`
	MissingScopes     []string `json:"missing_scopes,omitempty"`
	AccessExpiresAt   string   `json:"access_expires_at,omitempty"`
	RefreshExpiresAt  string   `json:"refresh_expires_at,omitempty"`
	PendingLogin      bool     `json:"pending_login"`
	CredentialBackend string   `json:"credential_backend"`
}

func ts(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).In(time.FixedZone("Asia/Shanghai", 8*3600)).Format(time.RFC3339)
}

func missingScopes(granted []string) []string {
	set := map[string]bool{}
	for _, s := range granted {
		set[s] = true
	}
	var out []string
	for _, s := range AllScopes {
		if !set[s] {
			out = append(out, s)
		}
	}
	return out
}

func terminalPrintf(w io.Writer, format string, args ...interface{}) {
	s := fmt.Sprintf(format, args...)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	_, _ = io.WriteString(w, s)
}

func authCommand(a *App) *cobra.Command {
	auth := &cobra.Command{Use: "auth", Short: "登录、授权状态、设备管理与退出"}

	var begin, complete, force bool
	login := &cobra.Command{
		Use:   "login",
		Short: "网页设备码授权登录；AI Agent 请用 --begin 与 --complete 分两步",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if begin && complete {
				return client.Failure("invalid_flags", "--begin 与 --complete 不能同时使用", client.ExitUsage)
			}
			view, err := a.login(cmd.Context(), begin, complete, force)
			if err != nil {
				return err
			}
			return a.emit(view)
		},
	}
	login.Flags().BoolVar(&begin, "begin", false, "发起登录并立刻返回授权链接和验证码")
	login.Flags().BoolVar(&complete, "complete", false, "在网页确认后换取并保存令牌")
	login.Flags().BoolVar(&force, "force", false, "忽略已有登录态，重新发起授权")

	status := &cobra.Command{
		Use:   "status",
		Short: "查看本机登录态与已授权限（只读本机，不联网）",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			view := StatusView{
				Server:            s.Client.Base,
				CredentialStatus:  "missing",
				CredentialBackend: s.Secrets.Backend(),
			}
			if pending, ok, _ := client.LoadJSON[client.PendingLogin](s.Secrets, client.PendingKey(s.Client.Base)); ok && pending.ExpiresAt > a.now().Unix() {
				view.PendingLogin = true
			}
			cred, found, err := s.Load()
			if err != nil {
				return err
			}
			if found {
				view.UserID = cred.UserID
				view.Username = cred.Username
				view.DeviceID = cred.DeviceID
				view.GrantedScopes = cred.Scopes
				view.MissingScopes = missingScopes(cred.Scopes)
				view.AccessExpiresAt = ts(cred.AccessExpiresAt)
				view.RefreshExpiresAt = ts(cred.RefreshExpiresAt)
				now := a.now().Unix()
				switch {
				case cred.RefreshExpiresAt <= now:
					view.CredentialStatus = "expired"
				case cred.AccessExpiresAt <= now:
					view.LoggedIn = true
					view.CredentialStatus = "access_expired"
				default:
					view.LoggedIn = true
					view.CredentialStatus = "valid"
				}
			}
			return a.emit(view)
		},
	}

	devices := &cobra.Command{
		Use:   "devices",
		Short: "查看当前账号已授权的素材 CLI 设备",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			out, err := s.Call(cmd.Context(), client.Request{Method: "GET", Path: "/auth/devices"})
			if err != nil {
				return err
			}
			return a.emit(out)
		},
	}

	revoke := &cobra.Command{
		Use:   "revoke-device <device_id>",
		Short: "撤销指定设备的素材 CLI 授权",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			out, err := s.Call(cmd.Context(), client.Request{Method: "POST", Path: "/auth/devices/" + url.PathEscape(args[0]) + "/revoke"})
			if err != nil {
				return err
			}
			return a.emit(out)
		},
	}

	logout := &cobra.Command{
		Use:   "logout",
		Short: "退出登录并撤销本设备授权",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			cred, found, _ := s.Load()
			if found {
				_ = s.Client.Do(cmd.Context(), "POST", "/auth/logout", nil, nil, cred.AccessToken, nil)
			}
			_ = s.Secrets.Delete(client.CredentialKey(s.Client.Base))
			_ = s.Secrets.Delete(client.PendingKey(s.Client.Base))
			return a.emit(map[string]interface{}{"logged_out": true})
		},
	}

	auth.AddCommand(login, status, devices, revoke, logout)
	return auth
}

func detectAgent() string {
	switch {
	case os.Getenv("CLAUDECODE") != "" || os.Getenv("CLAUDE_CODE_ENTRYPOINT") != "":
		return "claude-code"
	case os.Getenv("CODEX_SANDBOX") != "" || os.Getenv("CODEX_CI") != "":
		return "codex"
	default:
		return "terminal"
	}
}

func (a *App) login(ctx context.Context, begin, complete, force bool) (*LoginView, error) {
	s, err := a.session()
	if err != nil {
		return nil, err
	}
	if !force && !complete {
		if cred, found, err := s.Load(); err == nil && found && cred.RefreshExpiresAt > a.now().Unix() {
			return &LoginView{
				Status:   "success",
				UserID:   cred.UserID,
				Username: cred.Username,
				Scopes:   cred.Scopes,
				Reused:   true,
			}, nil
		}
	}
	if complete {
		return a.completeLogin(ctx, s)
	}
	pending, err := a.beginLogin(ctx, s)
	if err != nil {
		return nil, err
	}
	if begin {
		return &LoginView{
			Status:            "pending",
			VerificationURL:   pending.VerificationURL,
			UserCode:          pending.UserCode,
			QRImagePath:       pending.QRImagePath,
			ExpiresAt:         ts(pending.ExpiresAt),
			RetryAfterSeconds: pending.Interval,
		}, nil
	}
	terminalPrintf(a.Err, "请在浏览器打开授权页：%s\n输入验证码：%s\n等待网页确认...\n", pending.VerificationURL, pending.UserCode)
	interval := time.Duration(pending.Interval) * time.Second
	if interval < 2*time.Second {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, client.Failure("request_canceled", "已取消登录等待", client.ExitGeneral)
		case <-ticker.C:
			view, err := a.completeLogin(ctx, s)
			if err != nil {
				return nil, err
			}
			if view.Status == "success" {
				return view, nil
			}
		}
	}
}

func (a *App) beginLogin(ctx context.Context, s *client.Session) (*client.PendingLogin, error) {
	host, _ := os.Hostname()
	if host == "" {
		host = "xpc-stock-cli"
	}
	var created struct {
		SessionID       string `json:"session_id"`
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURL string `json:"verification_url"`
		ExpiresAt       int64  `json:"expires_at"`
		Interval        int    `json:"interval"`
	}
	err := s.Client.Do(ctx, "POST", "/auth/device-sessions", nil, map[string]interface{}{
		"client_agent": detectAgent(),
		"client_name":  host,
		"scopes":       AllScopes,
	}, "", &created)
	if err != nil {
		return nil, err
	}
	qrPath := ""
	if dir, err := a.stateDir(); err == nil {
		_ = os.MkdirAll(dir, 0o700)
		p := filepath.Join(dir, "login-qr.png")
		if qrcode.WriteFile(created.VerificationURL, qrcode.Medium, 256, p) == nil {
			qrPath = p
		}
	}
	pending := client.PendingLogin{
		Server:          s.Client.Base,
		SessionID:       created.SessionID,
		DeviceCode:      created.DeviceCode,
		UserCode:        created.UserCode,
		VerificationURL: created.VerificationURL,
		ExpiresAt:       created.ExpiresAt,
		Interval:        created.Interval,
		QRImagePath:     qrPath,
	}
	if err := client.SaveJSON(s.Secrets, client.PendingKey(s.Client.Base), pending); err != nil {
		return nil, err
	}
	return &pending, nil
}

func (a *App) completeLogin(ctx context.Context, s *client.Session) (*LoginView, error) {
	pending, found, err := client.LoadJSON[client.PendingLogin](s.Secrets, client.PendingKey(s.Client.Base))
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, client.Failure("no_pending_login", "没有进行中的登录，请先运行 xpc-stock auth login --begin", client.ExitAuth)
	}
	var pair client.TokenPair
	err = s.Client.Do(ctx, "POST", "/auth/token", nil, map[string]string{
		"device_code":  pending.DeviceCode,
		"client_agent": detectAgent(),
	}, "", &pair)
	if err != nil {
		ce := client.AsError(err)
		if ce.Code == "authorization_pending" || ce.Code == "slow_down" {
			return &LoginView{
				Status:            "pending",
				VerificationURL:   pending.VerificationURL,
				UserCode:          pending.UserCode,
				ExpiresAt:         ts(pending.ExpiresAt),
				RetryAfterSeconds: pending.Interval,
			}, nil
		}
		if ce.Code == "expired_token" || ce.Code == "access_denied" || ce.Code == "invalid_grant" {
			_ = s.Secrets.Delete(client.PendingKey(s.Client.Base))
		}
		return nil, err
	}
	cred := client.FromPair(s.Client.Base, pair)
	if err := client.SaveJSON(s.Secrets, client.CredentialKey(s.Client.Base), cred); err != nil {
		return nil, err
	}
	_ = s.Secrets.Delete(client.PendingKey(s.Client.Base))
	return &LoginView{
		Status:   "success",
		UserID:   cred.UserID,
		Username: cred.Username,
		Scopes:   cred.Scopes,
	}, nil
}
