package deploy_test

// Edits that hide a failure while every other test stays green: a job that
// never runs, `defaults` that change the shell or the folder of every step, a
// `|| true` on the browser tests, or a make line that no longer runs the tests.
// The workflows and the Makefile are read as they are; steps are run with
// stubs, as the other workflow tests do.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// deployJobIf is the one job condition the deploy files may have.
const deployJobIf = "needs.preflight.outputs.applied == 'true'"

const goShim = `#!/bin/bash
line="go $*"
[ -z "${DEPLOY_TEST_BUILD_DIR+x}" ] || line="DEPLOY_TEST_BUILD_DIR=$DEPLOY_TEST_BUILD_DIR $line"
printf '%s\n' "$line" >> '@LOG@'
[ "$line" != "$STUB_FAIL_LINE" ] || exit 3
exit 0
`

var workflowFiles = []string{"ci.yml", "deploy-dev.yml", "deploy-prod.yml"}

// legitStepConditions are the step conditions that ci.yml already had before
// this mission (ae435b9): each cleans up or uploads a report after a failure.
// Anything else on a step of ci.yml is refused too. The key is job/step name.
var legitStepConditions = map[string]string{
	"compose-smoke/Teardown":                       "always()",
	"lighthouse/Upload Lighthouse reports":         "always()",
	"e2e/Upload traces and screenshots on failure": "failure()",
}

func TestWorkflowsHaveNoDefaults(t *testing.T) {
	for _, f := range workflowFiles {
		w, _ := readWorkflow(t, f)
		if w.Defaults != nil {
			t.Errorf(
				"%s has workflow-level defaults (%v), which can change the shell or folder of every step",
				f,
				w.Defaults,
			)
		}
		for name, job := range w.Jobs {
			if job.Defaults != nil {
				t.Errorf("%s job %s has defaults (%v)", f, name, job.Defaults)
			}
		}
	}
}

func TestWorkflowJobsHaveNoConditionExceptDeploys(t *testing.T) {
	for _, f := range workflowFiles {
		w, _ := readWorkflow(t, f)
		for name, job := range w.Jobs {
			switch {
			case job.If == "":
			case name == "deploy" && f != "ci.yml" && job.If == deployJobIf:
			default:
				t.Errorf("%s job %s has the condition %q, so it can be skipped without a trace", f, name, job.If)
			}
		}
	}
}

// TestCIStepsHaveNoConditionExceptTheOldOnes: a condition on a step of ci.yml
// can switch it off. Only the failure clean-ups that were already there stay.
func TestCIStepsHaveNoConditionExceptTheOldOnes(t *testing.T) {
	w := readCI(t)
	for jobName, job := range w.Jobs {
		for _, s := range job.Steps {
			if s.If == "" {
				continue
			}
			if legitStepConditions[jobName+"/"+s.Name] != s.If {
				t.Errorf("job %s step %q has the condition %q", jobName, s.Name, s.If)
			}
		}
	}
}

// playJob runs every `run:` step of a job with stubs for the tools it calls,
// failing the logged line failLine, and returns what each step returned.
func playJob(t testing.TB, job jobDef, tools []string, failLine string) (calls []string, codes map[string]int) {
	t.Helper()
	sb := newSandbox(t)
	for _, tool := range tools {
		sb.shim(tool)
	}
	if err := os.MkdirAll(filepath.Join(sb.dir, "web"), 0o750); err != nil {
		t.Fatal(err)
	}
	codes = map[string]int{}
	for _, s := range job.Steps {
		if s.Run == "" {
			continue
		}
		codes[s.script()] = sb.runStep(s.script(), map[string]string{"STUB_FAIL_LINE": failLine}).Code
	}
	return sb.calls(), codes
}

