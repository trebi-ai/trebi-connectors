package skills

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// The markers of a block that is only for use outside Trebi. Each is alone on
// its line.
const (
	standaloneStart = "<!-- standalone -->"
	standaloneEnd   = "<!-- /standalone -->"
)

// maxSummary is the most names of the next level on a group line.
const maxSummary = 8

func splitLines(src []byte) []string {
	return strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
}

// splitFrontmatter gives the lines between the two "---" lines and the index
// of the first body line after the blank lines.
func splitFrontmatter(file string, lines []string) ([]string, int, error) {
	if len(lines) == 0 || lines[0] != "---" {
		return nil, 0, nil
	}
	i := 1
	for i < len(lines) && lines[i] != "---" {
		i++
	}
	if i == len(lines) {
		return nil, 0, fmt.Errorf("%s: the frontmatter is not closed", file)
	}
	meta := lines[1:i]
	i++
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	return meta, i, nil
}

// renderGuide removes the frontmatter and the standalone markers. With
// omitStandalone, it also removes the text between the markers.
func renderGuide(file string, src []byte, omitStandalone bool) (string, error) {
	lines := splitLines(src)
	_, i, err := splitFrontmatter(file, lines)
	if err != nil {
		return "", err
	}
	var out []string
	inBlock, skipBlank := false, false
	start := 0
	for ; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if skipBlank {
			skipBlank = false
			if trimmed == "" {
				continue
			}
		}
		switch {
		case trimmed == standaloneStart:
			if inBlock {
				return "", fmt.Errorf("%s line %d: %s is inside a standalone block", file, i+1, standaloneStart)
			}
			inBlock, start, skipBlank = true, i+1, true
			continue
		case trimmed == standaloneEnd:
			if !inBlock {
				return "", fmt.Errorf("%s line %d: %s has no start", file, i+1, standaloneEnd)
			}
			inBlock, skipBlank = false, true
			continue
		case strings.HasPrefix(trimmed, "<!-- standalone") || strings.HasPrefix(trimmed, "<!-- /standalone"):
			return "", fmt.Errorf("%s line %d: unknown marker %q", file, i+1, trimmed)
		}
		if inBlock && omitStandalone {
			continue
		}
		out = append(out, line)
	}
	if inBlock {
		return "", fmt.Errorf("%s line %d: %s has no end", file, start, standaloneStart)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n \t") + "\n", nil
}

var (
	linkRE   = regexp.MustCompile(`(!?)\[([^\]]*)\]\(([^()\s]+)(?:\s+"[^"]*")?\)`)
	schemeRE = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
)

type link struct {
	all, text, target string
	image             bool
}

// mapLinks puts the result of fn in place of each Markdown link that is not
// in a fenced code block or a code span.
func mapLinks(md string, fn func(link) string) string {
	lines := strings.Split(md, "\n")
	fence := ""
	for i, line := range lines {
		t := strings.TrimLeft(line, " \t")
		if fence != "" {
			if strings.HasPrefix(t, fence) && strings.TrimSpace(strings.TrimLeft(t, fence[:1])) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
			continue
		}
		lines[i] = mapLineLinks(line, fn)
	}
	return strings.Join(lines, "\n")
}

func mapLineLinks(line string, fn func(link) string) string {
	spans := codeSpans(line)
	var b strings.Builder
	last := 0
	for _, m := range linkRE.FindAllStringSubmatchIndex(line, -1) {
		if inSpans(spans, m[0]) {
			continue
		}
		b.WriteString(line[last:m[0]])
		b.WriteString(fn(link{
			all:    line[m[0]:m[1]],
			image:  m[3] > m[2],
			text:   line[m[4]:m[5]],
			target: line[m[6]:m[7]],
		}))
		last = m[1]
	}
	b.WriteString(line[last:])
	return b.String()
}

// codeSpans gives the byte ranges of the code spans in one line.
func codeSpans(line string) [][2]int {
	var out [][2]int
	for i := 0; i < len(line); {
		if line[i] != '`' {
			i++
			continue
		}
		n := runAt(line, i)
		end := -1
		for j := i + n; j < len(line); {
			if line[j] != '`' {
				j++
				continue
			}
			m := runAt(line, j)
			if m == n {
				end = j + m
				break
			}
			j += m
		}
		if end < 0 {
			i += n
			continue
		}
		out = append(out, [2]int{i, end})
		i = end
	}
	return out
}

func runAt(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '`' {
		n++
	}
	return n
}

func inSpans(spans [][2]int, pos int) bool {
	for _, s := range spans {
		if pos >= s[0] && pos < s[1] {
			return true
		}
	}
	return false
}

// relTarget resolves a relative link target against the folder of file. It
// gives false for an absolute URL, an absolute path, and a fragment alone.
func relTarget(file, target string) (string, bool) {
	if target == "" || target[0] == '#' || target[0] == '/' || schemeRE.MatchString(target) {
		return "", false
	}
	if i := strings.IndexAny(target, "#?"); i >= 0 {
		target = target[:i]
	}
	return path.Join(path.Dir(file), target), true
}

