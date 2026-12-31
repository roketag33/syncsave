package roketlab

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// E04-REQ-152: the private signing keys live in GitHub, never on roketlab
// (AD-24); no stack names them.
func TestNoStackKnowsSigningKeys(t *testing.T) {
	files, err := filepath.Glob("compose*.yaml")
	if err != nil || len(files) < 2 {
		t.Fatalf("compose files: %v, %v", files, err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"SIGNING_KEY", "/opt/syncsave/signing", "distribution.pem", "catalog.pem"} {
			// The licences have a key of their own, on roketlab.
			text := strings.ReplaceAll(strings.ToUpper(string(data)), "LICENCE_SIGNING_KEY", "")
			if strings.Contains(text, strings.ToUpper(name)) {
				t.Errorf("%s names %s", file, name)
			}
		}
	}
}

type workflowStep struct {
	Uses string            `yaml:"uses"`
	Run  string            `yaml:"run"`
	If   string            `yaml:"if"`
	Env  map[string]string `yaml:"env"`
}

type workflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Concurrency struct {
		Group  string `yaml:"group"`
		Cancel bool   `yaml:"cancel-in-progress"`
	} `yaml:"concurrency"`
	Jobs map[string]struct {
		RunsOn      any               `yaml:"runs-on"`
		Needs       any               `yaml:"needs"`
		If          string            `yaml:"if"`
		Environment any               `yaml:"environment"`
		Env         map[string]string `yaml:"env"`
		Permissions map[string]string `yaml:"permissions"`
		Concurrency struct {
			Group  string `yaml:"group"`
			Cancel bool   `yaml:"cancel-in-progress"`
		} `yaml:"concurrency"`
		Steps []workflowStep `yaml:"steps"`
	} `yaml:"jobs"`
}

func readWorkflow(t *testing.T, name string) workflow {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", name))
	if err != nil {
		t.Fatal(err)
	}
	var w workflow
	if err := yaml.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	return w
}

