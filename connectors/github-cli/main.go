package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/urfave/cli/v2"

	"github.com/trebi-ai/trebi-connectors/connectors/github-cli/cmd"
	"github.com/trebi-ai/trebi-connectors/connectors/github-cli/internal/client"
	"github.com/trebi-ai/trebi-connectors/connectors/github-cli/internal/config"
	"github.com/trebi-ai/trebi-connectors/connectors/github-cli/internal/ghshim"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

var version = "dev"

// clientID is the Trebi GitHub OAuth app of the device login. The release
// build sets it.
var clientID = ""

// init takes the module version when the build did not set one, as with
// go install.
func init() {
	if bi, ok := debug.ReadBuildInfo(); ok && version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		version = strings.TrimPrefix(bi.Main.Version, "v")
	}
}

func newApp() *cli.App {
	return &cli.App{
		Name:    "github-cli",
		Usage:   "GitHub tool for Trebi: login, repositories, events, webhooks, and operations",
		Version: version,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "token", Usage: "GitHub token (outside Trebi only; the default is GITHUB_TOKEN, GH_TOKEN, then the config file)"},
			&cli.BoolFlag{Name: "json", Aliases: []string{"j"}, Usage: "output as JSON"},
		},
		Before: func(c *cli.Context) error {
			if c.Args().First() == "skills" {
				return nil
			}
			resolve := config.Resolve
			if c.Args().First() == "serve" {
				resolve = config.ResolveStored
			}
			s, err := resolve(c.Context, c.String("token"))
			if err != nil {
				return err
			}
			c.App.Metadata["settings"] = s
			c.App.Metadata["client"] = client.New(s.Token)
			return nil
		},
		Commands: []*cli.Command{
			cmd.ReposCommand(),
			cmd.EventsCommand(),
			cmd.HooksCommand(),
			cmd.WhoamiCommand(),
			cmd.OpCommand(),
			cmd.ServeCommand(version, clientID),
			cmd.SkillsCommand(),
		},
		Metadata: map[string]any{},
	}
}

func main() {
	sdk.SetDefaultLogger(nil)
	args := os.Args
	switch filepath.Base(args[0]) {
	case "gh":
		// The gh of a run: the real gh with the token of the connection.
		os.Exit(ghshim.New().Run(context.Background(), args[1:]))
	case "github-op":
		// The operations of the Trebi manifest run as github-op <name>,
		// because an operation program must not also be a run command.
		args = append([]string{"github-cli", "op"}, args[1:]...)
	}
	if err := newApp().Run(args); err != nil {
		os.Exit(cmd.Report(os.Stderr, err))
	}
}
