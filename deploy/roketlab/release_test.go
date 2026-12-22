package roketlab

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// signingDir is the folder of roketlab that no service may ever see
// (AD-24, E04-REQ-152).
const signingDir = "/opt/syncsave/signing"

// E04-REQ-152: no service of any stack mounts the folder of the signing
// keys nor one of its parents.
func TestNoStackMountsSigningKeys(t *testing.T) {
	files, err := filepath.Glob("compose*.yaml")
	if err != nil || len(files) < 2 {
		t.Fatalf("compose files: %v, %v", files, err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), signingDir) {
			t.Errorf("%s names %s", file, signingDir)
		}
		var stack devStack
		if err := yaml.Unmarshal(data, &stack); err != nil {
			t.Fatal(err)
		}
		for name, service := range stack.Services {
			for _, v := range service.Volumes {
				source, _ := mount(v)
				source = strings.TrimRight(source, "/")
				if strings.HasPrefix(source, "/") && strings.HasPrefix(signingDir+"/", source+"/") {
					t.Errorf("%s: service %s mounts %s, a parent of %s", file, name, source, signingDir)
				}
			}
		}
	}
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
		Permissions map[string]string `yaml:"permissions"`
		Concurrency struct {
			Group  string `yaml:"group"`
			Cancel bool   `yaml:"cancel-in-progress"`
		} `yaml:"concurrency"`
		Steps []struct {
			Uses string            `yaml:"uses"`
			Run  string            `yaml:"run"`
			If   string            `yaml:"if"`
			Env  map[string]string `yaml:"env"`
		} `yaml:"steps"`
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

	chain := []string{"check", "sign", "image", "place", "public", "tag"}
	if len(w.Jobs) != len(chain) {
		t.Errorf("%d jobs, want %v", len(w.Jobs), chain)
	}
	writes := map[string][]string{"image": {"packages"}, "tag": {"contents"}}
	pinned := regexp.MustCompile(`^[a-z0-9-]+/[a-z0-9-]+@[0-9a-f]{40}$`)
	for i, name := range chain {
		job, ok := w.Jobs[name]
		if !ok {
			t.Fatalf("no job %s", name)
		}
		if i > 0 && job.Needs != chain[i-1] {
			t.Errorf("job %s needs %v, want %s", name, job.Needs, chain[i-1])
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
		for _, step := range job.Steps {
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
