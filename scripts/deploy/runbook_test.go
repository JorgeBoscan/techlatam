package deploy_test

// Tests of infra/RUNBOOK.md: the name-only parameter check is run for real
// against a pretend `aws`, and the two dev orders are read as numbered steps.

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// fakeSSM answers only the one call the runbook may make: describe-parameters
// with a Name filter, asking for Parameters[].Name as text.
const fakeSSM = `#!/bin/bash
[ -z "$FAKE_FAIL" ] || { echo "AccessDenied" >&2; exit 254; }
[ "$1 $2" = "ssm describe-parameters" ] || { echo "fake aws: not on the list: $*" >&2; exit 2; }
shift 2
prefix=""; query=""; output=""
while [ $# -gt 0 ]; do
  case "$1" in
    --parameter-filters)
      case "$2" in
        Key=Name,Option=BeginsWith,Values=*) prefix="${2#*Values=}" ;;
        *) echo "fake aws: filter not on the list: $2" >&2; exit 2 ;;
      esac; shift 2 ;;
    --query) query="$2"; shift 2 ;;
    --output) output="$2"; shift 2 ;;
    *) echo "fake aws: flag not on the list: $1" >&2; exit 2 ;;
  esac
done
[ "$query" = 'Parameters[].Name' ] || { echo "fake aws: --query must be Parameters[].Name, got $query" >&2; exit 2; }
[ "$output" = text ] || { echo "fake aws: --output must be text" >&2; exit 2; }
out=""
while IFS= read -r name; do
  case "$name" in "$prefix"*) out="$out${out:+	}$name" ;; esac
done <<EOF
$FAKE_NAMES
EOF
printf '%s\n' "$out"
[ -z "$FAKE_FAIL_AFTER" ] || { echo "ThrottlingException" >&2; exit 254; }
`

var (
	workflowVarRe = regexp.MustCompile(`vars\.([A-Z][A-Z0-9_]*)`)
	headingRe     = regexp.MustCompile(`(?m)^### (\d+)\. `)
	secretRe      = regexp.MustCompile(`get-parameters?(-by-path)?\b|--with-decryption|get-secret-value`)
)

// secretVarRe names every variable of the restore section that holds an address or a key.
var secretVarRe = regexp.MustCompile(
	`\$\{?(NEON_API_KEY|CREATED|OLD_URL|NEW_URL|RESTORE_[A-Z_]+|DATABASE_URL[A-Z_]*)\b`,
)

var sixNames = []string{
	"neon_api_key",
	"database_url",
	"openrouter_api_key",
	"database_url_direct",
	"google/client-id",
	"google/client-secret",
}

// ---- the two dev orders, read as numbered steps.

var itemRe = regexp.MustCompile(`^(\d+)\. \*\*([^*]+)\*\*(.*)$`)

var devVars = []string{
	"DEV_DEPLOY_ROLE_ARN", "DEV_API_FUNCTION_NAME", "DEV_MCP_FUNCTION_NAME", "DEV_INGEST_FUNCTION_NAME",
	"DEV_SITE_BUCKET_NAME", "DEV_DISTRIBUTION_ID", "DEV_API_HOSTNAME", "DEV_COGNITO_DOMAIN", "DEV_COGNITO_CLIENT_ID",
}

// shellRun is one way a person might run a pasted block.
type shellRun struct {
	name string
	// run runs the block; ok is false when the shell is not installed.
	run func(t testing.TB, block, bin string, env map[string]string) (result, bool)
}

type runbook struct {
	text     string
	sections map[int]string
}

func readRunbook(t testing.TB) runbook {
	t.Helper()
	rb := runbook{text: readRepoFile(t, "infra/RUNBOOK.md"), sections: map[int]string{}}
	locs := headingRe.FindAllStringSubmatchIndex(rb.text, -1)
	for i, loc := range locs {
		n, _ := strconv.Atoi(rb.text[loc[2]:loc[3]])
		end := len(rb.text)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		if h := strings.Index(rb.text[loc[0]:end], "\n---\n"); h >= 0 {
			end = loc[0] + h
		}
		rb.sections[n] = rb.text[loc[0]:end]
	}
	return rb
}

// fencedBlocks returns the contents of the ``` blocks of a section, in order.
func fencedBlocks(section string) []string {
	var blocks []string
	var cur []string
	in := false
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			if in {
				blocks = append(blocks, strings.Join(cur, "\n"))
				cur = nil
			}
			in = !in
			continue
		}
		if in {
			cur = append(cur, line)
		}
	}
	return blocks
}

func envNames(env string, skip string) string {
	var names []string
	for _, n := range sixNames {
		if n != skip {
			names = append(names, "/techlatam/"+env+"/"+n)
		}
	}
	return strings.Join(names, "\n")
}

