package cmd

import (
	"context"

	cli "github.com/urfave/cli/v3"

	"github.com/trebi-ai/trebi-connectors/connectors/slack-cli/internal/config"
	"github.com/trebi-ai/trebi-connectors/connectors/slack-cli/internal/skill"
	"github.com/trebi-ai/trebi-connectors/sdk/skills"
)

var skillsMarks = skills.Marks{
	"serve":              {skills.Hidden},
	"skills":             {skills.Hidden},
	"auth import":        {skills.Standalone},
	"auth slk":           {skills.Standalone},
	"auth add":           {skills.Standalone},
	"auth use":           {skills.Standalone},
	"auth remove":        {skills.Standalone},
	"listen":             {skills.Standalone},
	"chat post-message":  {skills.Core},
	"conversations read": {skills.Core},
	"conversations list": {skills.Core},
	"reactions add":      {skills.Core},
	"files upload":       {skills.Core},
	"op history":         {skills.Core},
	"op search":          {skills.Core},
}

// NewSkill gives the skill of the program with root as its command tree. It
// leaves out the standalone parts in Trebi mode.
func NewSkill(root *cli.Command) *skills.Skill {
	return &skills.Skill{
		Bin:            "slack-cli",
		Version:        root.Version,
		Files:          skill.Files(),
		Root:           skillsTree(root),
		Marks:          skillsMarks,
		OmitStandalone: config.Trebi(),
	}
}

// SkillsCommand returns the `skills` command. It needs no login and no
// config.
func SkillsCommand() *cli.Command {
	return &cli.Command{
		Name:            "skills",
		Usage:           "Print the slack-cli skill and the command reference. It needs no login. Use --setup to write a pointer skill",
		ArgsUsage:       "[NAME | NAME/FILE | TOPIC | commands [PATH...] | --setup DIR | --export DIR]",
		SkipFlagParsing: true,
		HideHelp:        true,
		Action: func(ctx context.Context, c *cli.Command) error {
			return NewSkill(c.Root()).Run(c.Root().Writer, c.Args().Slice())
		},
	}
}

// skillsTree is the urfave/cli v3 converter of sdk/README.md.
func skillsTree(c *cli.Command) skills.Command {
	return skills.Command{
		Name: c.Name, Aliases: c.Aliases, Usage: c.Usage, ArgsUsage: c.ArgsUsage, Hidden: c.Hidden,
		Flags: skillsFlags(c.Flags), Commands: skillsCommands(c.Commands),
	}
}

func skillsCommands(cmds []*cli.Command) []skills.Command {
	var out []skills.Command
	for _, c := range cmds {
		if c.Name != "help" && c.Name != "completion" {
			out = append(out, skillsTree(c))
		}
	}
	return out
}

func skillsFlags(flags []cli.Flag) []skills.Flag {
	var out []skills.Flag
	for _, f := range flags {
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
