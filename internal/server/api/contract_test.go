package api_test

import (
	"testing"

	"github.com/roketag33/syncsave/internal/contracttest"
	"github.com/roketag33/syncsave/internal/server/api"
)

// Contracts (AD-23): every registered /v1 route is in the OpenAPI file, and
// the file describes no other route.
func TestOpenAPIDescribesRoutes(t *testing.T) {
	var routes []contracttest.Route
	for _, r := range api.Routes() {
		routes = append(routes, contracttest.Route{Method: r.Method, Path: r.Path})
	}
	contracttest.CheckOpenAPI(t, "../../../contracts/openapi/syncsave-v1.yaml", routes)
}
