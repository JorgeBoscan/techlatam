package deploy_test

// Tests of the two deploy workflows. A workflow is read as YAML, so comments
// and step names never count. What a step does is judged by running its
// `run:` text in a throw-away folder, with the three deploy scripts replaced
// by stubs that record their arguments, or by looking at the values of `run:`
// and `env:` only.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// runnerTemp stands in for ${{ runner.temp }}.
const runnerTemp = "/runner-temp"

var deployEnvs = []deployEnv{
	{"deploy-dev.yml", "DEV", "dev"},
	{"deploy-prod.yml", "PROD", "prod"},
}

var exprRe = regexp.MustCompile(`\$\{\{\s*([^}]*?)\s*\}\}`)

var deployVars = map[string]string{
	"DEV_API_HOSTNAME":  "api.dev-site.example.test",
	"PROD_API_HOSTNAME": "api.prod-site.example.test",

	"DEV_COGNITO_DOMAIN":     "auth.dev-site.example.test",
	"DEV_COGNITO_CLIENT_ID":  "devclientid0123",
	"PROD_COGNITO_DOMAIN":    "auth.prod-site.example.test",
	"PROD_COGNITO_CLIENT_ID": "prodclientid0123",
}

var awsCall = regexp.MustCompile(`\baws\s+([a-z0-9-]+)\s+([a-z0-9-]+)`)

// ---- the two files must stay the same apart from what is allowed to differ.

var (
	envWord  = regexp.MustCompile(`\b(dev|prod)\b`)
	stepWord = regexp.MustCompile(`\bstep [0-9]+`)
)

type workflowFile struct {
	Name        string            `yaml:"name"`
	Permissions map[string]string `yaml:"permissions"`
	Env         map[string]any    `yaml:"env"`
	Defaults    any               `yaml:"defaults"`
	Jobs        map[string]jobDef `yaml:"jobs"`
}

type jobDef struct {
	Name            string            `yaml:"name"`
	Needs           any               `yaml:"needs"`
	If              string            `yaml:"if"`
	Environment     any               `yaml:"environment"`
	TimeoutMinutes  int               `yaml:"timeout-minutes"`
	Permissions     map[string]string `yaml:"permissions"`
	ContinueOnError any               `yaml:"continue-on-error"`
	Defaults        any               `yaml:"defaults"`
	Outputs         map[string]string `yaml:"outputs"`
	Env             map[string]any    `yaml:"env"`
	Steps           []stepDef         `yaml:"steps"`
}

type stepDef struct {
	Name            string         `yaml:"name"`
	ID              string         `yaml:"id"`
	If              string         `yaml:"if"`
	Uses            string         `yaml:"uses"`
	Run             string         `yaml:"run"`
	Shell           string         `yaml:"shell"`
	Env             map[string]any `yaml:"env"`
	With            map[string]any `yaml:"with"`
	ContinueOnError any            `yaml:"continue-on-error"`
}

type deployEnv struct{ file, upper, lower string }

// sandbox is a folder shaped like the checkout, holding stubs for the scripts
// under test and a log of how each was called.
type sandbox struct {
	t    testing.TB
	dir  string
	log  string
	bin  string
	envf string
}

func (d deployEnv) other() string {
	if d.upper == "DEV" {
		return "PROD"
	}
	return "DEV"
}

func readWorkflow(t testing.TB, file string) (workflowFile, any) {
	t.Helper()
	b := []byte(readRepoFile(t, filepath.Join(".github/workflows", file)))
	var w workflowFile
	if err := yaml.Unmarshal(b, &w); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	var generic any
	if err := yaml.Unmarshal(b, &generic); err != nil {
		t.Fatal(err)
	}
	return w, generic
}

// stripShellComments drops comments from a shell script: whole-line ones, and
// a `#` that starts a word outside quotes.
func stripShellComments(script string) string {
	var out []string
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		var sb strings.Builder
		var quote rune
		prev := ' '
		for _, c := range line {
			if quote == 0 && c == '#' && (prev == ' ' || prev == '\t') {
				break
			}
			switch {
			case quote == 0 && (c == '\'' || c == '"'):
				quote = c
			case quote == c:
				quote = 0
			}
			sb.WriteRune(c)
			prev = c
		}
		out = append(out, strings.TrimRight(sb.String(), " \t"))
	}
	return strings.Join(out, "\n")
}