// shells: bash; zsh running the block as a script; and zsh reading the block
// from its input as an interactive shell does when it is pasted, where a
// comment after a command is not a comment. zsh is skipped where it is absent.
func shells() []shellRun {
	zsh, _ := exec.LookPath("zsh")
	paste := func(t testing.TB, block, bin string, env map[string]string) (result, bool) {
		if zsh == "" {
			return result{}, false
		}
		env["TERM"] = "dumb"
		return runCmd(t, zsh, block+"\n", bin, env, "-f", "-i"), true
	}
	script := func(t testing.TB, block, bin string, env map[string]string) (result, bool) {
		if zsh == "" {
			return result{}, false
		}
		return runCmd(t, zsh, "", bin, env, "-f", "-c", block), true
	}
	return []shellRun{
		{"bash", func(t testing.TB, block, bin string, env map[string]string) (result, bool) {
			return runCmd(t, "/bin/bash", "", bin, env, "-c", block), true
		}},
		{"zsh script", script},
		{"zsh pasted", paste},
	}
}

// runNameCheck runs the block with the names the pretend aws knows. failure is
// "" (the call works), "FAKE_FAIL" (it fails at once) or "FAKE_FAIL_AFTER" (it
// prints the names and then fails).
func runNameCheck(t testing.TB, sh shellRun, block, names, failure string) result {
	t.Helper()
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "aws"), fakeSSM, 0o700)
	env := map[string]string{"FAKE_NAMES": names}
	if failure != "" {
		env[failure] = "1"
	}
	r, ok := sh.run(t, block, bin, env)
	if !ok {
		t.Skip(sh.name + " is not installed")
	}
	return r
}

// nameCheckBlock is the one fenced block of a step that lists parameter names.
func nameCheckBlock(t testing.TB, rb runbook, step int) (string, int) {
	t.Helper()
	blocks := fencedBlocks(rb.sections[step])
	found, at := "", -1
	for i, b := range blocks {
		if strings.Contains(b, "describe-parameters") {
			if found != "" {
				t.Fatalf("step %d has two name checks", step)
			}
			found, at = b, i
		}
	}
	if found == "" {
		t.Fatalf("step %d has no describe-parameters check", step)
	}
	return found, at
}

func TestRunbookNameCheckReportsExactlyTheMissingNames(t *testing.T) {
	t.Parallel()
	rb := readRunbook(t)
	for _, c := range []struct {
		step int
		env  string
		// other is the environment whose names must not hide a missing one.
		other string
	}{{3, "dev", "prod"}, {7, "dev", "prod"}, {9, "prod", "dev"}} {
		block, _ := nameCheckBlock(t, rb, c.step)
		if c.step == 3 {
			// Step 3 is for either environment: its first line says which.
			if !regexp.MustCompile(`(?m)^env=dev$`).MatchString(block) {
				t.Errorf("step 3's check should start with a bare env=dev line (change it to prod for the other)")
			}
		}
		for _, sh := range shells() {
			runNameCheckCases(t, sh, c.step, c.env, c.other, block)
		}
	}
}

func runNameCheckCases(t *testing.T, sh shellRun, step int, env, other, block string) {
	prefix := fmt.Sprintf("%s step %d ", sh.name, step)
	t.Run(prefix+"all present", func(t *testing.T) {
		t.Parallel()
		r := runNameCheck(t, sh, block, envNames(env, "")+"\n"+envNames(other, ""), "")
		if strings.Contains(r.Out+r.Err, "MISSING") || !strings.Contains(r.Out, "all six names are present") {
			t.Errorf("a full set was reported wrongly:\n%s%s", r.Out, r.Err)
		}
	})
	for _, gone := range sixNames {
		t.Run(prefix+"without "+gone, func(t *testing.T) {
			t.Parallel()
			// The other environment has everything, so only a check that
			// looks at its own environment can see the gap.
			r := runNameCheck(t, sh, block, envNames(env, gone)+"\n"+envNames(other, ""), "")
			missing := regexp.MustCompile(`MISSING (\S+)`).FindAllStringSubmatch(r.Out+r.Err, -1)
			want := "/techlatam/" + env + "/" + gone
			if len(missing) != 1 || missing[0][1] != want {
				t.Errorf("want only %s reported missing, got %v\n%s%s", want, missing, r.Out, r.Err)
			}
			if strings.Contains(r.Out, "all six names are present") {
				t.Error("said all six are present")
			}
		})
	}
	t.Run(prefix+"empty answer", func(t *testing.T) {
		t.Parallel()
		r := runNameCheck(t, sh, block, "", "")
		if got := len(regexp.MustCompile(`MISSING`).FindAllString(r.Out+r.Err, -1)); got != 6 {
			t.Errorf("want all six reported missing, got %d\n%s%s", got, r.Out, r.Err)
		}
	})
	// A call that fails, even after it printed every name, is not a pass: the
	// block says so, reports all six as missing, and never says all are present.
	for _, failure := range []string{"FAKE_FAIL", "FAKE_FAIL_AFTER"} {
		t.Run(prefix+"aws fails ("+failure+")", func(t *testing.T) {
			t.Parallel()
			r := runNameCheck(t, sh, block, envNames(env, "")+"\n"+envNames(other, ""), failure)
			out := r.Out + r.Err
			if strings.Contains(r.Out, "all six names are present") {
				t.Errorf("a failed aws call was reported as all present:\n%s", out)
			}
			if !strings.Contains(out, "the aws call failed") {
				t.Errorf("a failed aws call was not reported:\n%s", out)
			}
			if got := len(regexp.MustCompile(`MISSING`).FindAllString(out, -1)); got != 6 {
				t.Errorf("want all six reported missing after a failed call, got %d\n%s", got, out)
			}
		})
	}
}

