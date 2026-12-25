// Package cliv2 converts the command tree of urfave/cli v2 for sdk/skills.
package cliv2

import (
	"github.com/urfave/cli/v2"

	"github.com/trebi-ai/trebi-connectors/sdk/skills"
)

// Tree converts the command tree of app. It skips the commands help and
// completion, the flags help and version, and the hidden flags.
func Tree(app *cli.App) skills.Command {
	return skills.Command{
		Name: app.Name, Usage: app.Usage, ArgsUsage: app.ArgsUsage,
		Flags: flags(app.Flags), Commands: commands(app.Commands),
	}
}

func commands(cmds []*cli.Command) []skills.Command {
	var out []skills.Command
	for _, c := range cmds {
		if c.Name == "help" || c.Name == "completion" {
			continue
		}
		out = append(out, skills.Command{
			Name: c.Name, Aliases: c.Aliases, Usage: c.Usage, ArgsUsage: c.ArgsUsage, Hidden: c.Hidden,
			Flags: flags(c.Flags), Commands: commands(c.Subcommands),
		})
	}
	return out
}

func flags(fs []cli.Flag) []skills.Flag {
	var out []skills.Flag
	for _, f := range fs {
		names := f.Names()
		if names[0] == "help" || names[0] == "version" {
			continue
		}
		if v, ok := f.(cli.VisibleFlag); ok && !v.IsVisible() {
			continue
		}
		sf := skills.Flag{Name: names[0], Aliases: names[1:]}
		if d, ok := f.(cli.DocGenerationFlag); ok {
			sf.Usage, sf.TakesValue = d.GetUsage(), d.TakesValue()
		}
		if r, ok := f.(cli.RequiredFlag); ok {
			sf.Required = r.IsRequired()
		}
		out = append(out, sf)
	}
	return out
}
