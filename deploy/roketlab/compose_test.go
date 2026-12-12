// Package roketlab holds the Compose stacks of the Service. This test checks
// INV-12: every service of every deploy/**/compose*.yaml declares a CPU and a
// memory limit, and the CPU limits of a stack add up to 1 core at most.
package roketlab

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// maxTotalCPUs is the CPU budget of a stack on roketlab (AD-19, CM-3).
const maxTotalCPUs = 1.0

type composeFile struct {
	Services map[string]struct {
		Deploy struct {
			Resources struct {
				Limits struct {
					CPUs   any `yaml:"cpus"`
					Memory any `yaml:"memory"`
				} `yaml:"limits"`
			} `yaml:"resources"`
		} `yaml:"deploy"`
	} `yaml:"services"`
}

var memoryPattern = regexp.MustCompile(`^([0-9]+(\.[0-9]+)?)\s*([bkmgBKMG]|[kmgKMG][bB])?$`)

// checkLimits returns the INV-12 problems of a Compose file, each naming the
// service at fault.
func checkLimits(data []byte) ([]string, error) {
	var f composeFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	if len(f.Services) == 0 {
		return []string{"no service found"}, nil
	}
	names := make([]string, 0, len(f.Services))
	for name := range f.Services {
		names = append(names, name)
	}
	sort.Strings(names)

	var problems []string
	total := 0.0
	for _, name := range names {
		limits := f.Services[name].Deploy.Resources.Limits
		cpus, err := parseCPUs(limits.CPUs)
		if err != nil {
			problems = append(problems, fmt.Sprintf("service %q: deploy.resources.limits.cpus %v", name, err))
		} else {
			total += cpus
		}
		if err := checkMemory(limits.Memory); err != nil {
			problems = append(problems, fmt.Sprintf("service %q: deploy.resources.limits.memory %v", name, err))
		}
	}
	if total > maxTotalCPUs+1e-9 {
		problems = append(problems, fmt.Sprintf("CPU limits add up to %.2f, more than %.2f (%s)",
			total, maxTotalCPUs, strings.Join(names, ", ")))
	}
	return problems, nil
}

func parseCPUs(v any) (float64, error) {
	var cpus float64
	switch x := v.(type) {
	case nil:
		return 0, errors.New("is missing")
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not a number", x)
		}
		cpus = f
	case int:
		cpus = float64(x)
	case float64:
		cpus = x
	default:
		return 0, fmt.Errorf("has an unexpected type %T", v)
	}
	if cpus <= 0 {
		return 0, errors.New("must be positive")
	}
	return cpus, nil
}

func checkMemory(v any) error {
	switch x := v.(type) {
	case nil:
		return errors.New("is missing")
	case string:
		m := memoryPattern.FindStringSubmatch(strings.TrimSpace(x))
		if m == nil {
			return fmt.Errorf("%q is not a size", x)
		}
		if n, _ := strconv.ParseFloat(m[1], 64); n <= 0 {
			return errors.New("must be positive")
		}
	case int:
		if x <= 0 {
			return errors.New("must be positive")
		}
	default:
		return fmt.Errorf("has an unexpected type %T", v)
	}
	return nil
}

func TestComposeFilesDeclareLimits(t *testing.T) {
	var files []string
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if !d.IsDir() && strings.HasPrefix(name, "compose") &&
			(strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml")) {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no compose*.yaml file found under deploy/")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		problems, err := checkLimits(data)
		if err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		for _, p := range problems {
			t.Errorf("%s: %s", file, p)
		}
	}
}