func (s stepDef) script() string { return stripShellComments(s.Run) }

func (j jobDef) indexOf(match func(stepDef) bool) int {
	for i, s := range j.Steps {
		if match(s) {
			return i
		}
	}
	return -1
}

func runContains(sub string) func(stepDef) bool {
	return func(s stepDef) bool { return strings.Contains(s.script(), sub) }
}

func usesPrefix(prefix string) func(stepDef) bool {
	return func(s stepDef) bool { return strings.HasPrefix(s.Uses, prefix) }
}

// deployJob returns the deploy job and fails when it is missing.
func deployJob(t testing.TB, w workflowFile) jobDef {
	t.Helper()
	j, ok := w.Jobs["deploy"]
	if !ok || len(j.Steps) == 0 {
		t.Fatal("no deploy job")
	}
	return j
}

// expand replaces ${{ vars.X }}, ${{ env.X }}, ${{ secrets.X }} (empty: no credential in a test),
// ${{ github.run_id }} and ${{ runner.temp }}; any
// other expression fails the test, so a step cannot hide behind one.
func expand(t testing.TB, in string, vars, env map[string]string) string {
	t.Helper()
	return exprRe.ReplaceAllStringFunc(in, func(m string) string {
		expr := exprRe.FindStringSubmatch(m)[1]
		switch {
		case strings.HasPrefix(expr, "vars."):
			name := strings.TrimPrefix(expr, "vars.")
			if v, ok := vars[name]; ok {
				return v
			}
			return "VAR[" + name + "]"
		case strings.HasPrefix(expr, "env."):
			return env[strings.TrimPrefix(expr, "env.")]
		case strings.HasPrefix(expr, "secrets."):
			return ""
		case expr == "github.run_id":
			return "1"
		case expr == "runner.temp":
			return runnerTemp
		}
		t.Fatalf("expression %q is not one the test can evaluate", expr)
		return ""
	})
}

func stringMap(t testing.TB, in map[string]any, vars, env map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for k, v := range in {
		out[k] = expand(t, fmt.Sprint(v), vars, env)
	}
	return out
}

func newSandbox(t testing.TB, stubs ...string) *sandbox {
	t.Helper()
	sb := &sandbox{t: t, dir: t.TempDir(), bin: t.TempDir()}
	sb.log = filepath.Join(sb.dir, "calls.log")
	sb.envf = filepath.Join(sb.dir, "github_env")
	for _, rel := range stubs {
		sb.stub(rel)
	}
	return sb
}

// stub writes an executable that logs "<path> <args...>" and exits with
// $STUB_FAIL_ON's code when its logged line equals $STUB_FAIL_LINE.
func (sb *sandbox) stub(rel string) {
	sb.t.Helper()
	p := filepath.Join(sb.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		sb.t.Fatal(err)
	}
	script := stubScript(rel, sb.log)
	writeFile(sb.t, p, script, 0o700)
}

func (sb *sandbox) shim(name string) {
	sb.t.Helper()
	p := filepath.Join(sb.bin, name)
	writeFile(sb.t, p, stubScript(name, sb.log), 0o700)
}

func stubScript(name, log string) string {
	return `#!/bin/bash
line="` + name + `"
[ "$#" -eq 0 ] || line="$line $*"
printf '%s\n' "$line" >> '` + log + `'
if [ "$line" = "$STUB_FAIL_LINE" ]; then exit 3; fi
exit 0
`
}

func (sb *sandbox) calls() []string {
	return readLines(sb.log)
}

// runStep runs a step's script as GitHub does by default: `bash -e`.
func (sb *sandbox) runStep(script string, env map[string]string) result {
	sb.t.Helper()
	file := filepath.Join(sb.dir, "step.sh")
	writeFile(sb.t, file, script, 0o600)
	cmd := exec.CommandContext(sb.t.Context(), "/bin/bash", "-e", file)
	cmd.Dir = sb.dir
	path := sb.bin + ":/usr/bin:/bin"
	cmd.Env = []string{
		"PATH=" + path,
		"HOME=" + sb.dir,
		"GITHUB_ENV=" + sb.envf,
		"GITHUB_OUTPUT=" + filepath.Join(sb.dir, "output"),
	}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	res := result{}
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if e, ok := err.(*exec.ExitError); ok { //nolint:errorlint // a direct type check is enough for a test.
			exit = e
			res.Code = exit.ExitCode()
		} else {
			sb.t.Fatal(err)
		}
	}
	res.Out, res.Err = out.String(), errb.String()
	return res
}

