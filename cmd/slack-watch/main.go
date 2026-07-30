package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/bloom-and-co/slack-watch/internal/app"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	code := app.Run(ctx, app.Config{Args: os.Args[1:]})
	os.Exit(code)
}
