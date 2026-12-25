// Package cliv3 converts the command tree of urfave/cli v3 for sdk/skills.
package cliv3

import (
	cli "github.com/urfave/cli/v3"

	"github.com/trebi-ai/trebi-connectors/sdk/skills"
)

// Tree converts the command tree of c. It skips the commands help and
// completion, the flags help and version, and the hidden flags.
func Tree(c *cli.Command) skills.Command {
	return skills.Command{
		Name: c.Name, Aliases: c.Aliases, Usage: c.Usage, ArgsUsage: c.ArgsUsage, Hidden: c.Hidden,
		Flags: flags(c.Flags), Commands: commands(c.Commands),
	}
}

func commands(cmds []*cli.Command) []skills.Command {
	var out []skills.Command
	for _, c := range cmds {
		if c.Name != "help" && c.Name != "completion" {
			out = append(out, Tree(c))
		}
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