// TestRunbookCommandsHaveNoTrailingComment: pasted into an interactive zsh, a
// "# comment" after a command is not a comment, so the command breaks.
func TestRunbookCommandsHaveNoTrailingComment(t *testing.T) {
	quoted := regexp.MustCompile(`"[^"]*"|'[^']*'`)
	for step, section := range readRunbook(t).sections {
		for _, b := range fencedBlocks(section) {
			for _, line := range strings.Split(b, "\n") {
				code := quoted.ReplaceAllString(line, "")
				if strings.HasPrefix(strings.TrimSpace(code), "#") {
					continue
				}
				if regexp.MustCompile(`\s#`).MatchString(code) {
					t.Errorf("step %d: a comment after a command, which breaks pasting in zsh: %q", step, line)
				}
			}
		}
	}
}

func TestRunbookNameCheckComesBeforeTheApply(t *testing.T) {
	rb := readRunbook(t)
	// Step 7 has the apply in a code block of its own.
	blocks := fencedBlocks(rb.sections[7])
	check, apply := -1, -1
	for i, b := range blocks {
		if strings.Contains(b, "describe-parameters") && check < 0 {
			check = i
		}
		if strings.Contains(b, "terraform apply") && apply < 0 {
			apply = i
		}
	}
	if check < 0 || apply < 0 || check >= apply {
		t.Errorf("step 7: the name check (block %d) must come before the apply (block %d)", check, apply)
	}
	// Step 9 sends you to step 7's command shape, after its own name check.
	nine := rb.sections[9]
	at, shape := strings.Index(nine, "describe-parameters"), strings.Index(nine, "command shape as step 7")
	if at < 0 || shape < 0 || at > shape {
		t.Errorf("step 9: the name check (at %d) must come before the apply instruction (at %d)", at, shape)
	}
	for _, b := range fencedBlocks(nine) {
		if strings.Contains(b, "terraform apply") && strings.Index(nine, b) < at {
			t.Error("step 9 has an apply before its name check")
		}
	}
}

func TestRunbookNeverReadsOrDecryptsAValue(t *testing.T) {
	rb := readRunbook(t)
	if m := secretRe.FindString(rb.text); m != "" {
		t.Errorf("the runbook mentions %q, which reads or decrypts a value", m)
	}
	for _, m := range regexp.MustCompile(`gh variable \w+[^\n]*`).FindAllString(rb.text, -1) {
		if m != "gh variable list --json name" && !strings.HasPrefix(m, "gh variable list --json name") {
			t.Errorf("gh variable used as %q; only `gh variable list --json name` (names, no values) is allowed", m)
		}
	}
	for step, section := range rb.sections {
		for _, b := range fencedBlocks(section) {
			if strings.Contains(b, "s3 sync") && strings.Contains(b, "--delete") && !strings.Contains(b, "--dryrun") {
				t.Errorf("step %d has a delete sync without --dryrun: %q", step, b)
			}
		}
	}
	if !strings.Contains(rb.sections[11], "--dryrun") {
		t.Error("step 11 does not tell the maintainer to check the real tool's excludes with --dryrun")
	}
}

