// Package cmd is the command line of bitwarden-cli.
package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	cli "github.com/urfave/cli/v3"

	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/internal/config"
	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/internal/rbw"
	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/internal/serve"
	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/internal/skill"
	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/skills"
)

type app struct {
	version string
	rbw     *rbw.Client
	vault   *serve.Adapter
}

// New builds the root command.
func New(version string) *cli.Command {
	a := &app{version: version}
	return &cli.Command{
		Name:    "bitwarden-cli",
		Usage:   "Read and write the items of the Bitwarden vault that rbw has open",
		Version: version,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "profile", Usage: "The rbw profile to use (not in Trebi mode)"},
		},
		Before: a.before,
		Commands: []*cli.Command{
			{Name: "get", Usage: "Print the value of each REF (Folder/Item#field)", ArgsUsage: "REF...", Action: a.get},
			{
				Name: "list", Usage: "List the items as JSON. A page never holds a value",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "query", Usage: "Text in the item name"},
					&cli.StringFlag{Name: "folder", Usage: "A folder, with the folders below it"},
					&cli.IntFlag{Name: "limit", Value: 25, Usage: "Items in a page, at most 100"},
					&cli.StringFlag{Name: "cursor", Usage: "The next token of the last page"},
				},
				Action: a.list,
			},
			{
				Name: "set", Usage: "Make an item with a password", ArgsUsage: "NAME",
				Flags: append(valueFlags(), &cli.StringFlag{Name: "folder", Usage: "The folder of the item"},
					&cli.StringFlag{Name: "field", Value: "password", Usage: "The field to set"}),
				Action: a.set,
			},
			{Name: "update", Usage: "Change the password or the notes of an item", ArgsUsage: "REF", Flags: valueFlags(), Action: a.update},
			{Name: "delete", Usage: "Remove an item", ArgsUsage: "REF", Action: a.remove},
			{
				Name: "serve", Usage: "Serve the trebi-connector/1 protocol on stdin and stdout (for Trebi)",
				Flags:  []cli.Flag{&cli.BoolFlag{Name: "sandbox", Usage: "For the conformance check: use the fake rbw on PATH"}},
				Action: a.serve,
			},
			{
				Name: "skills", Usage: "Print the skill and the command reference. Use --setup to write a pointer skill", ArgsUsage: "[NAME | NAME/FILE | TOPIC | commands [PATH...] | --setup DIR | --export DIR]",
				SkipFlagParsing: true, HideHelp: true, Action: a.skills,
			},
		},
	}
}

func valueFlags() []cli.Flag {
	return []cli.Flag{&cli.StringFlag{Name: "from-file", Usage: "The file that holds the value, or - for stdin"}}
}

func (a *app) before(ctx context.Context, c *cli.Command) (context.Context, error) {
	if c.Args().First() == "skills" {
		return ctx, nil
	}
	st, err := config.Resolve(c.String("profile"), c.IsSet("profile"))
	if err != nil {
		return ctx, err
	}
	a.rbw = rbw.New(st.Profile, st.Trebi)
	a.vault = serve.New(a.rbw, a.version)
	return ctx, nil
}

// userError gives the text of a protocol error, with the next step for a
// locked vault.
func userError(err error) error {
	var se *sdk.Error
	if !errors.As(err, &se) {
		return err
	}
	if se.Code == sdk.CodeAuthRequired {
		return errors.New(se.Message + " Run rbw unlock.")
	}
	return errors.New(se.Message)
}

func (a *app) get(ctx context.Context, c *cli.Command) error {
	refs := c.Args().Slice()
	if len(refs) == 0 {
		return errors.New("give at least one REF")
	}
	res, err := a.vault.ResolveSecrets(ctx, sdk.SecretsResolveParams{Refs: refs})
	if err != nil {
		return userError(err)
	}
	if len(res.Missing) > 0 {
		return fmt.Errorf("no value for %s", strings.Join(res.Missing, ", "))
	}
	for _, ref := range refs {
		if _, err := fmt.Fprintln(c.Root().Writer, res.Values[ref]); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) list(ctx context.Context, c *cli.Command) error {
	page, err := a.vault.ListSecrets(ctx, sdk.SecretQuery{
		Query: c.String("query"), Folder: c.String("folder"), Cursor: c.String("cursor"), Limit: int(c.Int("limit")),
	})
	if err != nil {
		return userError(err)
	}
	if page.Items == nil {
		page.Items = []sdk.SecretItem{}
	}
	enc := json.NewEncoder(c.Root().Writer)
	enc.SetIndent("", "  ")
	return enc.Encode(page)
}

// readValue reads the value from a file or from stdin, and cuts one final
// line break.
func readValue(c *cli.Command) (string, error) {
	path := c.String("from-file")
	if path == "" {
		return "", errors.New("give --from-file FILE, or --from-file - for stdin")
	}
	var b []byte
	var err error
	if path == "-" {
		b, err = io.ReadAll(c.Root().Reader)
	} else {
		b, err = os.ReadFile(path)
	}
	if err != nil {
		return "", err
	}
	v := strings.TrimSuffix(string(b), "\n")
	return strings.TrimSuffix(v, "\r"), nil
}

func (a *app) set(ctx context.Context, c *cli.Command) error {
	if err := config.RefuseWrite(); err != nil {
		return err
	}
	if c.NArg() != 1 {
		return errors.New("give the NAME of the item")
	}
	v, err := readValue(c)
	if err != nil {
		return err
	}
	it, err := a.vault.SetSecret(ctx, sdk.SecretsSetParams{Folder: c.String("folder"), Name: c.Args().First(), Field: c.String("field"), Value: v})
	if err != nil {
		return userError(err)
	}
	_, err = fmt.Fprintln(c.Root().Writer, it.Ref)
	return err
}

func (a *app) update(ctx context.Context, c *cli.Command) error {
	if err := config.RefuseWrite(); err != nil {
		return err
	}
	if c.NArg() != 1 {
		return errors.New("give the REF of the item")
	}
	v, err := readValue(c)
	if err != nil {
		return err
	}
	if _, err := a.vault.UpdateSecret(ctx, sdk.SecretsUpdateParams{Ref: c.Args().First(), Value: v}); err != nil {
		return userError(err)
	}
	return nil
}

func (a *app) remove(ctx context.Context, c *cli.Command) error {
	if err := config.RefuseWrite(); err != nil {
		return err
	}
	if c.NArg() != 1 {
		return errors.New("give the REF of the item")
	}
	return userError(a.vault.DeleteSecret(ctx, sdk.SecretsDeleteParams{Ref: c.Args().First()}))
}

func (a *app) serve(ctx context.Context, _ *cli.Command) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	return sdk.Serve(ctx, a.vault, sdk.WithLoginHome())
}

var skillsMarks = skills.Marks{
	"serve":     {skills.Hidden},
	"skills":    {skills.Hidden},
	"--profile": {skills.Standalone},
	"get":       {skills.Core},
	"list":      {skills.Core},
	"set":       {skills.Core},
	"update":    {skills.Core},
	"delete":    {skills.Core},
}

// newSkill gives the skill of the program with root as its command tree.
func newSkill(root *cli.Command) *skills.Skill {
	return &skills.Skill{
		Bin:            "bitwarden-cli",
		Version:        root.Version,
		Files:          skill.Files(),
		Root:           skillsTree(root),
		Marks:          skillsMarks,
		OmitStandalone: config.Trebi(),
	}
}

func (a *app) skills(_ context.Context, c *cli.Command) error {
	return newSkill(c.Root()).Run(c.Root().Writer, c.Args().Slice())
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
