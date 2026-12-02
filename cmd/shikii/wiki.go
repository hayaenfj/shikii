package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hayaenfj/shikii/internal/decide"
	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/store"
	"gopkg.in/yaml.v3"
)

// A wiki pattern page is "claim + conditions + evidence + retest procedure".
// The machine reads and writes the front matter (YAML between ---); the body belongs to people. Only people change the status (tentative / confirmed / rejected).
// `shikii wiki verify` runs the retest procedure (on which spec, which candidate beats which) with the current model and appends evidence to the front matter.
type claimPage struct {
	Claim     string            `yaml:"claim"`
	Status    string            `yaml:"status,omitempty"`
	AppliesTo map[string]string `yaml:"applies_to,omitempty"` // where it holds: type / models / lang, etc. (free text)
	Evidence  []claimEvidence   `yaml:"evidence,omitempty"`
	Retest    *claimRetest      `yaml:"retest,omitempty"`

	extra []*yaml.Node // front-matter fields the machine does not know (author: etc.), as key node, value node, ... Written back as the nodes that were read, so a value such as 1.10, 007 or a date keeps its text
}

type claimEvidence struct {
	Date    string `yaml:"date" json:"date"`
	Model   string `yaml:"model" json:"model"`
	Result  string `yaml:"result" json:"result"`
	Verdict string `yaml:"verdict" json:"verdict"` // supports | contradicts | inconclusive
	Run     string `yaml:"run,omitempty" json:"run,omitempty"`
}

// claimRetest is the retest procedure: the claim is supported if spec candidate better beats candidate than at top-1.
// A candidate name is a variant name in the spec, or "current".
type claimRetest struct {
	Spec   string `yaml:"spec"`
	Better string `yaml:"better"`
	Than   string `yaml:"than"`
}

// readClaimPage reads the front matter and body separately. Without front matter, an empty claim (no retest) and the whole body.
func readClaimPage(path string) (claimPage, string, error) {
	var pg claimPage
	b, err := os.ReadFile(path)
	if err != nil {
		return pg, "", err
	}
	s := string(b)
	if !strings.HasPrefix(s, "---\n") {
		return pg, s, nil
	}
	end := strings.Index(s[4:], "\n---\n")
	if end < 0 {
		return pg, s, nil
	}
	front := s[4 : 4+end]
	body := s[4+end+5:]
	if err := yaml.Unmarshal([]byte(front), &pg); err != nil {
		return pg, "", fmt.Errorf("%s: front matter: %w", path, err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(front), &doc); err == nil && doc.Kind == yaml.DocumentNode && len(doc.Content) == 1 && doc.Content[0].Kind == yaml.MappingNode {
		known := map[string]bool{"claim": true, "status": true, "applies_to": true, "evidence": true, "retest": true}
		pairs := doc.Content[0].Content
		budget := claimAliasBudget // one for the whole front matter: what the aliases expand to, not how large the page is
		for i := 0; i+1 < len(pairs); i += 2 {
			// an alias (as a value, or in the place of a key) is written as what it points to: the anchor may sit on a key the machine owns,
			// which is written without it. A key is judged by what it stands for, not by the name of its alias
			key := withoutAliases(pairs[i], &budget, false)
			if key == nil {
				return pg, "", fmt.Errorf("%s: front matter: the aliases of the front matter expand to more than %d nodes", path, claimAliasBudget)
			}
			if known[claimKeyName(key)] {
				continue
			}
			value := withoutAliases(pairs[i+1], &budget, false)
			if value == nil {
				return pg, "", fmt.Errorf("%s: front matter: the aliases of the front matter expand to more than %d nodes", path, claimAliasBudget)
			}
			// two keys that are the same once their aliases are written out (an anchored key and an alias of it) are one key to a reader, and the
			// later one wins; written twice, the page could not be read again
			for j := 0; j+1 < len(pg.extra); j += 2 {
				if k := pg.extra[j]; k.Kind == yaml.ScalarNode && key.Kind == yaml.ScalarNode && k.Value == key.Value {
					pg.extra = append(pg.extra[:j], pg.extra[j+2:]...)
					break
				}
			}
			pg.extra = append(pg.extra, key, value)
		}
	}
	return pg, body, nil
}

// claimKeyName is the text a reader takes a key to be: a key with a tag (!!binary Y2xhaW0= is claim) is read by what it decodes to, so it is
// the page's own key and not an unknown one that would be written as well.
func claimKeyName(key *yaml.Node) string {
	var name string
	if key.Kind == yaml.ScalarNode && key.Decode(&name) == nil {
		return name
	}
	return key.Value
}

// claimAliasBudget is how many nodes the aliases of a front matter may bring in, all together, when they are written out as what they point to.
const claimAliasBudget = 10000

// withoutAliases copies n with every alias replaced by a copy of the node it points to. Only the nodes that an alias brings in count against
// the budget (aliases of aliases grow exponentially); it returns nil when they pass it. inAlias is true below an alias.
func withoutAliases(n *yaml.Node, budget *int, inAlias bool) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.AliasNode {
		return withoutAliases(n.Alias, budget, true)
	}
	if inAlias {
		if *budget--; *budget < 0 {
			return nil
		}
	}
	c := *n
	c.Anchor = "" // nothing points at it any more (a second definition of the same anchor would be written)
	c.Content = nil
	for _, child := range n.Content {
		cc := withoutAliases(child, budget, inAlias)
		if cc == nil {
			return nil
		}
		c.Content = append(c.Content, cc)
	}
	return &c
}

