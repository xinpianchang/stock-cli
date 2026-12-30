// Package commands 实现新片场素材 CLI（xpc-stock）的全部命令组。
package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/xinpianchang/stock-cli/internal/client"
)

var (
	Version            = "0.1.0"
	DefaultServer      = "https://stock.xinpianchang.com"
	VersionManifestURL = "https://raw.githubusercontent.com/xinpianchang/stock-cli/main/distribution.json"
	VersionInstallURL  = "https://github.com/xinpianchang/stock-cli/blob/main/INSTALL.md"
)

type App struct {
	Server   string
	Timeout  time.Duration
	Output   string
	StateDir string
	Secrets  client.Secrets
	Out      io.Writer
	Err      io.Writer
	Now      func() time.Time
	OpenURL  func(string) error
}

type Envelope struct {
	OK    bool          `json:"ok"`
	Data  interface{}   `json:"data,omitempty"`
	Error *client.Error `json:"error,omitempty"`
	Meta  Meta          `json:"meta"`
}

type Meta struct {
	SchemaVersion string `json:"schema_version"`
	CLIVersion    string `json:"cli_version"`
}

func (a *App) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *App) emit(v interface{}) error {
	enc := json.NewEncoder(a.Out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(Envelope{OK: true, Data: v, Meta: Meta{SchemaVersion: "1", CLIVersion: Version}})
}

func (a *App) emitError(err error) int {
	e := client.AsError(err)
	if e.Exit == 0 {
		e.Exit = client.ExitGeneral
	}
	enc := json.NewEncoder(a.Out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(Envelope{OK: false, Error: e, Meta: Meta{SchemaVersion: "1", CLIVersion: Version}})
	return e.Exit
}

func (a *App) server() (string, error) {
	raw := a.Server
	if raw == "" {
		raw = os.Getenv("XPC_STOCK_SERVER")
	}
	if raw == "" {
		raw = DefaultServer
	}
	return client.NormalizeServer(raw)
}

func (a *App) stateDir() (string, error) {
	if a.StateDir != "" {
		return filepath.Abs(a.StateDir)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "xpc-stock"), nil
}

func (a *App) secrets() (client.Secrets, error) {
	if a.Secrets != nil {
		return a.Secrets, nil
	}
	if dir := os.Getenv("XPC_STOCK_AUTH_DIR"); dir != "" {
		if !filepath.IsAbs(dir) {
			return nil, client.Failure("invalid_auth_dir", "XPC_STOCK_AUTH_DIR 必须是绝对路径", client.ExitUsage)
		}
		return client.FileSecrets{Dir: dir}, nil
	}
	return client.Keyring{}, nil
}

func (a *App) session() (*client.Session, error) {
	server, err := a.server()
	if err != nil {
		return nil, err
	}
	c, err := client.New(server, a.Timeout)
	if err != nil {
		return nil, err
	}
	secrets, err := a.secrets()
	if err != nil {
		return nil, err
	}
	dir, err := a.stateDir()
	if err != nil {
		return nil, err
	}
	return &client.Session{Client: c, Secrets: secrets, LockDir: dir, Now: a.Now}, nil
}

func New(a *App) *cobra.Command {
	if a.Out == nil {
		a.Out = os.Stdout
	}
	if a.Err == nil {
		a.Err = os.Stderr
	}
	client.Version = Version
	root := &cobra.Command{
		Use:           "xpc-stock",
		Short:         "新片场素材官方 CLI：检索素材、比价、加购、会员额度领取与下载已购原片",
		Version:       Version,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetOut(a.Out)
	root.SetErr(a.Err)
	root.CompletionOptions.DisableDefaultCmd = true

	timeout := a.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	root.PersistentFlags().StringVar(&a.Server, "server", a.Server, "服务根地址（默认 https://stock.xinpianchang.com；也可用 XPC_STOCK_SERVER）")
	root.PersistentFlags().Lookup("server").DefValue = ""
	root.PersistentFlags().DurationVar(&a.Timeout, "timeout", timeout, "单次请求超时")
	root.PersistentFlags().StringVar(&a.Output, "output", "json", "输出格式，只支持 json")
	root.PersistentFlags().StringVar(&a.StateDir, "state-dir", a.StateDir, "本机状态目录（锁文件、二维码）")
	root.PersistentFlags().Lookup("state-dir").DefValue = ""
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if a.Output != "json" {
			return client.Failure("invalid_flags", "--output 只支持 json", client.ExitUsage)
		}
		if a.Timeout <= 0 || a.Timeout > 5*time.Minute {
			return client.Failure("invalid_flags", "--timeout 必须在 0–5 分钟之间", client.ExitUsage)
		}
		return nil
	}

	root.AddCommand(authCommand(a))
	root.AddCommand(a.stockCommands()...)
	root.AddCommand(selfCommand(a))

	for _, group := range root.Commands() {
		if group.HasSubCommands() && group.RunE == nil {
			group.Args = func(cmd *cobra.Command, args []string) error {
				if len(args) > 0 {
					return client.Failure("invalid_argument", fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath()), client.ExitUsage)
				}
				return nil
			}
			group.RunE = func(cmd *cobra.Command, args []string) error { return cmd.Help() }
		}
	}
	return root
}

func Run(ctx context.Context, args []string, a *App) int {
	root := New(a)
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		var ce *client.Error
		if !errors.As(err, &ce) {
			msg := err.Error()
			if strings.Contains(msg, "unknown command") || strings.Contains(msg, "unknown flag") || strings.Contains(msg, "flag") || strings.Contains(msg, "argument") {
				err = client.Failure("invalid_argument", msg, client.ExitUsage)
			}
		}
		return a.emitError(err)
	}
	return 0
}

func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return client.Failure("invalid_argument", fmt.Sprintf("%s 不接受位置参数：%s", cmd.CommandPath(), strings.Join(args, " ")), client.ExitUsage)
	}
	return nil
}
