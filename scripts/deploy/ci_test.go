package deploy_test

// Tests of .github/workflows/ci.yml and of make test for what this mission
// added. As with the deploy workflows, a step counts for what its `run:`
// text does when run, never for a comment or a step name.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func readCI(t testing.TB) workflowFile {
	t.Helper()
	w, _ := readWorkflow(t, "ci.yml")
	return w
}

// terraformChecks are the commands the Terraform job must run, in this order
// within the groups, after both environments' init and validate.
func terraformChecks() []string {
	lines := make([]string, 0, 9)
	lines = append(lines,
		"infra/scripts/check-no-secret-reads.sh infra",
		"infra/scripts/check-no-secret-reads_test.sh",
		"infra/scripts/run-env-tests.sh",
	)
	for _, m := range []string{"api", "data", "site"} {
		lines = append(lines,
			"terraform -chdir=infra/modules/"+m+" init -backend=false -input=false",
			"terraform -chdir=infra/modules/"+m+" test",
		)
	}
	return lines
}

func isTerraformCheck(s stepDef) bool {
	script := s.script()
	return strings.Contains(script, "check-no-secret-reads") || strings.Contains(script, "run-env-tests") ||
		strings.Contains(script, "-chdir=infra/modules")
}

// playTerraformJob runs the new steps of the Terraform job in a sandbox whose
// scripts and `terraform` only log; failLine makes one logged call exit 3.
func playTerraformJob(t testing.TB, failLine string) (calls []string, codes map[string]int) {
	t.Helper()
	job := readCI(t).Jobs["terraform"]
	sb := newSandbox(t,
		"infra/scripts/check-no-secret-reads.sh", "infra/scripts/check-no-secret-reads_test.sh",
		"infra/scripts/run-env-tests.sh")
	sb.shim("terraform")
	codes = map[string]int{}
	for _, s := range job.Steps {
		if !isTerraformCheck(s) {
			continue
		}
		r := sb.runStep(s.script(), map[string]string{"STUB_FAIL_LINE": failLine})
		codes[s.script()] = r.Code
	}
	return sb.calls(), codes
}

func TestCITerraformJobRunsTheNewChecksAfterBothValidates(t *testing.T) {
	job := readCI(t).Jobs["terraform"]
	validateDev := job.indexOf(func(s stepDef) bool {
		return strings.Contains(s.script(), "infra/envs/dev") && strings.Contains(s.script(), "terraform validate")
	})
	validateProd := job.indexOf(func(s stepDef) bool {
		return strings.Contains(s.script(), "infra/envs/prod") && strings.Contains(s.script(), "terraform validate")
	})
	if validateDev < 0 || validateProd < 0 {
		t.Fatalf("no validate step for dev (%d) or prod (%d)", validateDev, validateProd)
	}
	for i, s := range job.Steps {
		if isTerraformCheck(s) && (i < validateDev || i < validateProd) {
			t.Errorf("step %d (%q) runs before both environments are initialised and validated", i, s.Name)
		}
	}
	calls, codes := playTerraformJob(t, "")
	want := terraformChecks()
	pos := -1
	for _, w := range want {
		found := -1
		for i, c := range calls {
			if c == w && i > pos {
				found = i
				break
			}
		}
		if found < 0 {
			t.Errorf("%q is not run (or not in this order); the job ran %q", w, calls)
			continue
		}
		pos = found
	}
	for script, code := range codes {
		if code != 0 {
			t.Errorf("a step failed with every command passing: %q", script)
		}
	}
}

func TestCITerraformJobFailsWhenAnyNewCheckFails(t *testing.T) {
	t.Parallel()
	for _, line := range terraformChecks() {
		t.Run(line, func(t *testing.T) {
			calls, codes := playTerraformJob(t, line)
			ranIt := false
			for _, c := range calls {
				ranIt = ranIt || c == line
			}
			if !ranIt {
				t.Fatalf("%q is never run", line)
			}
			failed := 0
			for _, code := range codes {
				if code != 0 {
					failed++
				}
			}
			if failed == 0 {
				t.Errorf("%q failed but no step failed, so the job would pass", line)
			}
		})
	}
}