// orderedList reads the numbered items that follow the paragraph starting with
// heading, up to the first line that is neither an item nor its continuation.
func orderedList(t testing.TB, section, heading string) (labels, texts []string) {
	t.Helper()
	lines := strings.Split(section, "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, heading) {
			start = i + 1
			break
		}
	}
	if start < 0 {
		t.Fatalf("no paragraph starting %q", heading)
	}
	// The heading paragraph may wrap; the list starts after its blank line.
	for ; start < len(lines) && strings.TrimSpace(lines[start]) != ""; start++ {
	}
	for ; start < len(lines) && strings.TrimSpace(lines[start]) == ""; start++ {
	}
	want := 1
	for i := start; i < len(lines); i++ {
		m := itemRe.FindStringSubmatch(lines[i])
		switch {
		case m != nil:
			if n, _ := strconv.Atoi(m[1]); n != want {
				t.Fatalf("%s: item numbered %s, want %d", heading, m[1], want)
			}
			want++
			labels = append(labels, strings.TrimSuffix(strings.TrimSpace(m[2]), "."))
			texts = append(texts, m[3])
		case strings.HasPrefix(lines[i], "   ") && len(texts) > 0:
			texts[len(texts)-1] += " " + strings.TrimSpace(lines[i])
		case strings.TrimSpace(lines[i]) == "" && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "   "):
		default:
			return labels, texts
		}
	}
	return labels, texts
}

func indexOfItem(labels []string, want string) int {
	for i, l := range labels {
		if l == want {
			return i
		}
	}
	return -1
}

func TestRunbookFirstRolloutOrder(t *testing.T) {
	section := readRunbook(t).sections[11]
	labels, texts := orderedList(t, section, "**First rollout")
	want := []string{"Check", "Merge", "Name check", "Apply", "Set variables", "Re-run all jobs", "Page check"}
	if strings.Join(labels, "|") != strings.Join(want, "|") {
		t.Fatalf("first rollout steps = %q, want %q", labels, want)
	}
	for label, needles := range map[string][]string{
		"Check":           {"DEV_DEPLOY_ROLE_ARN", "gh variable list --json name"},
		"Merge":           {"skip"},
		"Name check":      {"step 3"},
		"Apply":           {"plan", "newest", "main"},
		"Set variables":   {"DEV_API_HOSTNAME", "api.<public_hostname>", "last"},
		"Re-run all jobs": {"Re-run all jobs", "newest", "preflight"},
		"Page check":      {"/en/faq", "content type"},
	} {
		text := texts[indexOfItem(labels, label)]
		for _, n := range needles {
			if !strings.Contains(text, n) {
				t.Errorf("step %q does not say %q: %s", label, n, text)
			}
		}
	}
	vars := texts[indexOfItem(labels, "Set variables")]
	for _, v := range devVars {
		if !strings.Contains(vars, v) {
			t.Errorf("Set variables does not name %s", v)
		}
	}
	last := strings.LastIndex(vars, "DEV_DEPLOY_ROLE_ARN")
	for _, v := range devVars[1:] {
		if i := strings.LastIndex(vars, v); i > last {
			t.Errorf("%s comes after DEV_DEPLOY_ROLE_ARN, which must be set last", v)
		}
	}
	if strings.Contains(vars, "https://api") {
		t.Error("DEV_API_HOSTNAME must have no scheme")
	}
}

func TestRunbookLaterChangesOrder(t *testing.T) {
	section := readRunbook(t).sections[11]
	labels, texts := orderedList(t, section, "**Later changes")
	want := []string{"Name check", "Apply", "Confirm variables", "Merge", "Page check"}
	if strings.Join(labels, "|") != strings.Join(want, "|") {
		t.Fatalf("later-changes steps = %q, want %q", labels, want)
	}
	apply := texts[indexOfItem(labels, "Apply")]
	for _, n := range []string{"plan", "commit to be merged", "before merging"} {
		if !strings.Contains(apply, n) {
			t.Errorf("Apply does not say %q: %s", n, apply)
		}
	}
	confirm := texts[indexOfItem(labels, "Confirm variables")]
	for _, v := range devVars {
		if !strings.Contains(confirm, v) {
			t.Errorf("Confirm variables does not name %s", v)
		}
	}
	for _, n := range []string{"check can fail", "re-run the failed job", "newest", "whenever its settings change"} {
		if !strings.Contains(section, n) {
			t.Errorf("step 11 does not say %q about merging first", n)
		}
	}
}