// githubEnv reads what steps appended to $GITHUB_ENV.
func (sb *sandbox) githubEnv() map[string]string {
	out := map[string]string{}
	for _, line := range readLines(sb.envf) {
		k, v, _ := strings.Cut(line, "=")
		out[k] = v
	}
	return out
}

// walk plays the deploy job's steps that call scripts/deploy, in order,
// carrying $GITHUB_ENV from one to the next as the runner does. fail names a
// script whose stub exits 3. It returns what each step returned.
func walk(t testing.TB, d deployEnv, vars map[string]string, fail string) (*sandbox, []result, []stepDef) {
	t.Helper()
	w, _ := readWorkflow(t, d.file)
	job := deployJob(t, w)
	sb := newSandbox(t, "scripts/deploy/upload-site.sh", "scripts/deploy/check-services.sh")
	writeFile(
		t,
		filepath.Join(sb.dir, "scripts/deploy/addresses.sh"),
		readRepoFile(t, "scripts/deploy/addresses.sh"),
		0o700,
	)
	var results []result
	var ran []stepDef
	carried := map[string]string{}
	for _, s := range job.Steps {
		if !strings.Contains(s.script(), "scripts/deploy/") {
			continue
		}
		env := map[string]string{"STUB_FAIL_LINE": fail}
		for k, v := range stringMap(t, w.Env, vars, nil) {
			env[k] = v
		}
		for k, v := range stringMap(t, job.Env, vars, env) {
			env[k] = v
		}
		for k, v := range carried {
			env[k] = v
		}
		for k, v := range stringMap(t, s.Env, vars, env) {
			env[k] = v
		}
		results = append(results, sb.runStep(s.script(), env))
		ran = append(ran, s)
		for k, v := range sb.githubEnv() {
			carried[k] = v
		}
	}
	return sb, results, ran
}

func expectedAddresses(site string) map[string]string {
	return map[string]string{
		"NEXT_PUBLIC_API_BASE_URL": "https://api." + site,
		"NEXT_PUBLIC_SITE_URL":     "https://" + site,
		"NEXT_PUBLIC_MCP_URL":      "https://mcp." + site + "/mcp",
	}
}

func siteFor(d deployEnv) string { return d.lower + "-site.example.test" }

func TestDeployWorkflowsAddressesStepWritesTheOwnEnvironmentsAddresses(t *testing.T) {
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			sb, results, _ := walk(t, d, deployVars, "")
			if len(results) == 0 {
				t.Fatal("no step runs scripts/deploy")
			}
			if results[0].Code != 0 {
				t.Fatalf("the first step failed: %s", results[0].Err)
			}
			got := sb.githubEnv()
			if !reflect.DeepEqual(got, expectedAddresses(siteFor(d))) {
				t.Errorf("$GITHUB_ENV holds %v, want %v (an address from %s's variable, or one missing?)",
					got, expectedAddresses(siteFor(d)), d.other())
			}
		})
	}
}

func TestDeployWorkflowsAddressesStepFailsOnABadHostname(t *testing.T) {
	t.Parallel()
	bad := []string{
		"",
		"example.test",
		"https://api.example.test",
		"api.example.test:443",
		"api.example.test/x",
		"api.example.test\nX=1",
	}
	for _, d := range deployEnvs {
		for _, host := range bad {
			t.Run(fmt.Sprintf("%s %q", d.lower, host), func(t *testing.T) {
				vars := map[string]string{d.upper + "_API_HOSTNAME": host}
				sb, results, _ := walk(t, d, vars, "")
				if results[0].Code == 0 {
					t.Fatalf("the step passed on %q", host)
				}
				if len(sb.githubEnv()) != 0 {
					t.Errorf("a bad hostname still wrote to $GITHUB_ENV: %v", sb.githubEnv())
				}
			})
		}
	}
}

