package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/bloom-and-co/slack-watch/internal/app"
	"github.com/bloom-and-co/slack-watch/internal/settings"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	code := app.Run(ctx, app.Config{
		Args: os.Args[1:],
		LoadSettings: func() (settings.Values, error) {
			return settings.Load(settings.Options{})
		},
	})
	os.Exit(code)
}
