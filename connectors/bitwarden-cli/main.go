package main

import (
	"context"
	"fmt"
	"os"

	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/cmd"
	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/internal/rbw"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

var version = "dev"

func main() {
	sdk.SetDefaultLogger(nil)
	// rbw runs this program as its editor, through a link with a special name.
	if handled, err := rbw.RunEditor(os.Args); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if err := cmd.New(version).Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