// effectiveEnv is what a step sees: workflow, job and step env, plus what
// earlier steps appended to $GITHUB_ENV.
func effectiveEnv(t testing.TB, w workflowFile, job jobDef, s stepDef, carried map[string]string) map[string]string {
	t.Helper()
	env := stringMap(t, w.Env, deployVars, nil)
	for k, v := range stringMap(t, job.Env, deployVars, env) {
		env[k] = v
	}
	for k, v := range carried {
		env[k] = v
	}
	for k, v := range stringMap(t, s.Env, deployVars, env) {
		env[k] = v
	}
	return env
}

func TestDeployWorkflowsWebsiteBuildSeesDeployBuildAndTheThreeAddresses(t *testing.T) {
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			w, _ := readWorkflow(t, d.file)
			job := deployJob(t, w)
			sb, _, _ := walk(t, d, deployVars, "")
			i := job.indexOf(runContains("npm run build"))
			if i < 0 {
				t.Fatal("no step runs npm run build")
			}
			env := effectiveEnv(t, w, job, job.Steps[i], sb.githubEnv())
			if env["DEPLOY_BUILD"] != "1" {
				t.Errorf("the website build sees DEPLOY_BUILD=%q, want 1", env["DEPLOY_BUILD"])
			}
			for k, v := range expectedAddresses(siteFor(d)) {
				if env[k] != v {
					t.Errorf("the website build sees %s=%q, want %q", k, env[k], v)
				}
			}
		})
	}
}

// The site's Coverage and country numbers come from this environment's database: the stats step reads the
// same direct parameter as the migrations and writes the files the build is pointed at, so a deploy never
// builds from the invented fixtures (DEPLOY_BUILD=1 fails without COVERAGE_STATS_FILE or COUNTRIES_STATS_FILE).
func TestDeployWorkflowsWebsiteBuildReadsThisEnvironmentsStats(t *testing.T) {
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			w, _ := readWorkflow(t, d.file)
			job := deployJob(t, w)
			sb, _, _ := walk(t, d, deployVars, "")
			si := job.indexOf(runContains("cmd/stats coverage"))
			bi := job.indexOf(runContains("npm run build"))
			mi := job.indexOf(runContains("goose"))
			if si < 0 || bi < 0 || mi < 0 {
				t.Fatalf("stats %d, build %d, migrate %d: a step is missing", si, bi, mi)
			}
			statsEnv := effectiveEnv(t, w, job, job.Steps[si], sb.githubEnv())
			param := "/techlatam/" + d.lower + "/database_url_direct"
			if statsEnv["DATABASE_URL_PARAMETER"] != param {
				t.Errorf("stats reads DATABASE_URL_PARAMETER=%q, want %q", statsEnv["DATABASE_URL_PARAMETER"], param)
			}
			if !strings.Contains(job.Steps[mi].script(), param) {
				t.Errorf("the migrations no longer read %s; the stats step must use the same parameter", param)
			}
			buildEnv := effectiveEnv(t, w, job, job.Steps[bi], sb.githubEnv())
			script := expand(t, job.Steps[si].script(), deployVars, nil)
			for _, f := range []struct{ command, name, env string }{
				{"coverage", "coverage.json", "COVERAGE_STATS_FILE"},
				{"countries", "countries.json", "COUNTRIES_STATS_FILE"},
			} {
				file := runnerTemp + "/stats/" + f.name
				if !strings.Contains(script, "cmd/stats "+f.command+" -out \""+file+"\"") {
					t.Errorf("the stats step does not write %s with `stats %s`", file, f.command)
				}
				if buildEnv[f.env] != file {
					t.Errorf("the website build sees %s=%q, want %q", f.env, buildEnv[f.env], file)
				}
			}
		})
	}
}

func TestDeployWorkflowsWebsiteBuildSeesItsOwnEnvironmentsCognitoSettings(t *testing.T) {
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			w, _ := readWorkflow(t, d.file)
			job := deployJob(t, w)
			sb, _, _ := walk(t, d, deployVars, "")
			i := job.indexOf(runContains("npm run build"))
			if i < 0 {
				t.Fatal("no step runs npm run build")
			}
			env := effectiveEnv(t, w, job, job.Steps[i], sb.githubEnv())
			want := map[string]string{
				"NEXT_PUBLIC_COGNITO_DOMAIN":    "auth." + siteFor(d),
				"NEXT_PUBLIC_COGNITO_CLIENT_ID": d.lower + "clientid0123",
			}
			for k, v := range want {
				if env[k] != v {
					t.Errorf("the website build sees %s=%q, want %q", k, env[k], v)
				}
			}
		})
	}
}

