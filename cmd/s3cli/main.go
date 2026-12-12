package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"s3cli/internal/cli"
)

// version 可在构建时写入版本、构建时间和提交号。
var version = "1.2.3"

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, os.Kill)
	defer cancel()
	if err := cli.Execute(ctx, version); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