// TestRunbookNamesEveryVariableTheWorkflowsRead: the variable names are taken
// from the deploy workflows themselves, so a new `vars.X` there that the
// runbook does not name fails here. Step 5 lists them all; the sign-in
// settings of each environment are also set at the step that applies it.
func TestRunbookNamesEveryVariableTheWorkflowsRead(t *testing.T) {
	rb := readRunbook(t)
	files, err := filepath.Glob(filepath.Join(repoRoot(t), ".github/workflows/deploy-*.yml"))
	if err != nil || len(files) != 2 {
		t.Fatalf("want the two deploy workflows, got %v (%v)", files, err)
	}
	seen := map[string]bool{}
	for _, f := range files {
		text := readRepoFile(t, ".github/workflows/"+filepath.Base(f))
		for _, m := range workflowVarRe.FindAllStringSubmatch(text, -1) {
			seen[m[1]] = true
		}
	}
	for _, must := range []string{
		"DEV_COGNITO_DOMAIN", "PROD_COGNITO_DOMAIN", "DEV_COGNITO_CLIENT_ID", "PROD_COGNITO_CLIENT_ID",
	} {
		if !seen[must] {
			t.Errorf("the deploy workflows no longer read %s: the scan or the workflow changed", must)
		}
	}
	// Step 5 lists the DEV_ names and says the PROD_ ones are the same names with that prefix.
	for name := range seen {
		listed := "DEV_" + strings.TrimPrefix(name, "PROD_")
		if strings.HasPrefix(name, "DEV_") {
			listed = name
		}
		if !strings.Contains(rb.sections[5], "`"+listed+"`") {
			t.Errorf("step 5 does not list the repository variable %s", name)
		}
	}
	if !strings.Contains(strings.Join(strings.Fields(rb.sections[5]), " "), "same nine names with a `PROD_` prefix") {
		t.Error("step 5 does not say the PROD_ variables are the same names with a PROD_ prefix")
	}
	for _, v := range []string{"DEV_COGNITO_DOMAIN", "DEV_COGNITO_CLIENT_ID"} {
		if !strings.Contains(rb.sections[11], v) {
			t.Errorf("step 11 does not set %s", v)
		}
	}
	for _, v := range []string{"PROD_COGNITO_DOMAIN", "PROD_COGNITO_CLIENT_ID"} {
		if !strings.Contains(rb.sections[9], v) {
			t.Errorf("step 9 does not record %s", v)
		}
	}
	for _, n := range []string{"hosted_domain", "app_client_id", "not secrets"} {
		if !strings.Contains(rb.sections[5], n) {
			t.Errorf("step 5 does not say %q about the sign-in variables", n)
		}
	}
}

// TestRunbookSignInOrder: apply, then variables, then merge, then the smoke check.
func TestRunbookSignInOrder(t *testing.T) {
	section := strings.Join(strings.Fields(readRunbook(t).sections[11]), " ")
	at := strings.Index(section, "**Sign-in settings: the order that must not be reversed.**")
	if at < 0 {
		t.Fatal("step 11 has no sign-in order paragraph")
	}
	order := section[at:]
	apply := strings.Index(order, "(1) `terraform apply`")
	vars := strings.Index(order, "(2) set the two `DEV_COGNITO_*`")
	merge := strings.Index(order, "(3) merge to `main`")
	check := strings.Index(order, "(4) run `scripts/deploy/check-sign-in.sh")
	if apply < 0 || vars < apply || merge < vars || check < merge {
		t.Errorf("sign-in order is wrong: apply %d, variables %d, merge %d, check %d", apply, vars, merge, check)
	}
	for _, n := range []string{
		"**before** merging", "If you merge first", "browser blocks",
		"network tab", "`Authorization` header", "`GET /v1/me`", "must be the ID token",
		"not an access token and not the stored refresh token", "`SIGN_IN_ID_TOKEN`", "hidden prompt",
		"never as an argument",
	} {
		if !strings.Contains(order, n) {
			t.Errorf("the sign-in order does not say %q", n)
		}
	}
}

