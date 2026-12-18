package main

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/internal/config"
	"github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/internal/skill"
	"github.com/trebi-ai/trebi-connectors/sdk/skills"
)

var skillsMarks = skills.Marks{
	"serve":            {skills.Hidden},
	"skills":           {skills.Hidden},
	"auth":             {skills.Standalone},
	"sync":             {skills.Standalone},
	"listen":           {skills.Standalone},
	"doctor":           {skills.Standalone},
	"--store":          {skills.Standalone},
	"chats list":       {skills.Core},
	"messages list":    {skills.Core},
	"messages search":  {skills.Core},
	"messages context": {skills.Core},
	"send text":        {skills.Core},
	"send file":        {skills.Core},
	"groups list":      {skills.Core},
	"contacts search":  {skills.Core},
	"media download":   {skills.Core},
}

// newSkill gives the skill of the program with root as its command tree. It
// leaves out the standalone parts in Trebi mode.
func newSkill(root *cobra.Command) *skills.Skill {
	return &skills.Skill{
		Bin:            "whatsapp-cli",
		Version:        version,
		Files:          skill.Files(),
		Root:           skillsTree(root),
		Marks:          skillsMarks,
		OmitStandalone: config.Trebi(),
	}
}

// newSkillsCmd returns the `skills` command. It needs no login and no store.
func newSkillsCmd() *cobra.Command {
	return &cobra.Command{
		Use:                "skills [NAME | NAME/FILE | TOPIC | commands [PATH...] | --setup DIR | --export DIR]",
		Short:              "Print the skill and the command reference. Use --setup to write a pointer skill",
		DisableFlagParsing: true,
		// The root hook resolves the store; cobra runs only the nearest hook.
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
		RunE: func(cmd *cobra.Command, args []string) error {
			return newSkill(cmd.Root()).Run(cmd.OutOrStdout(), args)
		},
	}
}

// skillsTree is the cobra converter of sdk/README.md, with one change: it
// reads LocalFlags, so that the persistent flags of each group stay on the
// group (contacts alias, contacts tags, auth). The root thus gets its
// persistent flags too.
func skillsTree(c *cobra.Command) skills.Command {
	t := skills.Command{Name: c.Name(), Aliases: c.Aliases, Usage: c.Short, Hidden: c.Hidden}
	if _, args, ok := strings.Cut(c.Use, " "); ok {
		t.ArgsUsage = strings.TrimSpace(args)
	}
	t.Flags = skillsFlags(c.LocalFlags())
	for _, sub := range c.Commands() {
		if sub.Name() != "help" && sub.Name() != "completion" {
			t.Commands = append(t.Commands, skillsTree(sub))
		}
	}
	return t
}

func skillsFlags(fs *pflag.FlagSet) []skills.Flag {
	var out []skills.Flag
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" || f.Name == "version" {
			return
		}
		sf := skills.Flag{Name: f.Name, Usage: f.Usage, TakesValue: f.NoOptDefVal == ""}
		if f.Shorthand != "" {
			sf.Aliases = []string{f.Shorthand}
		}
		if req := f.Annotations[cobra.BashCompOneRequiredFlag]; len(req) > 0 && req[0] == "true" {
			sf.Required = true
		}
		out = append(out, sf)
	})
	return out
}
