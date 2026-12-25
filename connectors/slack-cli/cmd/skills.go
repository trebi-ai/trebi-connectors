package cmd

import (
	"context"

	cli "github.com/urfave/cli/v3"

	"github.com/trebi-ai/trebi-connectors/connectors/slack-cli/internal/config"
	"github.com/trebi-ai/trebi-connectors/connectors/slack-cli/internal/skill"
	"github.com/trebi-ai/trebi-connectors/sdk/skills"
	"github.com/trebi-ai/trebi-connectors/sdk/skills/cliv3"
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
		Root:           cliv3.Tree(root),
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
