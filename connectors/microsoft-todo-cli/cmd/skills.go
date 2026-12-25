package cmd

import (
	"github.com/urfave/cli/v2"

	"github.com/trebi-ai/trebi-connectors/connectors/microsoft-todo-cli/internal/skill"
	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/skills"
	"github.com/trebi-ai/trebi-connectors/sdk/skills/cliv2"
)

var skillsMarks = skills.Marks{
	"serve":            {skills.Hidden},
	"skills":           {skills.Hidden},
	"auth login":       {skills.Standalone},
	"auth logout":      {skills.Standalone},
	"watch":            {skills.Standalone},
	"subscriptions":    {skills.Standalone},
	"--client-id":      {skills.Standalone},
	"--tenant":         {skills.Standalone},
	"lists list":       {skills.Core},
	"tasks list":       {skills.Core},
	"tasks get":        {skills.Core},
	"tasks create":     {skills.Core},
	"tasks update":     {skills.Core},
	"tasks complete":   {skills.Core},
	"checklist create": {skills.Core},
	"checklist check":  {skills.Core},
}

// NewSkill gives the skill of the program with app as its command tree. It
// leaves out the standalone parts in Trebi mode.
func NewSkill(app *cli.App) *skills.Skill {
	_, trebi := sdk.FromEnv()
	return &skills.Skill{
		Bin:            "microsoft-todo-cli",
		Version:        app.Version,
		Files:          skill.Files(),
		Root:           cliv2.Tree(app),
		Marks:          skillsMarks,
		OmitStandalone: trebi,
	}
}

// SkillsCommand returns the `skills` command. It needs no login.
func SkillsCommand() *cli.Command {
	return &cli.Command{
		Name:            "skills",
		Usage:           "Print the microsoft-todo-cli skill and the command reference. It needs no login. Use --setup to write a pointer skill",
		ArgsUsage:       "[NAME | NAME/FILE | TOPIC | commands [PATH...] | --setup DIR | --export DIR]",
		SkipFlagParsing: true,
		HideHelp:        true,
		Action: func(c *cli.Context) error {
			return NewSkill(c.App).Run(c.App.Writer, c.Args().Slice())
		},
	}
}