// E04-REQ-136, and the rules that keep release.yml safe in a public
// repository: started by hand only, one chain of jobs that begins by the
// check of main and of its ci, the rights each job needs and no other, no
// expression inside a script, actions pinned by commit.
func TestReleaseWorkflow(t *testing.T) {
	w := readWorkflow(t, "release.yml")
	if len(w.On) != 1 {
		t.Errorf("release.yml has the triggers %v, want workflow_dispatch alone", w.On)
	}
	if _, ok := w.On["workflow_dispatch"]; !ok {
		t.Error("release.yml is not started by hand")
	}
	if w.Permissions == nil || len(w.Permissions) != 0 {
		t.Errorf("default permissions %v, want none", w.Permissions)
	}
	if w.Concurrency.Group != "release" || w.Concurrency.Cancel {
		t.Errorf("concurrency %+v, want one publication at a time, never cut", w.Concurrency)
	}

	chain := []string{"check", "published", "sign", "image", "place", "public", "tag"}
	if len(w.Jobs) != len(chain) {
		t.Errorf("%d jobs, want %v", len(w.Jobs), chain)
	}
	writes := map[string][]string{"image": {"packages"}, "tag": {"contents"}}
	pinned := regexp.MustCompile(`^[a-z0-9-]+/[a-z0-9-]+@[0-9a-f]{40}$`)
	// The step that alone reads each secret of the environment (story 10.7:
	// the Android key has its own).
	readers := map[string]string{
		"${{ secrets.DISTRIBUTION_SIGNING_KEY }}": ".github/scripts/release-sign.sh ",
		"${{ secrets.ANDROID_SIGNING_KEY }}":      ".github/scripts/release-android.sh ",
		"${{ secrets.ANDROID_SIGNING_PASSWORD }}": ".github/scripts/release-android.sh ",
	}
	read := map[string]int{}
	for i, name := range chain {
		job, ok := w.Jobs[name]
		if !ok {
			t.Fatalf("no job %s", name)
		}
		var want any
		switch {
		case name == "sign":
			// The digests of the job check, beside the refusals of published.
			want = []any{"check", "published"}
		case i > 0:
			want = chain[i-1]
		}
		if !reflect.DeepEqual(job.Needs, want) {
			t.Errorf("job %s needs %v, want %v", name, job.Needs, want)
		}
		// always() or failure() would run a job after a refusal.
		if job.If != "" {
			t.Errorf("job %s has the condition %q", name, job.If)
		}
		if job.Permissions == nil {
			t.Errorf("job %s does not declare its permissions", name)
		}
		for right, level := range job.Permissions {
			if level != "read" && !slices.Contains(writes[name], right) {
				t.Errorf("job %s has %s: %s", name, right, level)
			}
		}
		// E04-REQ-151: the environment of the key opens for the signature
		// alone, and a single step reads each key, no other secret beside it.
		if want := map[bool]any{true: "release", false: nil}[name == "sign"]; job.Environment != want {
			t.Errorf("job %s has the environment %v, want %v", name, job.Environment, want)
		}
		if name == "sign" && job.RunsOn != "ubuntu-24.04" {
			t.Errorf("the job sign runs on %v, want a machine of GitHub", job.RunsOn)
		}
		for _, v := range job.Env {
			if strings.Contains(v, "secrets.") {
				t.Errorf("job %s gives a secret to all its steps", name)
			}
		}
		for _, step := range job.Steps {
			for _, v := range step.Env {
				if strings.Contains(v, "_SIGNING_") || name == "sign" && strings.Contains(v, "secrets.") {
					read[v]++
					if script, ok := readers[v]; name != "sign" || !ok || !strings.HasPrefix(step.Run, script) {
						t.Errorf("job %s: a step other than its signature reads %s", name, v)
					}
				}
			}
			if strings.Contains(step.Run, "${{") {
				t.Errorf("job %s: an expression inside a script: pass it by env", name)
			}
			if step.If != "" {
				t.Errorf("job %s: a step with the condition %q", name, step.If)
			}
			if step.Uses != "" && !pinned.MatchString(step.Uses) {
				t.Errorf("job %s: %s is not pinned by commit", name, step.Uses)
			}
		}
	}
	for secret := range readers {
		if read[secret] != 1 {
			t.Errorf("%d steps read %s, want 1", read[secret], secret)
		}
	}
	// Nothing a job of roketlab could have replaced reaches the key: the
	// step before the two signatures checks the digests given by the job check.
	sign := w.Jobs["sign"].Steps
	at := slices.IndexFunc(sign, func(s workflowStep) bool { return strings.Contains(s.Run, "release-android.sh") })
	if at < 1 || at+1 >= len(sign) || !strings.Contains(sign[at+1].Run, "release-sign.sh") || !strings.Contains(sign[at-1].Run, "sha256sum --check --strict") ||
		!strings.Contains(sign[at-1].Env["TOOL"], "needs.check.outputs.tool") ||
		!strings.Contains(sign[at-1].Env["LIST"], "needs.check.outputs.list") ||
		!strings.Contains(sign[at-1].Env["APK"], "needs.check.outputs.android") {
		t.Error("the job sign does not check the digests of the job check just before the signatures")
	}

	first := false
	for _, step := range w.Jobs["check"].Steps {
		first = first || strings.Contains(step.Run, "release-ci-run.sh")
	}
	if !first {
		t.Error("the job check does not run release-ci-run.sh")
	}

	// Never during a deployment of the stack, and the other way round.
	deploy := readWorkflow(t, "deploy.yml").Jobs["deploy"].Concurrency
	if place := w.Jobs["place"].Concurrency; place.Group == "" || place.Cancel || deploy.Cancel || place.Group != deploy.Group {
		t.Errorf("the job place (%+v) and the deployment (%+v) do not wait for each other", place, deploy)
	}
}

// E04-REQ-153: no workflow pushes an image but through the script that
// tries again.
func TestImagesArePushedWithRetries(t *testing.T) {
	for _, name := range []string{"deploy.yml", "release.yml"} {
		pushes := 0
		for job, j := range readWorkflow(t, name).Jobs {
			for _, step := range j.Steps {
				if strings.Contains(step.Run, "docker push") {
					t.Errorf("%s, job %s: docker push without push-image.sh", name, job)
				}
				pushes += strings.Count(step.Run, "push-image.sh")
			}
		}
		if pushes == 0 {
			t.Errorf("%s pushes no image", name)
		}
	}
}