func TestDeployWorkflowsUploadAndCheckAreCalledWithTheRightArguments(t *testing.T) {
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			sb, results, _ := walk(t, d, deployVars, "")
			for i, r := range results {
				if r.Code != 0 {
					t.Fatalf("step %d failed: %s", i, r.Err)
				}
			}
			a := expectedAddresses(siteFor(d))
			want := []string{
				fmt.Sprintf(
					"scripts/deploy/upload-site.sh web/out VAR[%s_SITE_BUCKET_NAME] VAR[%s_DISTRIBUTION_ID]",
					d.upper,
					d.upper,
				),
				fmt.Sprintf("scripts/deploy/check-services.sh %s %s %s web/out",
					a["NEXT_PUBLIC_API_BASE_URL"], a["NEXT_PUBLIC_SITE_URL"], a["NEXT_PUBLIC_MCP_URL"]),
			}
			if got := sb.calls(); !reflect.DeepEqual(got, want) {
				t.Errorf("the scripts were called as\n  %q\nwant\n  %q", got, want)
			}
		})
	}
}

func TestDeployWorkflowsFailTheJobWhenUploadOrCheckFails(t *testing.T) {
	t.Parallel()
	for _, d := range deployEnvs {
		for _, script := range []string{"upload-site.sh", "check-services.sh"} {
			t.Run(d.lower+" "+script, func(t *testing.T) {
				prefix := "scripts/deploy/" + script
				sb, _, _ := walk(t, d, deployVars, "")
				failLine := ""
				for _, line := range sb.calls() {
					if strings.HasPrefix(line, prefix) {
						failLine = line
					}
				}
				if failLine == "" {
					t.Fatalf("%s is never called", script)
				}
				_, results, steps := walk(t, d, deployVars, failLine)
				for i, s := range steps {
					if strings.Contains(s.script(), prefix) && results[i].Code == 0 {
						t.Errorf("the step %q passed although %s failed", s.Name, script)
					}
				}
			})
		}
	}
}

func TestDeployWorkflowsNothingLetsAStepFailQuietly(t *testing.T) {
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			w, _ := readWorkflow(t, d.file)
			for name, job := range w.Jobs {
				if job.ContinueOnError != nil {
					t.Errorf("job %s has continue-on-error", name)
				}
				for _, s := range job.Steps {
					if s.ContinueOnError != nil {
						t.Errorf("job %s step %q has continue-on-error", name, s.Name)
					}
					if s.If != "" {
						t.Errorf("job %s step %q has an if: %q", name, s.Name, s.If)
					}
					if s.Shell != "" {
						t.Errorf("job %s step %q sets a shell (%q), which can turn off -e", name, s.Name, s.Shell)
					}
				}
			}
		})
	}
}

func TestDeployWorkflowsOrder(t *testing.T) {
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			w, _ := readWorkflow(t, d.file)
			job := deployJob(t, w)
			idx := map[string]int{
				"addresses": job.indexOf(runContains("scripts/deploy/addresses.sh")),
				"creds":     job.indexOf(usesPrefix("aws-actions/configure-aws-credentials")),
				"migrate":   job.indexOf(runContains("goose")),
				"stats":     job.indexOf(runContains("cmd/stats coverage")),
				"build":     job.indexOf(runContains("npm run build")),
				"lambda":    job.indexOf(runContains("aws lambda")),
				"upload":    job.indexOf(runContains("scripts/deploy/upload-site.sh")),
				"check":     job.indexOf(runContains("scripts/deploy/check-services.sh")),
			}
			for k, v := range idx {
				if v < 0 {
					t.Fatalf("no %s step", k)
				}
			}
			// The site is built from this environment's stats, so after credentials, migrations and the
			// stats step, and before any code step: a build failure leaves only the schema ahead (tolerated).
			order := []string{"addresses", "creds", "migrate", "stats", "build", "lambda", "upload", "check"}
			for i := 1; i < len(order); i++ {
				if idx[order[i-1]] >= idx[order[i]] {
					t.Errorf(
						"%s (step %d) must come before %s (step %d)",
						order[i-1],
						idx[order[i-1]],
						order[i],
						idx[order[i]],
					)
				}
			}
			if idx["check"] != len(job.Steps)-1 {
				t.Errorf("the check is step %d of %d; it must be last", idx["check"], len(job.Steps))
			}
			last := -1
			for i, s := range job.Steps {
				if strings.Contains(s.script(), "aws lambda") {
					last = i
				}
			}
			if last >= idx["upload"] {
				t.Errorf("a Lambda step (%d) runs after the upload (%d)", last, idx["upload"])
			}
		})
	}
}

