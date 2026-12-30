// Command xpc-stock 是新片场素材（stock.xinpianchang.com）官方命令行客户端入口。
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/xinpianchang/stock-cli/internal/commands"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	os.Exit(commands.Run(ctx, os.Args[1:], &commands.App{}))
}
