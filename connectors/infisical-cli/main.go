package main

import (
	"context"
	"fmt"
	"os"

	"github.com/trebi-ai/trebi-connectors/connectors/infisical-cli/cmd"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

var version = "dev"

func main() {
	sdk.SetDefaultLogger(nil)
	if err := cmd.New(version).Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