func TestDeployWorkflowsLimitsAndPermissions(t *testing.T) {
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			w, _ := readWorkflow(t, d.file)
			job := deployJob(t, w)
			if job.TimeoutMinutes != 20 {
				t.Errorf("deploy timeout-minutes = %d, want 20", job.TimeoutMinutes)
			}
			if want := map[string]string{
				"id-token": "write",
				"contents": "read",
			}; !reflect.DeepEqual(
				w.Permissions,
				want,
			) {
				t.Errorf("permissions = %v, want %v", w.Permissions, want)
			}
			for name, j := range w.Jobs {
				if j.Permissions != nil {
					t.Errorf("job %s sets its own permissions %v", name, j.Permissions)
				}
			}
			i := job.indexOf(usesPrefix("aws-actions/configure-aws-credentials"))
			if i < 0 {
				t.Fatal("no credentials step")
			}
			if got := fmt.Sprint(job.Steps[i].With["role-duration-seconds"]); got != "1800" {
				t.Errorf("role-duration-seconds = %s, want 1800 (the site build runs inside the window)", got)
			}
		})
	}
}

// The daily site-log summary (v1-24) is its own binary and its own function: both workflows build and zip
// ./cmd/sitestats, and ship that zip, and only that zip, to the "-sitestats" function derived from the ingest
// function's name, before the site upload.
func TestDeployWorkflowsShipTheSitestatsFunction(t *testing.T) {
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			w, _ := readWorkflow(t, d.file)
			job := deployJob(t, w)
			build := job.indexOf(runContains("go build -trimpath -o dist/sitestats/bootstrap ./cmd/sitestats"))
			deploy := job.indexOf(runContains("--zip-file fileb://dist/sitestats.zip"))
			upload := job.indexOf(runContains("scripts/deploy/upload-site.sh"))
			if build < 0 || deploy < 0 {
				t.Fatalf("no sitestats build step (%d) or deploy step (%d)", build, deploy)
			}
			if build >= deploy || deploy >= upload {
				t.Errorf("order must be build (%d), deploy (%d), site upload (%d)", build, deploy, upload)
			}
			if !strings.Contains(job.Steps[build].script(), "zip -X -q ../sitestats.zip bootstrap") {
				t.Errorf("the sitestats build step does not zip dist/sitestats.zip")
			}
			script := job.Steps[deploy].script()
			for _, want := range []string{
				d.upper + "_INGEST_FUNCTION_NAME", "${ingest_name%-ingest}-sitestats", "publish-version",
			} {
				if !strings.Contains(script, want) {
					t.Errorf("the sitestats deploy step does not contain %q", want)
				}
			}
		})
	}
}

func TestDeployWorkflowsRunNoLambdaSettingsCommand(t *testing.T) {
	allowed := map[string]bool{
		"lambda update-function-code": true, "lambda wait": true, "lambda publish-version": true,
		"ssm get-parameter": true,
	}
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			w, _ := readWorkflow(t, d.file)
			for _, job := range w.Jobs {
				for _, s := range job.Steps {
					script := strings.ReplaceAll(s.script(), "\\\n", " ")
					for _, m := range awsCall.FindAllStringSubmatch(script, -1) {
						if cmd := m[1] + " " + m[2]; !allowed[cmd] {
							t.Errorf(
								"step %q runs `aws %s`, which is not on the list of what a deploy may do",
								s.Name,
								cmd,
							)
						}
					}
				}
			}
		})
	}
}