func TestCheckLimitsReportsProblems(t *testing.T) {
	missing := []byte(`
services:
  server:
    image: x
    deploy:
      resources:
        limits:
          cpus: "0.40"
          memory: 256M
  postgres:
    image: y
`)
	problems, err := checkLimits(missing)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(problems, "\n")
	if len(problems) != 2 || !strings.Contains(joined, `service "postgres": deploy.resources.limits.cpus`) ||
		!strings.Contains(joined, `service "postgres": deploy.resources.limits.memory`) {
		t.Errorf("expected cpus and memory problems naming postgres, got:\n%s", joined)
	}

	tooMuch := []byte(`
services:
  a:
    deploy: {resources: {limits: {cpus: "0.60", memory: 128M}}}
  b:
    deploy: {resources: {limits: {cpus: 0.5, memory: 1G}}}
`)
	problems, err = checkLimits(tooMuch)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "add up to 1.10") {
		t.Errorf("expected the CPU total problem, got %v", problems)
	}

	bad := []byte(`
services:
  a:
    deploy: {resources: {limits: {cpus: "lots", memory: "-1M"}}}
`)
	problems, err = checkLimits(bad)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 2 {
		t.Errorf("expected two problems for invalid values, got %v", problems)
	}

	ok := []byte(`
services:
  a:
    deploy: {resources: {limits: {cpus: "0.30", memory: 512M}}}
  b:
    deploy: {resources: {limits: {cpus: "0.70", memory: 256m}}}
`)
	if problems, err := checkLimits(ok); err != nil || len(problems) != 0 {
		t.Errorf("valid stack: problems %v, err %v", problems, err)
	}
}

// devStack is the part of compose.dev.yaml read by
// TestDevStackHasBlobVolumeAndNoMinIO.
type devStack struct {
	Services map[string]struct {
		Image       string `yaml:"image"`
		Environment any    `yaml:"environment"`
		Volumes     []any  `yaml:"volumes"`
	} `yaml:"services"`
	Volumes map[string]any `yaml:"volumes"`
}

// environment returns the value of name in a Compose environment block, in
// its map or list form.
func environment(block any, name string) string {
	switch env := block.(type) {
	case map[string]any:
		if v, ok := env[name]; ok && v != nil {
			return fmt.Sprint(v)
		}
	case []any:
		for _, item := range env {
			if s, ok := item.(string); ok && strings.HasPrefix(s, name+"=") {
				return strings.TrimPrefix(s, name+"=")
			}
		}
	}
	return ""
}

// mount returns the source and target of a Compose volume entry, in its
// short or long form.
func mount(v any) (source, target string) {
	switch m := v.(type) {
	case string:
		parts := strings.Split(m, ":")
		if len(parts) >= 2 {
			return parts[0], parts[1]
		}
		return "", parts[0]
	case map[string]any:
		return fmt.Sprint(m["source"]), fmt.Sprint(m["target"])
	}
	return "", ""
}

// readOnly reports whether a Compose volume entry is mounted read-only: an
// "ro" option in the mode of its short form, or read_only: true in its long
// form.
func readOnly(v any) bool {
	switch m := v.(type) {
	case string:
		parts := strings.Split(m, ":")
		if len(parts) < 3 {
			return false
		}
		for _, opt := range strings.Split(parts[2], ",") {
			if strings.TrimSpace(opt) == "ro" {
				return true
			}
		}
	case map[string]any:
		ro, _ := m["read_only"].(bool)
		return ro
	}
	return false
}