// TestRunbookRecordsProdRoleArnInStep9: the prod role ARN is recorded once, in
// step 9 after the full prod apply, last of the PROD_ variables. Nothing says
// step 6 does it, in the runbook or in the workflow that points to it.
func TestRunbookRecordsProdRoleArnInStep9(t *testing.T) {
	rb := readRunbook(t)
	const arn = "PROD_DEPLOY_ROLE_ARN"
	flat := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for _, step := range []int{5, 6} {
		for _, sentence := range strings.Split(flat(rb.sections[step]), ". ") {
			if strings.Contains(sentence, arn) && !strings.Contains(sentence, "step 9") {
				t.Errorf("step %d mentions %s without saying that step 9 records it: %q", step, arn, sentence)
			}
		}
	}
	nine := flat(rb.sections[9])
	at := strings.Index(nine, "Record `PROD_API_FUNCTION_NAME`")
	if at < 0 {
		t.Fatal("step 9 does not record the PROD_ variables")
	}
	rest := nine[at:]
	last := strings.Index(rest, arn)
	if last < 0 {
		t.Fatalf("step 9 does not record %s", arn)
	}
	for _, v := range []string{
		"PROD_API_FUNCTION_NAME", "PROD_MCP_FUNCTION_NAME", "PROD_INGEST_FUNCTION_NAME",
		"PROD_SITE_BUCKET_NAME", "PROD_DISTRIBUTION_ID", "PROD_API_HOSTNAME",
		"PROD_COGNITO_DOMAIN", "PROD_COGNITO_CLIENT_ID",
	} {
		if i := strings.Index(rest, v); i < 0 || i > last {
			t.Errorf("step 9: %s must be recorded before %s (the last one)", v, arn)
		}
	}
	for _, sentence := range strings.Split(nine, ". ") {
		if strings.Contains(sentence, arn) && !strings.Contains(sentence, "last") {
			t.Errorf("step 9 records %s without saying it is the last one: %q", arn, sentence)
		}
	}
	if m := regexp.MustCompile(arn + `[^.]*recorded in step 6`).FindString(flat(rb.text)); m != "" {
		t.Errorf("the runbook says %q", m)
	}
	for _, line := range strings.Split(readRepoFile(t, ".github/workflows/deploy-prod.yml"), "\n") {
		if m := regexp.MustCompile(`RUNBOOK\.md step (\d+)`).FindStringSubmatch(line); m != nil && m[1] != "9" {
			t.Errorf("deploy-prod.yml points to step %s for the role ARN: %q", m[1], line)
		}
	}
}

// TestRunbookUndoWarnsAboutTheOldUpload: re-running a deploy from before this
// mission uses the old upload, which deletes old scripts and short addresses.
func TestRunbookUndoWarnsAboutTheOldUpload(t *testing.T) {
	var row string
	for _, line := range strings.Split(readRunbook(t).text, "\n") {
		if strings.HasPrefix(line, "| 11, 12") {
			row = line
		}
	}
	if row == "" {
		t.Fatal("no Undo row for steps 11 and 12")
	}
	for _, n := range []string{"before this mission", "old upload", "--delete", "old scripts", "short addresses"} {
		if !strings.Contains(row, n) {
			t.Errorf("the Undo row for steps 11 and 12 does not say %q", n)
		}
	}
}

// TestRunbookSaysWhatToPasteFromTheLog: the log line starts with "+ ", the
// log's own marker. The runbook must say to copy from `aws` on, not that the
// line pastes as it is.
func TestRunbookSaysWhatToPasteFromTheLog(t *testing.T) {
	flat := strings.Join(strings.Fields(readRunbook(t).sections[11]), " ")
	if strings.Contains(flat, "as it is") {
		t.Error("step 11 says the log line pastes as it is, but it starts with `+ `")
	}
	for _, n := range []string{"starts with `+ `", "copy from `aws` on"} {
		if !strings.Contains(flat, n) {
			t.Errorf("step 11 does not say %q about the log line", n)
		}
	}
}

// ---- the restore section (v1-69).

// restoreSection is "## Restore the database" up to the next level-two heading.
func restoreSection(t testing.TB) string {
	t.Helper()
	text := readRepoFile(t, "infra/RUNBOOK.md")
	start := strings.Index(text, "\n## Restore the database")
	if start < 0 {
		t.Fatal("infra/RUNBOOK.md has no \"## Restore the database\" section")
	}
	rest := text[start+1:]
	if end := strings.Index(rest[3:], "\n## "); end >= 0 {
		rest = rest[:end+3]
	}
	return rest
}

func TestRunbookRestoreNeverPrintsAnAddressOrAKey(t *testing.T) {
	section := restoreSection(t)
	printer := regexp.MustCompile(`\b(echo|printf|cat)\b`)
	for _, b := range fencedBlocks(section) {
		for _, line := range strings.Split(b, "\n") {
			if printer.MatchString(line) && secretVarRe.MatchString(line) {
				t.Errorf("a command prints a variable that holds an address or a key: %q", line)
			}
		}
	}
	if secretRe.MatchString(section) {
		t.Errorf("the restore section reads or decrypts a value: %q", secretRe.FindString(section))
	}
}

func TestRunbookRestoreNeonCommandsAskForJSON(t *testing.T) {
	section := restoreSection(t)
	seen := 0
	for _, b := range fencedBlocks(section) {
		for _, line := range strings.Split(b, "\n") {
			if strings.Contains(line, "neon branches create") || strings.Contains(line, "neon branches restore") {
				seen++
				if !strings.Contains(line, "--output json") {
					t.Errorf("a neon command without --output json: %q", line)
				}
			}
		}
	}
	if seen < 3 { // the throwaway, the promotion and the rollback
		t.Errorf("found %d neon create or restore commands, want at least 3", seen)
	}
}

