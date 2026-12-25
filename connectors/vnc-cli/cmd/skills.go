package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/trebi-ai/trebi-connectors/connectors/vnc-cli/internal/skill"
	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/skills"
	"github.com/trebi-ai/trebi-connectors/sdk/skills/cliv3"
)

var skillsMarks = skills.Marks{
	"serve":          {skills.Hidden},
	"skills":         {skills.Hidden},
	"session":        {skills.Standalone},
	"config":         {skills.Standalone},
	"--server":       {skills.Standalone},
	"--target":       {skills.Standalone},
	"--user":         {skills.Standalone},
	"--password-env": {skills.Standalone},
	"capture":        {skills.Core},
	"type":           {skills.Core},
	"key":            {skills.Core},
	"click":          {skills.Core},
	"move":           {skills.Core},
	"expect":         {skills.Core},
	"stable":         {skills.Core},
	"watch":          {skills.Core},
	"run":            {skills.Core},
}

// newSkill gives the skill of the program with root as its command tree. It
// leaves out the standalone parts in Trebi mode.
func newSkill(root *cli.Command) *skills.Skill {
	_, trebi := sdk.FromEnv()
	return &skills.Skill{
		Bin:            "vnc-cli",
		Version:        root.Version,
		Files:          skill.Files(),
		Root:           cliv3.Tree(root),
		Marks:          skillsMarks,
		OmitStandalone: trebi,
	}
}

// skillsCommand prints the skill. It needs no server and no config.
func (r *Runner) skillsCommand() *cli.Command {
	return &cli.Command{
		Name:            "skills",
		Usage:           "Print the vnc-cli skill and the command reference. It needs no server. Use --setup to write a pointer skill",
		ArgsUsage:       "[NAME | NAME/FILE | TOPIC | commands [PATH...] | --setup DIR | --export DIR]",
		SkipFlagParsing: true,
		HideHelp:        true,
		Action: func(ctx context.Context, c *cli.Command) error {
			return newSkill(c.Root()).Run(r.stdout, c.Args().Slice())
		},
	}
}