// Story 4.1: the server reads the signed client binaries from a named
// volume mounted read-only on SYNCSAVE_RELEASES_DIR; the blobs volume
// stays writable.
func TestDevStackHasReadOnlyReleasesVolume(t *testing.T) {
	data, err := os.ReadFile("compose.dev.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var stack devStack
	if err := yaml.Unmarshal(data, &stack); err != nil {
		t.Fatal(err)
	}
	server, ok := stack.Services["server"]
	if !ok {
		t.Fatal("compose.dev.yaml has no server service")
	}
	dir := environment(server.Environment, "SYNCSAVE_RELEASES_DIR")
	if dir != "/var/lib/syncsave/releases" {
		t.Fatalf("server: SYNCSAVE_RELEASES_DIR is %q, want /var/lib/syncsave/releases", dir)
	}
	blobDir := environment(server.Environment, "SYNCSAVE_BLOB_DIR")
	mounts := 0
	for _, v := range server.Volumes {
		source, target := mount(v)
		switch target {
		case dir:
			mounts++
			if _, named := stack.Volumes[source]; !named {
				t.Errorf("server: %s is mounted from %q, not from a named volume", dir, source)
			}
			if !readOnly(v) {
				t.Errorf("server: %s is not mounted read-only: %v", dir, v)
			}
		case blobDir:
			if readOnly(v) {
				t.Errorf("server: the blobs volume %s is read-only: %v", blobDir, v)
			}
		}
	}
	if mounts != 1 {
		t.Errorf("server: %d volumes mounted on SYNCSAVE_RELEASES_DIR %s, want 1", mounts, dir)
	}
}

func TestReadOnly(t *testing.T) {
	for _, c := range []struct {
		v    any
		want bool
	}{
		{"releases:/var/lib/syncsave/releases:ro", true},
		{"releases:/var/lib/syncsave/releases:ro,z", true},
		{"releases:/var/lib/syncsave/releases:rw", false},
		{"releases:/var/lib/syncsave/releases", false},
		{"/var/lib/syncsave/releases", false},
		{map[string]any{"source": "releases", "target": "/r", "read_only": true}, true},
		{map[string]any{"source": "releases", "target": "/r"}, false},
		{42, false},
	} {
		if got := readOnly(c.v); got != c.want {
			t.Errorf("readOnly(%v) = %v, want %v", c.v, got, c.want)
		}
	}
}

// INV-12, OQ-29: the server keeps its Version archives in a named volume
// mounted on SYNCSAVE_BLOB_DIR, and no stack runs MinIO.
func TestDevStackHasBlobVolumeAndNoMinIO(t *testing.T) {
	data, err := os.ReadFile("compose.dev.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var stack devStack
	if err := yaml.Unmarshal(data, &stack); err != nil {
		t.Fatal(err)
	}
	server, ok := stack.Services["server"]
	if !ok {
		t.Fatal("compose.dev.yaml has no server service")
	}
	dir := environment(server.Environment, "SYNCSAVE_BLOB_DIR")
	if dir == "" {
		t.Fatal("server: SYNCSAVE_BLOB_DIR is not set")
	}
	mounted := false
	for _, v := range server.Volumes {
		source, target := mount(v)
		if target != dir {
			continue
		}
		if _, named := stack.Volumes[source]; !named {
			t.Errorf("server: %s is mounted from %q, not from a named volume", dir, source)
		}
		mounted = true
	}
	if !mounted {
		t.Errorf("server: no volume is mounted on SYNCSAVE_BLOB_DIR %s", dir)
	}

	err = filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasPrefix(d.Name(), "compose") ||
			!(strings.HasSuffix(d.Name(), ".yaml") || strings.HasSuffix(d.Name(), ".yml")) {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var f devStack
		if err := yaml.Unmarshal(data, &f); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for name, s := range f.Services {
			if strings.Contains(strings.ToLower(name), "minio") || strings.Contains(strings.ToLower(s.Image), "minio") {
				t.Errorf("%s: service %q runs MinIO (OQ-29: file driver only)", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// prodStack is the part of compose.yaml read by TestProductionStack.
type prodStack struct {
	Name     string `yaml:"name"`
	Services map[string]struct {
		Image         string `yaml:"image"`
		ContainerName string `yaml:"container_name"`
		Environment   any    `yaml:"environment"`
		Ports         []any  `yaml:"ports"`
		Networks      any    `yaml:"networks"`
		Labels        any    `yaml:"labels"`
		Healthcheck   struct {
			Test any `yaml:"test"`
		} `yaml:"healthcheck"`
		Deploy struct {
			Resources struct {
				Limits struct {
					CPUs any `yaml:"cpus"`
				} `yaml:"limits"`
			} `yaml:"resources"`
		} `yaml:"deploy"`
	} `yaml:"services"`
	Networks map[string]struct {
		External bool `yaml:"external"`
		Internal bool `yaml:"internal"`
	} `yaml:"networks"`
}

// prodCPUBudget is the CPU left to syncsave-server and syncsave-postgres:
// 0.10 core stays for syncsave-backup (E02) and 0.20 in reserve (AD-19).
const prodCPUBudget = 0.70

// names returns the keys of a Compose list or map, such as networks.
func names(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			out = append(out, fmt.Sprint(item))
		}
	case map[string]any:
		for k := range x {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// label returns the value of a Compose label, in its list or map form.
func label(labels any, key string) string {
	switch x := labels.(type) {
	case []any:
		for _, item := range x {
			if s, ok := item.(string); ok && strings.HasPrefix(s, key+"=") {
				return strings.TrimPrefix(s, key+"=")
			}
		}
	case map[string]any:
		if v, ok := x[key]; ok && v != nil {
			return fmt.Sprint(v)
		}
	}
	return ""
}

// E01-REQ-27 to E01-REQ-30, INV-10, INV-12: the roketlab stack runs the
// GHCR image behind Traefik only, Postgres on the internal network alone,
// without any published port, within 0.70 core.
func TestProductionStack(t *testing.T) {
	data, err := os.ReadFile("compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var stack prodStack
	if err := yaml.Unmarshal(data, &stack); err != nil {
		t.Fatal(err)
	}
	if stack.Name != "syncsave" {
		t.Errorf("stack name %q, want syncsave", stack.Name)
	}
	if got := names(mapKeys(stack.Services)); strings.Join(got, ",") != "syncsave-postgres,syncsave-server" {
		t.Fatalf("services %v, want syncsave-postgres and syncsave-server", got)
	}

	total := 0.0
	for name, s := range stack.Services {
		if s.ContainerName != name {
			t.Errorf("%s: container_name %q, want %q (unique on the shared proxy network)", name, s.ContainerName, name)
		}
		if len(s.Ports) != 0 {
			t.Errorf("%s: publishes ports %v; Traefik is the only way in", name, s.Ports)
		}
		if s.Healthcheck.Test == nil {
			t.Errorf("%s: no healthcheck", name)
		}
		cpus, err := parseCPUs(s.Deploy.Resources.Limits.CPUs)
		if err != nil {
			t.Errorf("%s: cpus %v", name, err)
		}
		total += cpus
	}
	if total > prodCPUBudget+1e-9 {
		t.Errorf("CPU limits add up to %.2f, more than %.2f", total, prodCPUBudget)
	}

	internal, ok := stack.Networks["syncsave-internal"]
	if !ok || !internal.Internal {
		t.Errorf("network syncsave-internal must exist with internal: true, got %+v", internal)
	}
	if proxy, ok := stack.Networks["proxy"]; !ok || !proxy.External {
		t.Errorf("network proxy must be external, got %+v", proxy)
	}

	pg := stack.Services["syncsave-postgres"]
	if got := names(pg.Networks); strings.Join(got, ",") != "syncsave-internal" {
		t.Errorf("syncsave-postgres: networks %v, want syncsave-internal only", got)
	}

	server := stack.Services["syncsave-server"]
	if !strings.HasPrefix(server.Image, "ghcr.io/roketag33/syncsave-server:") {
		t.Errorf("syncsave-server: image %q is not the GHCR image", server.Image)
	}
	if got := names(server.Networks); strings.Join(got, ",") != "proxy,syncsave-internal" {
		t.Errorf("syncsave-server: networks %v, want proxy and syncsave-internal", got)
	}
	for _, name := range []string{"SYNCSAVE_TRUSTED_PROXIES", "SYNCSAVE_PUBLIC_URL"} {
		v := environment(server.Environment, name)
		if v == "" || !strings.Contains(v, ":?") {
			t.Errorf("syncsave-server: %s is %q, want a required value (${...:?...})", name, v)
		}
	}
	if v := environment(server.Environment, "SYNCSAVE_PUBLIC_URL"); !strings.HasPrefix(v, "https://") {
		t.Errorf("syncsave-server: SYNCSAVE_PUBLIC_URL %q is not https", v)
	}

	const router = "traefik.http.routers.syncsave."
	for key, want := range map[string]string{
		"traefik.enable":            "true",
		"traefik.docker.network":    "proxy",
		router + "entrypoints":      "websecure",
		router + "tls":              "true",
		router + "tls.certresolver": "le",
		"traefik.http.services.syncsave.loadbalancer.server.port": "8080",
	} {
		if got := label(server.Labels, key); got != want {
			t.Errorf("syncsave-server: label %s = %q, want %q", key, got, want)
		}
	}
	rule := label(server.Labels, router+"rule")
	for _, part := range []string{"Host(`${SYNCSAVE_HOST}`)", "!Path(`/healthz`)", "!Path(`/readyz`)", "!Path(`/metrics`)"} {
		if !strings.Contains(rule, part) {
			t.Errorf("syncsave-server: router rule %q lacks %s", rule, part)
		}
	}
}

func mapKeys[V any](m map[string]V) map[string]any {
	out := make(map[string]any, len(m))
	for k := range m {
		out[k] = nil
	}
	return out
}