// The repository is mirrored publicly: the section holds placeholders, never an address, an id or a key.
func TestRunbookRestoreHasPlaceholdersOnly(t *testing.T) {
	section := restoreSection(t)
	for _, re := range []string{`postgres(ql)?://`, `\bbr-[a-z0-9-]+`, `\bep-[a-z0-9-]+`, `\bnapi_`, `\bnpg_`} {
		if m := regexp.MustCompile(re).FindString(section); m != "" {
			t.Errorf("the restore section has %q, which looks like a real address, id or key", m)
		}
	}
}

// The things the procedure promises, each stated in the section: the exit codes, the untested prod, the 6 hours, the
// plan that must show no changes, and the plan never to upgrade.
func TestRunbookRestoreStatesWhatItPromises(t *testing.T) {
	section := strings.Join(strings.Fields(restoreSection(t)), " ") // one line per paragraph: wrapping hides phrases
	for _, want := range []string{
		"| 3 |", "| 4 |", "| 64 |", "Prod restores are untested", "within 6 hours", "no changes",
		"Never upgrade the Neon plan",
		"never prints an address", "restore-check", "record-restore", "branches set-expiration", "jq length",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the restore section does not say %q", want)
		}
	}
	for _, kind := range []string{
		"deleted after", "withdrawals", "Bans", "resets", "revocations", "refresh rotations", "AI usage",
		"created after",
	} {
		if !strings.Contains(section, kind) {
			t.Errorf("the restore section has no re-apply step for %q", kind)
		}
	}
}

// ---- restore step 9 and its fallback (v1-72).

// restoreStep9 is step 9 of the restore procedure, up to step 10, as written (line breaks kept).
func restoreStep9(t testing.TB) string {
	t.Helper()
	section := restoreSection(t)
	start := strings.Index(section, "\n9. **Re-apply")
	end := strings.Index(section, "\n10. **Record")
	if start < 0 || end < start {
		t.Fatal("the restore section has no step 9 \"Re-apply\" followed by step 10 \"Record\"")
	}
	return section[start:end]
}

func TestRunbookRestoreStep9UsesTheReplayCommand(t *testing.T) {
	step := restoreStep9(t)
	flat := strings.Join(strings.Fields(step), " ")
	dry := strings.Index(step, `go run ./cmd/admin restore-replay --since "$T"`)
	apply := strings.Index(step, "--apply --expect")
	if dry < 0 || apply < 0 || dry > apply {
		t.Errorf("step 9 must run the dry run (%d) before the apply with --expect (%d)", dry, apply)
	}
	for _, want := range []string{
		"RESTORE_CURRENT_DATABASE_URL=$OLD_URL", "RESTORE_RESTORED_DATABASE_URL=$NEW_URL",
		"every count is 0", "Fallback (only if the command cannot run)",
		"do not cover", "own pauses", "second factors", "AI grant revocations",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("step 9 does not say %q", want)
		}
	}
	if strings.Contains(flat, "follow-up mission") {
		t.Error("step 9 still calls the automated replay a follow-up mission")
	}
	if strings.Contains(restoreSection(t), "automated-replay") {
		t.Error("step 15 still leaves the audit rows of post-T admins to a follow-up mission")
	}
}

// Every refusal of the command has its row, and only the refusals that need a new restore say so (finding I1).
func TestRunbookRestoreStep9ExitCodeTable(t *testing.T) {
	rows := map[string]string{}
	for _, line := range strings.Split(restoreStep9(t), "\n") {
		if m := regexp.MustCompile(`^\s*\| (\d+) \|`).FindStringSubmatch(line); m != nil {
			rows[m[1]] = line
		}
	}
	for _, code := range []string{"0", "1", "3", "5", "6", "7", "8", "9", "10", "11", "64"} {
		if rows[code] == "" {
			t.Errorf("step 9 has no row for exit %s", code)
		}
	}
	for _, code := range []string{"3", "5", "6", "7", "8", "10", "11", "64"} {
		if strings.Contains(rows[code], "restore again") {
			t.Errorf("exit %s does not need a new restore, but its row says so: %q", code, rows[code])
		}
	}
	for code, want := range map[string]string{"1": "23505", "9": "restore again", "5": "later than the restore point"} {
		if !strings.Contains(rows[code], want) {
			t.Errorf("the row of exit %s does not say %q", code, want)
		}
	}
}

func TestRunbookRestoreStep9WarnsAboutWhatTheCommandCannotDo(t *testing.T) {
	flat := strings.Join(strings.Fields(restoreStep9(t)), " ")
	for _, want := range []string{
		"has to connect again", // an OAuth client rotated on the restored side after the promotion
		"2 minutes",            // the swap guard is blind inside the margin
		"[ \"$OLD_URL\" =",     // the way to check the addresses without printing them
		"resume",               // an owner's resume after T is not redone
		"Unbans",               // and neither are unbans
		"collides",             // a sign-up after the promotion that collides with a minimal row
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("step 9 does not say %q", want)
		}
	}
}

