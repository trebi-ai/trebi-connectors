// Package cmd is the command line of infisical-cli.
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

	"github.com/trebi-ai/trebi-connectors/connectors/infisical-cli/internal/config"
	"github.com/trebi-ai/trebi-connectors/connectors/infisical-cli/internal/infisical"
	"github.com/trebi-ai/trebi-connectors/connectors/infisical-cli/internal/serve"
	"github.com/trebi-ai/trebi-connectors/connectors/infisical-cli/internal/skill"
	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/skills"
	"github.com/trebi-ai/trebi-connectors/sdk/skills/cliv3"
)

type app struct {
	version string
	inf     *infisical.Client
	source  *serve.Adapter
}

// New builds the root command.
func New(version string) *cli.Command {
	a := &app{version: version}
	return &cli.Command{
		Name:    "infisical-cli",
		Usage:   "Read and write the secrets of Infisical projects",
		Version: version,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "profile", Usage: "The infisical login profile to use (not in Trebi mode)"},
			&cli.StringFlag{Name: "domain", Usage: "The Infisical server, for example https://eu.infisical.com (not in Trebi mode)"},
		},
		Before: a.before,
		Commands: []*cli.Command{
			{Name: "get", Usage: "Print the value of each REF (project/env/path/NAME)", ArgsUsage: "REF...", Action: a.get},
			{
				Name: "list", Usage: "List the secrets as JSON. A page never holds a value",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "query", Usage: "Text in the secret name"},
					&cli.StringFlag{Name: "folder", Usage: "A folder prefix: project, project/env, or project/env/path"},
					&cli.IntFlag{Name: "limit", Value: 25, Usage: "Items in a page, at most 100"},
					&cli.StringFlag{Name: "cursor", Usage: "The next token of the last page"},
				},
				Action: a.list,
			},
			{
				Name: "set", Usage: "Make a secret", ArgsUsage: "NAME",
				Flags:  append(valueFlags(), &cli.StringFlag{Name: "folder", Required: true, Usage: "The folder: project/env/path (_ is the root)"}),
				Action: a.set,
			},
			{Name: "update", Usage: "Change the value of a secret", ArgsUsage: "REF", Flags: valueFlags(), Action: a.update},
			{Name: "delete", Usage: "Remove a secret", ArgsUsage: "REF", Action: a.remove},
			{
				Name: "serve", Usage: "Serve the trebi-connector/1 protocol on stdin and stdout (for Trebi)",
				Flags:  []cli.Flag{&cli.BoolFlag{Name: "sandbox", Usage: "For the conformance check: use the fake infisical on PATH"}},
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
	st, err := config.Resolve(c.String("profile"), c.String("domain"), c.IsSet("profile"), c.IsSet("domain"))
	if err != nil {
		return ctx, err
	}
	a.inf = infisical.New(st.Profile, st.Domain, st.Trebi)
	a.source = serve.New(a.inf, a.version)
	return ctx, nil
}

// userError gives the text of a protocol error.
func userError(err error) error {
	var se *sdk.Error
	if errors.As(err, &se) {
		return errors.New(se.Message)
	}
	return err
}

func (a *app) get(ctx context.Context, c *cli.Command) error {
	refs := c.Args().Slice()
	if len(refs) == 0 {
		return errors.New("give at least one REF")
	}
	res, err := a.source.ResolveSecrets(ctx, sdk.SecretsResolveParams{Refs: refs})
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
	page, err := a.source.ListSecrets(ctx, sdk.SecretQuery{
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
		return errors.New("give the NAME of the secret")
	}
	v, err := readValue(c)
	if err != nil {
		return err
	}
	it, err := a.source.SetSecret(ctx, sdk.SecretsSetParams{Folder: c.String("folder"), Name: c.Args().First(), Value: v})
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
		return errors.New("give the REF of the secret")
	}
	v, err := readValue(c)
	if err != nil {
		return err
	}
	if _, err := a.source.UpdateSecret(ctx, sdk.SecretsUpdateParams{Ref: c.Args().First(), Value: v}); err != nil {
		return userError(err)
	}
	return nil
}

func (a *app) remove(ctx context.Context, c *cli.Command) error {
	if err := config.RefuseWrite(); err != nil {
		return err
	}
	if c.NArg() != 1 {
		return errors.New("give the REF of the secret")
	}
	return userError(a.source.DeleteSecret(ctx, sdk.SecretsDeleteParams{Ref: c.Args().First()}))
}

func (a *app) serve(ctx context.Context, _ *cli.Command) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	return sdk.Serve(ctx, a.source, sdk.WithLoginHome())
}

var skillsMarks = skills.Marks{
	"serve":     {skills.Hidden},
	"skills":    {skills.Hidden},
	"--profile": {skills.Standalone},
	"--domain":  {skills.Standalone},
	"get":       {skills.Core},
	"list":      {skills.Core},
	"set":       {skills.Core},
	"update":    {skills.Core},
	"delete":    {skills.Core},
}

// newSkill gives the skill of the program with root as its command tree.
func newSkill(root *cli.Command) *skills.Skill {
	return &skills.Skill{
		Bin:            "infisical-cli",
		Version:        root.Version,
		Files:          skill.Files(),
		Root:           cliv3.Tree(root),
		Marks:          skillsMarks,
		OmitStandalone: config.Trebi(),
	}
}

func (a *app) skills(_ context.Context, c *cli.Command) error {
	return newSkill(c.Root()).Run(c.Root().Writer, c.Args().Slice())
}