// writeClaimPage rewrites the front matter and puts the body back as is.
func writeClaimPage(path string, pg claimPage, body string) error {
	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&pg); err != nil {
		return err
	}
	_ = enc.Close()
	if len(pg.extra) > 0 {
		var rest bytes.Buffer // its own encoder: a second Encode on enc would start another document ("---")
		restEnc := yaml.NewEncoder(&rest)
		restEnc.SetIndent(2)
		if err := restEnc.Encode(&yaml.Node{Kind: yaml.MappingNode, Content: pg.extra}); err != nil {
			return err
		}
		if err := restEnc.Close(); err != nil {
			return err
		}
		buf.Write(rest.Bytes())
	}
	buf.WriteString("---\n")
	buf.WriteString(body)
	// Atomically: even if cut off midway, no half-written page with broken front matter is left
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func cmdWiki(args []string) error {
	if len(args) == 0 || args[0] != "verify" {
		return cmdNotebook(args) // the lessons; with no operation, the forms of every operation
	}
	fs := flag.NewFlagSet("wiki verify", flag.ContinueOnError)
	var ef endpointFlags
	ef.bind(fs)
	storeDir := bindStore(fs)
	labeled := fs.String("labeled", "", "file of saved truths (default: the spec's eval.labeled)")
	paths, err := parseMixed(fs, args[1:])
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		paths, _ = store.GlobIn(filepath.Join(wikiDirOf(*storeDir), "patterns"), "*.md")
		sort.Strings(paths)
	}
	if len(paths) == 0 {
		return fmt.Errorf("no pattern pages under %s/patterns", wikiDirOf(*storeDir))
	}
	eps := ef.endpoints()
	st := store.Store{Dir: *storeDir}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	// the project root is the folder above the store (<root>/.shikii/wiki), as updateClaims reads it: retest.spec is relative to it, not to the process's folder
	root, err := filepath.Abs(filepath.Dir(filepath.Dir(wikiDirOf(*storeDir))))
	if err != nil {
		return err
	}
	var failed []error // a page that cannot be retested does not end the run: the pages after it are still verified, and the error names each
	for _, path := range paths {
		pg, body, err := readClaimPage(path)
		if err != nil {
			failed = append(failed, err)
			continue
		}
		if pg.Retest == nil {
			fmt.Fprintf(stdout, "%s: no retest (not a verifiable claim yet)\n", filepath.Base(path))
			continue
		}
		ev, err := runRetest(ctx, root, pg.Retest, *labeled, st, eps, ef.tainted)
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", path, err))
			continue
		}
		pg.Evidence = append(pg.Evidence, ev)
		if err := writeClaimPage(path, pg, body); err != nil {
			failed = append(failed, err)
			continue
		}
		fmt.Fprintf(stdout, "%s: %s\n  retest %s: %s better than %s on %s: %s → %s\n", filepath.Base(path), pg.Claim, pg.Retest.Spec, pg.Retest.Better, pg.Retest.Than, ev.Model, ev.Result, ev.Verdict)
		models := map[string]bool{}
		contra := 0
		for _, e := range pg.Evidence {
			switch e.Verdict {
			case "supports":
				models[e.Model] = true
			case "contradicts":
				contra++
			}
		}
		fmt.Fprintf(stdout, "  evidence: %d supporting model(s), %d contradicting run(s); status %s", len(models), contra, pg.Status)
		if len(models) >= 2 && pg.Status != "confirmed" && contra == 0 {
			fmt.Fprint(stdout, " → confirmable (2 independent models support it; a person changes the status)")
		}
		fmt.Fprintln(stdout)
	}
	return errors.Join(failed...)
}

