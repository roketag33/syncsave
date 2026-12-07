// Package contracttest compares the routes a handler registers with the
// routes its OpenAPI contract describes (contracts/openapi,
// contracts/localapi).
package contracttest

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var httpMethods = map[string]bool{
	"get": true, "put": true, "post": true, "delete": true,
	"options": true, "head": true, "patch": true, "trace": true,
}

// Route is a method and an OpenAPI path.
type Route struct {
	Method string
	Path   string
}

func (r Route) String() string { return strings.ToUpper(r.Method) + " " + r.Path }

// CheckOpenAPI fails the test unless the OpenAPI 3.1 file at path describes
// exactly the registered routes: none missing, none extra.
func CheckOpenAPI(t *testing.T, path string, registered []Route) {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatalf("read contract: %v", err)
	}
	var doc struct {
		OpenAPI string                            `yaml:"openapi"`
		Paths   map[string]map[string]interface{} `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.1") {
		t.Errorf("%s: openapi %q, want 3.1.x", path, doc.OpenAPI)
	}
	described := map[string]bool{}
	for p, item := range doc.Paths {
		for method := range item {
			if httpMethods[strings.ToLower(method)] {
				described[Route{Method: method, Path: p}.String()] = true
			}
		}
	}
	wanted := map[string]bool{}
	for _, r := range registered {
		wanted[r.String()] = true
	}
	var missing, extra []string
	for r := range wanted {
		if !described[r] {
			missing = append(missing, r)
		}
	}
	for r := range described {
		if !wanted[r] {
			extra = append(extra, r)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	for _, r := range missing {
		t.Errorf("%s does not describe the registered route %s", path, r)
	}
	for _, r := range extra {
		t.Errorf("%s describes %s, which is not registered", path, r)
	}
}