func TestCIE2EStepsFailTheJobWhenTheirCommandFails(t *testing.T) {
	t.Parallel()
	job := readCI(t).Jobs["e2e"]
	tools := []string{"npm", "node", "npx"}
	calls, _ := playJob(t, job, tools, "")
	if !contains(calls, "npx playwright test -c e2e/playwright.config.ts") {
		t.Fatalf("the e2e job does not run the Playwright tests; it ran %q", calls)
	}
	for _, line := range calls {
		t.Run(line, func(t *testing.T) {
			_, codes := playJob(t, job, tools, line)
			failed := 0
			for _, c := range codes {
				if c != 0 {
					failed++
				}
			}
			if failed == 0 {
				t.Errorf("%q failed and no step of the e2e job failed", line)
			}
		})
	}
	for _, s := range job.Steps {
		if s.ContinueOnError != nil || s.Shell != "" {
			t.Errorf("e2e step %q has continue-on-error or a shell", s.Name)
		}
	}
	if job.ContinueOnError != nil {
		t.Error("the e2e job has continue-on-error")
	}
}

// ---- make test, run with stubs.

// playMakeTest runs `make test` from the real Makefile with stubs for go, npm
// and the five scripts it calls, failing the logged line failLine. The sandbox
// has a VERSION and, when withEval is true, its evals/<VERSION>.json.
func playMakeTest(t testing.TB, failLine string, withEval bool) (calls []string, r result) {
	t.Helper()
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	sb := newSandbox(t, "scripts/dev/testdb.sh", "scripts/dev/env-parity_test.sh", "scripts/dev/preflight_test.sh",
		"scripts/dev/spec-kitty-patch_test.sh",
		".claude/hooks/orchestrator-output-guard_test.sh")
	sb.shim("npm")
	writeFile(t, filepath.Join(sb.bin, "go"), strings.Replace(goShim, "@LOG@", sb.log, 1), 0o700)
	writeFile(t, filepath.Join(sb.dir, "Makefile"), readRepoFile(t, "Makefile"), 0o600)
	if err := os.MkdirAll(filepath.Join(sb.dir, "web"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(sb.dir, "web/package.json"), "{}", 0o600)
	writeFile(t, filepath.Join(sb.dir, "VERSION"), "9.9.9\n", 0o600)
	if withEval {
		if err := os.MkdirAll(filepath.Join(sb.dir, "evals"), 0o750); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(sb.dir, "evals/9.9.9.json"), "{}", 0o600)
	}
	r = sb.runStep("make test", map[string]string{"STUB_FAIL_LINE": failLine})
	return sb.calls(), r
}

func TestMakeTestRunsEveryCommandAndFailsWhenOneFails(t *testing.T) {
	t.Parallel()
	calls, r := playMakeTest(t, "", true)
	mustPass(t, r)
	// -p is the Makefile's GO_TEST_PARALLEL default (v0-32: packages run in parallel, each on its own database).
	wantMain := "go tool gotestsum -- -race -count=1 -p 8 ./..."
	wantScripts := "DEPLOY_TEST_BUILD_DIR=web/out go tool gotestsum -- -race -count=1 " +
		"-run RealBuild ./scripts/deploy/..."
	if !contains(calls, wantMain) {
		t.Errorf("make test does not run %q over every package; it ran %q", wantMain, calls)
	}
	if !contains(calls, wantScripts) {
		t.Errorf("make test does not run %q; it ran %q", wantScripts, calls)
	}
	for _, line := range calls {
		t.Run(line, func(t *testing.T) {
			_, r := playMakeTest(t, line, true)
			if r.Code == 0 {
				t.Errorf("%q failed but make test passed", line)
			}
		})
	}
}

// A release whose evals/<VERSION>.json was never written by `make eval` must stop `make test` at its first line.
func TestMakeTestFailsWhenTheReleaseEvalFileIsMissing(t *testing.T) {
	t.Parallel()
	calls, r := playMakeTest(t, "", false)
	if r.Code == 0 {
		t.Fatal("make test passed with no evals/<VERSION>.json")
	}
	if out := r.Out + r.Err; !strings.Contains(out, "evals/9.9.9.json is missing") ||
		!strings.Contains(out, "make eval") {
		t.Errorf("the failure does not name the file and make eval: %s", out)
	}
	if len(calls) != 0 {
		t.Errorf("make test ran %q after the missing file", calls)
	}
}