// runRetest scores the 2 candidates on the saved truths and judges by pairwise wins and losses and a sign test.
func runRetest(ctx context.Context, root string, rt *claimRetest, labeled string, st store.Store, eps []decide.Endpoint, tainted bool) (claimEvidence, error) {
	specPath := rt.Spec
	if !filepath.IsAbs(specPath) {
		specPath = filepath.Join(root, specPath)
	}
	sp, err := spec.Load(specPath)
	if err != nil {
		return claimEvidence{}, err
	}
	if labeled == "" {
		labeled = sp.Eval.Labeled
	}
	bank, _, err := truthBank(sp, st, labeled)
	if err != nil {
		return claimEvidence{}, err
	}
	if len(bank) == 0 {
		return claimEvidence{}, errors.New("no truths to retest on (pass --labeled)")
	}
	pick := func(name string) (candidate, error) {
		if name == "current" {
			return candidate{"current", sp.WithoutContext()}, nil
		}
		for _, v := range sp.Variants {
			if v.Name == name {
				return candidate{name, sp.WithVariant(v).WithoutContext()}, nil
			}
		}
		return candidate{}, fmt.Errorf("retest: %q is not a variant of %s (nor \"current\")", name, rt.Spec)
	}
	a, err := pick(rt.Better)
	if err != nil {
		return claimEvidence{}, err
	}
	b, err := pick(rt.Than)
	if err != nil {
		return claimEvidence{}, err
	}
	sa, err := scoreCandidate(ctx, a, bank, eps, tainted)
	if err != nil {
		return claimEvidence{}, err
	}
	sb, err := scoreCandidate(ctx, b, bank, eps, tainted)
	if err != nil {
		return claimEvidence{}, err
	}
	wins, losses := 0, 0
	for i := range bank {
		if sa.correct[i] && !sb.correct[i] {
			wins++
		} else if !sa.correct[i] && sb.correct[i] {
			losses++
		}
	}
	p := signTestP(wins, losses)
	verdict := "inconclusive"
	switch {
	case sa.acc > sb.acc && p <= signTestAlpha:
		verdict = "supports"
	case sa.acc < sb.acc:
		verdict = "contradicts"
	}
	return claimEvidence{
		Date:    time.Now().Format("2006-01-02"),
		Model:   sb.model,
		Result:  fmt.Sprintf("%s %.3f vs %s %.3f (top-1 on %d truths, %d human; %d better / %d worse, p=%.3f)", rt.Better, sa.acc, rt.Than, sb.acc, len(bank), humanTruths(bank), wins, losses, p),
		Verdict: verdict,
	}, nil
}

