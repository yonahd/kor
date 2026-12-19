package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/yonahd/kor/cmd/kor"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	kor.ExecuteContext(ctx)
}