func TestDeployWorkflowsPreflightStillSkipsWhenTheRoleIsNotSet(t *testing.T) {
	for _, d := range deployEnvs {
		t.Run(d.lower, func(t *testing.T) {
			w, _ := readWorkflow(t, d.file)
			pre, ok := w.Jobs["preflight"]
			if !ok {
				t.Fatal("no preflight job")
			}
			i := pre.indexOf(func(s stepDef) bool { return s.ID == "check" })
			if i < 0 {
				t.Fatal("preflight has no step with id check")
			}
			step := pre.Steps[i]
			if got := step.Env["DEPLOY_ROLE_ARN"]; got != "${{ vars."+d.upper+"_DEPLOY_ROLE_ARN }}" {
				t.Errorf("preflight reads %v, want %s_DEPLOY_ROLE_ARN", got, d.upper)
			}
			if pre.Outputs["applied"] != "${{ steps.check.outputs.applied }}" {
				t.Errorf("preflight output applied = %q", pre.Outputs["applied"])
			}
			roles := map[string]string{"": "applied=false", "arn:aws:iam::123456789012:role/x": "applied=true"}
			for value, want := range roles {
				sb := newSandbox(t)
				r := sb.runStep(step.Run, map[string]string{"DEPLOY_ROLE_ARN": value})
				if r.Code != 0 {
					t.Fatalf("preflight failed with the role %q: %s", value, r.Err)
				}
				out := strings.Join(readLines(filepath.Join(sb.dir, "output")), "\n")
				if out != want {
					t.Errorf("with the role %q preflight wrote %q, want %q", value, out, want)
				}
			}
			deploy := deployJob(t, w)
			if deploy.Needs != "preflight" {
				t.Errorf("deploy needs %v, want preflight", deploy.Needs)
			}
			if deploy.If != "needs.preflight.outputs.applied == 'true'" {
				t.Errorf("deploy if = %q", deploy.If)
			}
		})
	}
}

func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "PROD_", "ENV_")
	s = strings.ReplaceAll(s, "DEV_", "ENV_")
	s = envWord.ReplaceAllString(s, "env")
	return stepWord.ReplaceAllString(s, "step N")
}

// normalize copies a decoded workflow with the allowed differences removed
// and the environment's name replaced by ENV. Shell comments inside run:
// scripts are dropped as well.
func normalize(v any, path string) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			p := path + "/" + k
			if isAllowedDifference(p) {
				continue
			}
			out[normalizeText(k)] = normalize(val, p)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalize(val, path)
		}
		return out
	case string:
		if strings.HasSuffix(path, "/run") {
			x = stripShellComments(x)
		}
		return normalizeText(x)
	}
	return v
}

// isAllowedDifference lists the paths that may differ: workflow and job names,
// the trigger, the concurrency group and prod's environment key.
func isAllowedDifference(path string) bool {
	switch path {
	case "/name", "/on", "/true", "/concurrency/group", "/jobs/deploy/environment":
		return true
	}
	return strings.HasPrefix(path, "/jobs/") && strings.Count(path, "/") == 3 && strings.HasSuffix(path, "/name")
}

func TestDeployWorkflowsDifferOnlyWhereAllowed(t *testing.T) {
	_, dev := readWorkflow(t, "deploy-dev.yml")
	_, prod := readWorkflow(t, "deploy-prod.yml")
	nd, np := normalize(dev, ""), normalize(prod, "")
	if !reflect.DeepEqual(nd, np) {
		d, _ := yaml.Marshal(nd)
		p, _ := yaml.Marshal(np)
		dl, pl := strings.Split(string(d), "\n"), strings.Split(string(p), "\n")
		for i := 0; i < len(dl) && i < len(pl); i++ {
			if dl[i] != pl[i] {
				t.Fatalf(
					"dev and prod differ beyond what is allowed, first at line %d:\n  dev:  %s\n  prod: %s",
					i+1,
					dl[i],
					pl[i],
				)
			}
		}
		t.Fatalf("dev and prod differ in length: %d and %d lines", len(dl), len(pl))
	}
	wd, _ := readWorkflow(t, "deploy-dev.yml")
	wp, _ := readWorkflow(t, "deploy-prod.yml")
	if wd.Jobs["deploy"].Environment != nil {
		t.Error("dev's deploy job has an environment key; its OIDC subject would stop matching the role")
	}
	if wp.Jobs["deploy"].Environment != "production" {
		t.Errorf("prod's deploy job environment = %v, want production", wp.Jobs["deploy"].Environment)
	}
}
