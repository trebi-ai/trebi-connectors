package cmd

import (
	"github.com/urfave/cli/v2"

	"github.com/trebi-ai/trebi-connectors/connectors/mailbox/internal/skill"
	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/skills"
	"github.com/trebi-ai/trebi-connectors/sdk/skills/cliv2"
)

var skillsMarks = skills.Marks{
	"serve":           {skills.Hidden},
	"skills":          {skills.Hidden},
	"watch":           {skills.Standalone},
	"op search":       {skills.Core},
	"op read":         {skills.Core},
	"op attachment":   {skills.Core},
	"op thread":       {skills.Core},
	"op draft":        {skills.Core},
	"op send":         {skills.Core},
	"op reply":        {skills.Core},
	"op reply_send":   {skills.Core},
	"op send_draft":   {skills.Core},
	"op draft_delete": {skills.Core},
	"op mark":         {skills.Core},
	"op label":        {skills.Core},
	"op archive":      {skills.Core},
	"op trash":        {skills.Core},
	"op folders":      {skills.Core},
}

// NewSkill gives the skill of the program with app as its command tree. It
// leaves out the standalone parts in Trebi mode.
func NewSkill(app *cli.App) *skills.Skill {
	_, trebi := sdk.FromEnv()
	return &skills.Skill{
		Bin:            "mailbox",
		Version:        app.Version,
		Files:          skill.Files(),
		Root:           cliv2.Tree(app),
		Marks:          skillsMarks,
		OmitStandalone: trebi,
	}
}

// SkillsCommand returns the `skills` command. It needs no account.
func SkillsCommand() *cli.Command {
	return &cli.Command{
		Name:            "skills",
		Usage:           "Print the mailbox skill and the command reference. It needs no account. Use --setup to write a pointer skill",
		ArgsUsage:       "[NAME | NAME/FILE | TOPIC | commands [PATH...] | --setup DIR | --export DIR]",
		SkipFlagParsing: true,
		HideHelp:        true,
		Action: func(c *cli.Context) error {
			return NewSkill(c.App).Run(c.App.Writer, c.Args().Slice())
		},
	}
}
