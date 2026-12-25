// Command gate compares a fresh eval with the newest release file on a base ref and fails when any metric is worse
// by more than its tolerance, or when the committed release file or the README section is stale.
//
// Usage: go run ./internal/eval/gate -head <fresh release file> [-base <file>] -tolerances evals/tolerances.yaml
// [-ref main] [-release evals/<version>.json] [-readme README.md -evals evals]
//
// Exit codes: 0 pass, 1 a regression or a stale file, 2 the command could not start.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/eval/quality"
)

const (
	exitOK       = 0
	exitFailed   = 1
	exitBadStart = 2

	epsilon       = 1e-9
	higherIsWorse = "unknown_share"
)

// Tolerances is evals/tolerances.yaml: how far a metric may fall before the gate fails. Families are matched on the
// last segment of the metric's path. Prefixes are matched on the first segment (ai_ranking) and win over families, so
// a group of metrics has a tolerance of its own without loosening the families it shares a last segment with.
type Tolerances struct {
	Default  float64            `yaml:"default"`
	Families map[string]float64 `yaml:"families"`
	Prefixes map[string]float64 `yaml:"prefixes"`
}

// Regression is one metric that is worse than on the base.
type Regression struct {
	Path      string
	Base, Now *float64 // Now is nil when the metric is gone
	Drop, Tol float64
}

type options struct {
	head, base, tolerances, ref, release, readme, evals string
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func loadTolerances(path string) (Tolerances, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- a flag of this developer tool
	if err != nil {
		return Tolerances{}, err
	}
	var t Tolerances
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil {
		return Tolerances{}, fmt.Errorf("%s: %w", path, err)
	}
	negative := func(v float64) bool { return v < 0 }
	if t.Default < 0 || slices.ContainsFunc(mapValues(t.Families), negative) ||
		slices.ContainsFunc(mapValues(t.Prefixes), negative) {
		return Tolerances{}, fmt.Errorf("%s: a tolerance cannot be negative", path)
	}
	return t, nil
}

func mapValues(m map[string]float64) []float64 {
	out := make([]float64, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func (t Tolerances) forPath(path string) float64 {
	if v, ok := t.Prefixes[path[:strings.Index(path+".", ".")]]; ok {
		return v
	}
	if v, ok := t.Families[path[strings.LastIndex(path, ".")+1:]]; ok {
		return v
	}
	return t.Default
}

// Compare lists every metric of base that is worse in head by more than its tolerance, sorted by path. A metric the
// base has no value for is skipped; one the base has and head lacks is a regression; one only head has is skipped.
func Compare(base, head quality.Metrics, tol Tolerances) (regressions []Regression, compared int) {
	paths := make([]string, 0, len(base))
	for p, v := range base {
		if v != nil {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	for _, p := range paths {
		compared++
		b, h, t := *base[p], head[p], tol.forPath(p)
		if h == nil {
			regressions = append(regressions, Regression{Path: p, Base: base[p], Tol: t})
			continue
		}
		drop := b - *h
		if strings.HasSuffix(p, "."+higherIsWorse) {
			drop = *h - b
		}
		if drop > t+epsilon {
			regressions = append(regressions, Regression{Path: p, Base: base[p], Now: h, Drop: drop, Tol: t})
		}
	}
	return regressions, compared
}

// Line is the failure line for one metric; ref is the base ref it was compared with.
func (r Regression) Line(ref string) string {
	now := "null"
	if r.Now != nil {
		now = fmt.Sprintf("%.4f", *r.Now)
	}
	return fmt.Sprintf("eval-gate: REGRESSION %s base(%s)=%.4f now=%s drop=%.4f tolerance=%.4f",
		r.Path, ref, *r.Base, now, r.Drop, r.Tol)
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var o options
	flags.StringVar(&o.head, "head", "", "the fresh release-encoded eval (required)")
	flags.StringVar(&o.base, "base", "", "the newest release file on the base ref; empty means no baseline")
	flags.StringVar(&o.tolerances, "tolerances", "evals/tolerances.yaml", "the tolerances file")
	flags.StringVar(&o.ref, "ref", "main", "the base ref, for messages")
	flags.StringVar(&o.release, "release", "", "the committed release file that must equal -head")
	flags.StringVar(&o.readme, "readme", "", "the README whose quality section must be up to date")
	flags.StringVar(&o.evals, "evals", "evals", "the folder with the release files, for -readme")
	if err := flags.Parse(args); err != nil || o.head == "" {
		if o.head == "" {
			_, _ = fmt.Fprintln(stderr, "eval-gate: -head is required")
		}
		return exitBadStart
	}
	failed, err := check(o, stdout)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "eval-gate:", err)
		return exitBadStart
	}
	if failed {
		return exitFailed
	}
	return exitOK
}

// check prints one line per problem and says whether there was any.
func check(o options, stdout io.Writer) (failed bool, err error) {
	tol, err := loadTolerances(o.tolerances)
	if err != nil {
		return false, err
	}
	headRaw, err := os.ReadFile(o.head) // #nosec G304 -- a flag of this developer tool
	if err != nil {
		return false, err
	}
	head, err := quality.Flatten(headRaw)
	if err != nil {
		return false, err
	}
	regressed, err := compareToBase(o, head, tol, stdout)
	if err != nil {
		return false, err
	}
	stale, err := checkFresh(o, headRaw, stdout)
	return regressed || stale, err
}

func compareToBase(o options, head quality.Metrics, tol Tolerances, stdout io.Writer) (bool, error) {
	if o.base == "" {
		_, _ = fmt.Fprintf(stdout, "eval-gate: no baseline on %s; nothing to compare\n", o.ref)
		return false, nil
	}
	raw, err := os.ReadFile(o.base) // #nosec G304 -- a flag of this developer tool
	if err != nil {
		return false, err
	}
	base, err := quality.Flatten(raw)
	if err != nil {
		return false, err
	}
	regressions, compared := Compare(base, head, tol)
	for _, r := range regressions {
		_, _ = fmt.Fprintln(stdout, r.Line(o.ref))
	}
	if len(regressions) == 0 {
		_, _ = fmt.Fprintf(stdout, "eval-gate: ok (%d metrics compared against %s)\n", compared, o.base)
		return false, nil
	}
	_, _ = fmt.Fprintf(
		stdout,
		"eval-gate: FAILED, %d of %d metrics are worse than on %s. To accept a deliberate drop, "+
			"raise the tolerance in evals/tolerances.yaml in the same PR.\n",
		len(regressions),
		compared,
		o.ref,
	)
	return true, nil
}

// checkFresh fails when the committed release file is not byte-for-byte what -head holds, or the README section is
// not what the release files generate. Both files come from the same code that writes them.
func checkFresh(o options, headRaw []byte, stdout io.Writer) (stale bool, err error) {
	if o.release != "" {
		committed, err := os.ReadFile(o.release) // #nosec G304 -- a flag of this developer tool
		if err != nil || !bytes.Equal(committed, headRaw) {
			_, _ = fmt.Fprintf(stdout, "eval-gate: STALE %s (run make eval)\n", o.release)
			stale = true
		}
	}
	if o.readme != "" {
		old, err := quality.Stale(o.readme, o.evals)
		if err != nil {
			return false, err
		}
		if old {
			_, _ = fmt.Fprintf(stdout, "eval-gate: STALE %s quality section (run make eval)\n", o.readme)
			stale = true
		}
	}
	return stale, nil
}