func TestCIRunsTheDeployScriptTestsAfterABuildWithAddresses(t *testing.T) {
	w := readCI(t)
	found := false
	for name, job := range w.Jobs {
		i := job.indexOf(runContains("./scripts/deploy/"))
		if i < 0 {
			continue
		}
		found = true
		step := job.Steps[i]
		sb := newSandbox(t)
		sb.shim("go")
		if r := sb.runStep(step.script(), nil); r.Code != 0 {
			t.Fatalf("%s: %s", name, r.Err)
		}
		if got := sb.calls(); len(got) != 1 || got[0] != "go test -count=1 ./scripts/deploy/..." {
			t.Errorf("%s ran %q, want go test -count=1 ./scripts/deploy/...", name, got)
		}
		if r := sb.runStep(
			step.script(),
			map[string]string{"STUB_FAIL_LINE": "go test -count=1 ./scripts/deploy/..."},
		); r.Code == 0 {
			t.Errorf("%s: a failing script test does not fail the step", name)
		}
		env := stringMap(t, step.Env, nil, nil)
		if env["DEPLOY_TEST_BUILD_DIR"] != "web/out" {
			t.Errorf(
				"%s: DEPLOY_TEST_BUILD_DIR = %q, want web/out, so the real build is tested",
				name,
				env["DEPLOY_TEST_BUILD_DIR"],
			)
		}
		b := job.indexOf(runContains("npm run build"))
		if b < 0 || b > i {
			t.Fatalf("%s: no website build before the script tests", name)
		}
		benv := stringMap(t, job.Steps[b].Env, nil, nil)
		needed := []string{"DEPLOY_BUILD", "NEXT_PUBLIC_API_BASE_URL", "NEXT_PUBLIC_SITE_URL", "NEXT_PUBLIC_MCP_URL"}
		for _, k := range needed {
			if benv[k] == "" {
				t.Errorf("%s: the website build has no %s, so it would not be a deploy build", name, k)
			}
		}
		if job.indexOf(usesPrefix("actions/setup-go")) < 0 || job.indexOf(usesPrefix("actions/setup-node")) < 0 {
			t.Errorf("%s: needs Go and Node", name)
		}
	}
	if !found {
		t.Fatal("no CI step runs ./scripts/deploy/...")
	}
}

// TestCINewStepsCannotFailQuietly: none of the steps this mission added may
// carry a condition, continue-on-error or a shell of its own, and neither may
// the job that holds them.
func TestCINewStepsCannotFailQuietly(t *testing.T) {
	w := readCI(t)
	for _, name := range []string{"terraform", "deploy-scripts"} {
		job, ok := w.Jobs[name]
		if !ok {
			t.Fatalf("no job %q", name)
		}
		if job.ContinueOnError != nil {
			t.Errorf("job %s has continue-on-error", name)
		}
		for _, s := range job.Steps {
			if name == "terraform" && !isTerraformCheck(s) {
				continue
			}
			if s.ContinueOnError != nil || s.If != "" || s.Shell != "" {
				t.Errorf("job %s step %q has continue-on-error, if or shell", name, s.Name)
			}
		}
	}
}

func TestCIE2EJobStillRunsTheBrowserTests(t *testing.T) {
	root := repoRoot(t)
	job := readCI(t).Jobs["e2e"]
	if job.indexOf(runContains("npx playwright test -c e2e/playwright.config.ts")) < 0 {
		t.Fatal("the e2e job does not run the Playwright tests")
	}
	cfg := readRepoFile(t, "web/e2e/playwright.config.ts")
	if !strings.Contains(stripLineComments(cfg), `testDir: "./specs"`) {
		t.Error("the Playwright config no longer takes its tests from ./specs")
	}
	if _, err := os.Stat(filepath.Join(root, "web/e2e/specs/script-policy.spec.ts")); err != nil {
		t.Errorf("the script-policy browser test is not in specs/: %v", err)
	}
}

func stripLineComments(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "//") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// TestMakeTestRunsTheDeployScriptTests reads what `make test` would run (a dry
// run, nothing is started) and wants the script tests after the website build,
// pointed at its output.
func TestMakeTestRunsTheDeployScriptTests(t *testing.T) {
	// Only the Makefile is copied, so the dry run reads no .env.
	mk := readRepoFile(t, "Makefile")
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Makefile"), mk, 0o600)
	cmd := exec.CommandContext(t.Context(), "make", "-n", "test")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("make -n test: %v", err)
	}
	var lines []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	build, scripts := -1, -1
	for i, l := range lines {
		if strings.Contains(l, "npm run build") {
			build = i
		}
		if strings.Contains(l, "DEPLOY_TEST_BUILD_DIR=web/out") && strings.Contains(l, "gotestsum") &&
			strings.Contains(l, "-count=1") && strings.Contains(l, "./scripts/deploy/...") {
			scripts = i
		}
	}
	if build < 0 || scripts < 0 || scripts < build {
		t.Errorf(
			"make test must run the deploy script tests with DEPLOY_TEST_BUILD_DIR=web/out after the website build "+
				"(build line %d, script tests line %d)",
			build,
			scripts,
		)
	}
}