// The two fixes of the manual fallback (FR-017): any withdrawal after T, and only accounts that existed at T.
func TestRunbookRestoreFallbackFixes(t *testing.T) {
	section := restoreSection(t)
	if strings.Contains(section, "max(created_at)") {
		t.Error("the fallback withdrawal still deletes only when the withdrawal is the latest consent row")
	}
	if !strings.Contains(section, "SELECT id FROM users WHERE created_at <= '$T' ORDER BY id\") <(psql \"$OLD_URL\"") {
		t.Error("the fallback account deletion is not limited to accounts that existed at T")
	}
}

// A second restore must keep OLD_URL on the first backup branch (review of WP02, round 1): the new current state holds
// none of the writes after T, so a backup taken from it would pass every guard and replay almost nothing.
func TestRunbookRestoreAgainKeepsTheFirstBackup(t *testing.T) {
	for name, text := range map[string]string{
		"the exit 1 row":    runbookRow(t, "1"),
		"the exit 9 row":    runbookRow(t, "9"),
		"the fallback note": fallbackNote(t),
	} {
		flat := strings.Join(strings.Fields(text), " ")
		for _, want := range []string{"${BRANCH}_redo_$TS", "${BRANCH}_old_$TS", "never delete the first backup"} {
			if !strings.Contains(flat, want) {
				t.Errorf("%s does not say %q", name, want)
			}
		}
		if !strings.Contains(flat, "never take it again") {
			t.Errorf("%s does not forbid taking OLD_URL again from the new branch", name)
		}
	}
	step13 := restoreSection(t)
	step13 = step13[strings.Index(step13, "\n13. **Cleanup"):strings.Index(step13, "\n14. **Rollback")]
	if !strings.Contains(step13, `"${BRANCH}_redo_$TS"`) || !strings.Contains(step13, `-e "_redo_$TS"`) {
		t.Error("step 13 does not delete the extra _redo_ branch and check it is gone")
	}
}

func TestRunbookRestoreStep9NamesTheBlindSpotOfTheSwapGuard(t *testing.T) {
	flat := strings.Join(strings.Fields(restoreStep9(t)), " ")
	want := "last write and the promoted branch's first write are under 2 minutes apart"
	if !strings.Contains(flat, want) {
		t.Errorf("step 9 does not say %q", want)
	}
}

func runbookRow(t testing.TB, code string) string {
	t.Helper()
	for _, line := range strings.Split(restoreStep9(t), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "| "+code+" |") {
			return line
		}
	}
	t.Fatalf("no row for exit %s", code)
	return ""
}

// fallbackNote is the paragraph of the fallback that says what to do when a manual statement fails.
func fallbackNote(t testing.TB) string {
	t.Helper()
	step := restoreStep9(t)
	start := strings.Index(step, "**Fallback (only if the command cannot run).**")
	end := strings.Index(step, "set -o pipefail")
	if start < 0 || end < start {
		t.Fatal("step 9 has no fallback paragraph before its pipefail line")
	}
	return step[start:end]
}

// Follow-up batch (reviewer, after the merge of main): the throwaway goes before a second restore (the project allows
// 10 branches), step 13 also deletes the rollback branch of step 14, and a second restore's `^self@T` is unverified.
func TestRunbookRestoreAgainFollowUps(t *testing.T) {
	section := restoreSection(t)
	from := strings.Index(section, "**Restoring again**")
	again := section[from:strings.Index(section, "**Two things the command does")]
	del := strings.Index(again, `neon branches delete "$TMP_ID" --project-id "$PROJECT"`)
	restore := strings.Index(again, "neon branches restore")
	if del < 0 || restore < 0 || del > restore {
		t.Errorf("\"Restoring again\" must delete the throwaway (%d) before the second restore (%d)", del, restore)
	}
	flat := strings.Join(strings.Fields(again), " ")
	for _, want := range []string{"dev run confirms", "^self@$T", "already restored once", "10 branches"} {
		if !strings.Contains(flat, want) {
			t.Errorf("\"Restoring again\" does not say %q", want)
		}
	}
	step13 := section[strings.Index(section, "\n13. **Cleanup"):strings.Index(section, "\n14. **Rollback")]
	for _, want := range []string{
		`neon branches delete "${BRANCH}_rollback_$TS" --project-id "$PROJECT"`, `-e "_rollback_$TS"`, "rollback",
	} {
		if !strings.Contains(step13, want) {
			t.Errorf("step 13 does not have %q", want)
		}
	}
}
