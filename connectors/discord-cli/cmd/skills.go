package cmd

import (
	"github.com/urfave/cli/v2"

	"github.com/trebi-ai/trebi-connectors/connectors/discord-cli/internal/skill"
	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/skills"
	"github.com/trebi-ai/trebi-connectors/sdk/skills/cliv2"
)

var skillsMarks = skills.Marks{
	"serve":          {skills.Hidden},
	"skills":         {skills.Hidden},
	"auth set":       {skills.Standalone},
	"listen":         {skills.Standalone},
	"--token":        {skills.Standalone},
	"message send":   {skills.Core},
	"message list":   {skills.Core},
	"message reply":  {skills.Core},
	"message search": {skills.Core},
	"thread create":  {skills.Core},
	"thread send":    {skills.Core},
	"reaction add":   {skills.Core},
	"channel list":   {skills.Core},
	"server list":    {skills.Core},
}

// NewSkill gives the skill of the program with app as its command tree. It
// leaves out the standalone parts in Trebi mode.
func NewSkill(app *cli.App) *skills.Skill {
	_, trebi := sdk.FromEnv()
	return &skills.Skill{
		Bin:            "discord-cli",
		Version:        app.Version,
		Files:          skill.Files(),
		Root:           cliv2.Tree(app),
		Marks:          skillsMarks,
		OmitStandalone: trebi,
	}
}

// SkillsCommand returns the `skills` command. It needs no token and no config.
func SkillsCommand() *cli.Command {
	return &cli.Command{
		Name:            "skills",
		Usage:           "Print the discord-cli skill and the command reference. It needs no login. Use --setup to write a pointer skill",
		ArgsUsage:       "[NAME | NAME/FILE | TOPIC | commands [PATH...] | --setup DIR | --export DIR]",
		SkipFlagParsing: true,
		HideHelp:        true,
		Action: func(c *cli.Context) error {
			return NewSkill(c.App).Run(c.App.Writer, c.Args().Slice())
		},
	}
}
