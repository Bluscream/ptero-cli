package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"pterocli.local/ptero/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if e := cli.New(os.Stdin, os.Stdout, os.Stderr).ExecuteContext(ctx); e != nil {
		fmt.Fprintln(os.Stderr, "Error:", e)
		if errors.Is(e, context.Canceled) {
			os.Exit(130)
		}
		os.Exit(1)
	}
}
