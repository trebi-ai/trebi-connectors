package cmd

import (
	"context"

	cli "github.com/urfave/cli/v3"

	"github.com/trebi-ai/trebi-connectors/connectors/plane-cli/internal/config"
	"github.com/trebi-ai/trebi-connectors/connectors/plane-cli/internal/skill"
	"github.com/trebi-ai/trebi-connectors/sdk/skills"
	"github.com/trebi-ai/trebi-connectors/sdk/skills/cliv3"
)

var skillsMarks = skills.Marks{
	"serve":                    {skills.Hidden},
	"skills":                   {skills.Hidden},
	"auth login":               {skills.Standalone},
	"auth logout":              {skills.Standalone},
	"auth workspace add":       {skills.Standalone},
	"auth workspace remove":    {skills.Standalone},
	"config":                   {skills.Standalone},
	"listen":                   {skills.Standalone},
	"--api-key":                {skills.Standalone},
	"--host":                   {skills.Standalone},
	"work-item list":           {skills.Core},
	"work-item get":            {skills.Core},
	"work-item create":         {skills.Core},
	"work-item update":         {skills.Core},
	"work-item search":         {skills.Core},
	"work-item comment list":   {skills.Core},
	"work-item comment create": {skills.Core},
	"project list":             {skills.Core},
	"state list":               {skills.Core},
	"label list":               {skills.Core},
	"cycle list":               {skills.Core},
	"cycle manage-work-items":  {skills.Core},
}

// NewSkill gives the skill of the program with root as its command tree. It
// leaves out the standalone parts in Trebi mode and in managed mode.
func NewSkill(root *cli.Command) *skills.Skill {
	return &skills.Skill{
		Bin:            "plane-cli",
		Version:        root.Version,
		Files:          skill.Files(),
		Root:           cliv3.Tree(root),
		Marks:          skillsMarks,
		OmitStandalone: config.Trebi() || config.Managed(),
	}
}

// SkillsCommand returns the `skills` command. It needs no API key, no host,
// and no config.
func SkillsCommand() *cli.Command {
	return &cli.Command{
		Name:            "skills",
		Usage:           "Print the plane-cli skill and the command reference. It needs no API key. Use --setup to write a pointer skill",
		ArgsUsage:       "[NAME | NAME/FILE | TOPIC | commands [PATH...] | --setup DIR | --export DIR]",
		SkipFlagParsing: true,
		HideHelp:        true,
		Action: func(ctx context.Context, c *cli.Command) error {
			return NewSkill(c.Root()).Run(c.Root().Writer, c.Args().Slice())
		},
	}
}