// rewriteLinks changes each relative link to a topic or to SKILL.md into the
// command that prints it, because the agent reads the output, not the files.
func rewriteLinks(md, file, bin, name string) string {
	return mapLinks(md, func(l link) string {
		p, ok := relTarget(file, l.target)
		if l.image || !ok {
			return l.all
		}
		cmd := ""
		switch {
		case p == "SKILL.md":
			cmd = bin + " skills " + name
		case path.Dir(p) == "references" && path.Ext(p) == ".md":
			cmd = bin + " skills " + strings.TrimSuffix(path.Base(p), ".md")
		default:
			return l.all
		}
		run := "run `" + cmd + "`"
		if l.text == "" {
			return run
		}
		return l.text + " (" + run + ")"
	})
}

func (s *Skill) renderIndex(l *loaded) (string, error) {
	_, desc, _, err := descriptionLines(l.guide)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s skills\n\n", s.Bin)
	fmt.Fprintf(&b, "Print one with `%s skills %s`. Print a sub-file with `%s skills %s/<FILE>`.\n\n", s.Bin, l.name, s.Bin, l.name)
	fmt.Fprintf(&b, "## %s (SKILL.md, %.1f KB)\n\n%s\n", l.name, float64(len(l.guide))/1024, desc)
	if topics := l.index(s.OmitStandalone); len(topics) > 0 {
		b.WriteString("\nSub-files:\n")
		for _, t := range topics {
			fmt.Fprintf(&b, "- `references/%s.md` (%.1f KB): %s\n", t.Name, float64(t.Size)/1024, t.Description)
		}
	}
	fmt.Fprintf(&b, "\nRun `%s skills commands` for the commands.\n", s.Bin)
	return b.String(), nil
}

func (s *Skill) renderTopic(t topicFile, name string) (string, error) {
	body, err := renderGuide(t.path, t.raw, s.OmitStandalone)
	if err != nil {
		return "", err
	}
	return rewriteLinks(body, t.path, s.Bin, name), nil
}

// renderLevel prints the visible children of a group, each with a summary of
// its next level.
func (s *Skill) renderLevel(n Node) string {
	var b strings.Builder
	s.writeHead(&b, n)
	b.WriteString("\n## Commands\n\n")
	kids := s.visible(n.Commands)
	for _, c := range kids {
		fmt.Fprintf(&b, "- `%s`", c.Name)
		if len(c.Aliases) > 0 {
			fmt.Fprintf(&b, " (%s)", strings.Join(c.Aliases, ", "))
		}
		if c.Usage != "" {
			b.WriteString(": " + c.Usage)
		}
		if next := s.visible(c.Commands); len(next) > 0 {
			var names []string
			for _, g := range next {
				names = append(names, g.Name)
			}
			if len(names) > maxSummary {
				names = append(names[:maxSummary], "…")
			}
			fmt.Fprintf(&b, " (%s)", strings.Join(names, ", "))
		}
		b.WriteString("\n")
	}
	heading := "Flags"
	if n.Path == "" {
		heading = "Global flags"
	}
	writeFlags(&b, heading, s.visibleFlags(n.Flags))
	fmt.Fprintf(&b, "\nRun `%s skills commands %s` for the next level.\n", s.Bin, joinPath(n.Path, "<command>"))
	return b.String()
}

// renderLeaf prints one command with its flags and the flags of its parents.
func (s *Skill) renderLeaf(n Node, up []Node) string {
	local := s.visibleFlags(n.Flags)
	seen := map[string]bool{}
	for _, f := range local {
		seen[f.Name] = true
	}
	var inherited []FlagNode
	for i := len(up) - 1; i >= 0; i-- {
		for _, f := range s.visibleFlags(up[i].Flags) {
			if !seen[f.Name] {
				seen[f.Name] = true
				inherited = append(inherited, f)
			}
		}
	}

	var b strings.Builder
	s.writeHead(&b, n)
	line := s.title(n)
	if len(local)+len(inherited) > 0 {
		line += " [flags]"
	}
	if n.ArgsUsage != "" {
		line += " " + n.ArgsUsage
	}
	fmt.Fprintf(&b, "\n```\n%s\n```\n", line)
	writeFlags(&b, "Flags", local)
	writeFlags(&b, "Inherited flags", inherited)
	return b.String()
}

func (s *Skill) writeHead(b *strings.Builder, n Node) {
	fmt.Fprintf(b, "# %s\n", s.title(n))
	if n.Usage != "" {
		fmt.Fprintf(b, "\n%s\n", n.Usage)
	}
	if len(n.Aliases) > 0 {
		fmt.Fprintf(b, "\nAliases: `%s`\n", strings.Join(n.Aliases, "`, `"))
	}
}

func writeFlags(b *strings.Builder, heading string, flags []FlagNode) {
	if len(flags) == 0 {
		return
	}
	fmt.Fprintf(b, "\n## %s\n\n", heading)
	for _, f := range flags {
		names := []string{"--" + f.Name}
		for _, a := range f.Aliases {
			if len(a) == 1 {
				names = append(names, "-"+a)
			} else {
				names = append(names, "--"+a)
			}
		}
		spec := strings.Join(names, ", ")
		if f.TakesValue {
			spec += " VALUE"
		}
		fmt.Fprintf(b, "- `%s`", spec)
		if f.Required {
			b.WriteString(" (required)")
		}
		if f.Usage != "" {
			b.WriteString(": " + f.Usage)
		}
		b.WriteString("\n")
	}
}
