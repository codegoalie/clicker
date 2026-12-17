package main

import (
	"context"
	"fmt"
	"os"

	"github.com/codegoalie/clicker/internal/cli"
)

func main() {
	if err := cli.New().ExecuteContext(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