// updateClaims grows the wiki from the scoring of a tune run (the model is not called again):
//  1. drafts a candidate that significantly beat current (pairwise wins and losses, one-sided sign test p ≤ 0.05) as a claim draft (wiki/patterns/drafts/<spec>-<candidate>.md, status draft).
//     If the same draft exists, evidence is appended. A person rewrites the draft into a general claim, moves it to patterns/ and sets the status
//  2. for existing claims with this spec as retest (patterns/*.md and drafts/*.md), if better and than are among this run's candidates, this run's scoring is appended as evidence
func updateClaims(wikiDir string, sp *spec.Spec, cands []candidate, scores []candScore, run string, human int) (drafted, updated int, err error) {
	byName := map[string]candScore{}
	for i, c := range cands {
		byName[c.name] = scores[i]
	}
	cur, ok := byName["current"]
	if !ok {
		return 0, 0, nil
	}
	specAbs, _ := filepath.Abs(sp.Path())
	specRel := sp.Path() // the path written in the draft is relative to the project root. In the basic layout, .shikii/decisions/<id>.yaml
	// the project root is the folder above the store (<root>/.shikii/wiki), not the process's folder: the MCP server runs a named project's tune
	// from another folder (Codex, 0.9.3), and must find the drafts a run from the project folder wrote (audit 0.9.3, second)
	base, err := filepath.Abs(filepath.Dir(filepath.Dir(wikiDir)))
	if err != nil {
		return 0, 0, err
	}
	if rel, err := filepath.Rel(base, specAbs); err == nil && !strings.HasPrefix(rel, "..") {
		specRel = rel
	}
	sameSpec := func(p string) bool {
		if !filepath.IsAbs(p) {
			p = filepath.Join(base, p)
		}
		return filepath.Clean(p) == specAbs
	}
	verdictOf := func(a, b candScore) (claimEvidence, string) {
		wins, losses := 0, 0
		for i := range a.correct {
			if i >= len(b.correct) {
				break
			}
			if a.correct[i] && !b.correct[i] {
				wins++
			} else if !a.correct[i] && b.correct[i] {
				losses++
			}
		}
		p := signTestP(wins, losses)
		v := "inconclusive"
		switch {
		case a.acc > b.acc && p <= signTestAlpha:
			v = "supports"
		case a.acc < b.acc:
			v = "contradicts"
		}
		return claimEvidence{Date: time.Now().Format("2006-01-02"), Model: b.model, Run: run, Verdict: v,
			Result: fmt.Sprintf("%s %.3f vs %s %.3f (top-1 on %d truths, %d human; %d better / %d worse, p=%.3f)", a.name, a.acc, b.name, b.acc, len(a.correct), human, wins, losses, p)}, v
	}
	// 2. append evidence to existing claims
	pages, _ := store.GlobIn(filepath.Join(wikiDir, "patterns"), "*.md")
	drafts, _ := store.GlobIn(filepath.Join(wikiDir, "patterns", "drafts"), "*.md")
	seen := map[string]bool{}
	for _, path := range append(pages, drafts...) {
		pg, body, err := readClaimPage(path)
		if err != nil || pg.Retest == nil || !sameSpec(pg.Retest.Spec) {
			continue
		}
		a, okA := byName[pg.Retest.Better]
		b, okB := byName[pg.Retest.Than]
		if !okA || !okB {
			continue
		}
		ev, _ := verdictOf(a, b)
		pg.Evidence = append(pg.Evidence, ev)
		if err := writeClaimPage(path, pg, body); err != nil {
			return drafted, updated, err
		}
		updated++
		seen[pg.Retest.Better+"\x00"+pg.Retest.Than] = true
	}
	// 1. draft candidates that won significantly (except those that already have a claim)
	for _, c := range cands {
		if c.name == "current" || seen[c.name+"\x00current"] {
			continue
		}
		ev, v := verdictOf(byName[c.name], cur)
		if v != "supports" {
			continue
		}
		path := filepath.Join(wikiDir, "patterns", "drafts", sp.ID+"-"+c.name+".md")
		pg := claimPage{
			Claim:     fmt.Sprintf("in %s, candidate %s is right more often than current (%s)", sp.ID, c.name, describeVariant(sp, c.sp)),
			Status:    "draft",
			AppliesTo: map[string]string{"type": string(sp.Type), "models": cur.model},
			Evidence:  []claimEvidence{ev},
			Retest:    &claimRetest{Spec: specRel, Better: c.name, Than: "current"},
		}
		body := fmt.Sprintf("# Draft: %s\n\nA claim the machine drafted from tune run %s. What a person does: work out where it holds (type, model family), generalize the claim, move it to `wiki/patterns/` and set the status to tentative. Delete it if it is not needed.\n\nThe candidate: %s\n", pg.Claim, run, describeVariant(sp, c.sp))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return drafted, updated, err
		}
		if err := writeClaimPage(path, pg, body); err != nil {
			return drafted, updated, err
		}
		drafted++
	}
	return drafted, updated, nil
}
