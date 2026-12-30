// Command browser-cli runs a script on a page in the browser of this machine
// where the user is logged in.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/urfave/cli/v2"

	"github.com/trebi-ai/trebi-connectors/connectors/browser-cli/cmd"
	"github.com/trebi-ai/trebi-connectors/connectors/browser-cli/internal/browser"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

// exitLoginNeeded tells Trebi that a person must log in.
const exitLoginNeeded = 77

var version = "dev"

// init takes the module version when the build did not set one, as with
// go install.
func init() {
	if bi, ok := debug.ReadBuildInfo(); ok && version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		version = strings.TrimPrefix(bi.Main.Version, "v")
	}
}

func newApp() *cli.App {
	return &cli.App{
		Name:     "browser-cli",
		Usage:    "Run a script on a page in the browser where you are logged in",
		Version:  version,
		Commands: []*cli.Command{cmd.RunCommand(), cmd.SkillsCommand()},
	}
}

// run runs the program and returns its exit code.
func run(ctx context.Context, app *cli.App, args []string, stderr io.Writer) int {
	err := app.RunContext(ctx, args)
	var login *browser.LoginError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &login):
		fmt.Fprintln(stderr, login)
		return exitLoginNeeded
	}
	fmt.Fprintf(stderr, "error: %v\n", err)
	return 1
}

func main() {
	sdk.SetDefaultLogger(nil)
	os.Exit(run(context.Background(), newApp(), os.Args, os.Stderr))
}
