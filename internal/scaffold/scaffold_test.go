package scaffold

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEnvPrefix(t *testing.T) {
	cases := map[string]string{
		"demo":   "DEMO",
		"my-app": "MY_APP",
		"a.b c":  "A_B_C",
		"":       "APP",
	}
	for in, want := range cases {
		if got := envPrefix(in); got != want {
			t.Errorf("envPrefix(%q) = %q, want %q", in, got, want)
		}
	}
	if got := envPrefix("3cool"); !strings.HasSuffix(got, "3COOL") {
		t.Errorf("envPrefix(3cool) = %q, want suffix 3COOL", got)
	}
}

func TestSanitizeIdent(t *testing.T) {
	if got := sanitizeIdent("Pur-chase_9!"); got != "purchase9" {
		t.Errorf("sanitizeIdent = %q", got)
	}
}

func TestParseMethods(t *testing.T) {
	got, err := parseMethods(nil)
	if err != nil || !reflect.DeepEqual(got, []string{"GET"}) {
		t.Fatalf("default: %v %v", got, err)
	}
	got, err = parseMethods([]string{"get", " post ", "GET"})
	if err != nil || !reflect.DeepEqual(got, []string{"GET", "POST"}) {
		t.Fatalf("normalise/dedupe: %v %v", got, err)
	}
	for _, bad := range []string{"OPTIONS", "TRACE", ""} {
		if _, err := parseMethods([]string{bad}); err == nil {
			t.Errorf("parseMethods(%q) should fail", bad)
		}
	}
}

func TestParsePathParams(t *testing.T) {
	names, err := parsePathParams("/a/{id}/b/{code}")
	if err != nil || !reflect.DeepEqual(names, []string{"id", "code"}) {
		t.Fatalf("got %v %v", names, err)
	}
	if names, err = parsePathParams("/files/{path...}"); err != nil || !reflect.DeepEqual(names, []string{"path"}) {
		t.Fatalf("wildcard: %v %v", names, err)
	}
	for _, bad := range []string{"/a?x=1", "/a#f", "/{id}/{id}", "/{rest...}/x", "/x{id}", "/{1bad}"} {
		if _, err := parsePathParams(bad); err == nil {
			t.Errorf("parsePathParams(%q) should fail", bad)
		}
	}
}

// newTestApp scaffolds an app into a temp dir and returns its path.
func newTestApp(t *testing.T, cfg NewAppConfig) string {
	t.Helper()
	cfg.AppName = "demo"
	cfg.ModulePath = "example.com/demo"
	cfg.OutputDir = t.TempDir()
	if err := NewApp(cfg); err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	return filepath.Join(cfg.OutputDir, "demo")
}

func goRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func mustExist(t *testing.T, root string, rels ...string) {
	t.Helper()
	for _, r := range rels {
		if _, err := os.Stat(filepath.Join(root, r)); err != nil {
			t.Errorf("expected %s: %v", r, err)
		}
	}
}

func TestNewAppBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds generated code")
	}
	for name, cfg := range map[string]NewAppConfig{
		"default": {},
		"ui":      {UI: true},
		"jwt":     {AuthKind: "jwt"},
		"session": {AuthKind: "session", RememberMe: true},
		"both":    {AuthKind: "both"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := newTestApp(t, cfg)
			mustExist(t, dir, "main.go", "go.mod", ".env", "routes/routes.go", "task/task.go", "middleware/task.go")
			goRun(t, dir, "build", "./...")
			goRun(t, dir, "vet", "./...")
		})
	}
}

func TestNewAppRefusesExisting(t *testing.T) {
	cfg := NewAppConfig{AppName: "demo", ModulePath: "example.com/demo", OutputDir: t.TempDir()}
	if err := NewApp(cfg); err != nil {
		t.Fatal(err)
	}
	if err := NewApp(cfg); err == nil {
		t.Fatal("second NewApp into same dir should fail")
	}
}

func TestNewRouteBuildsAndExtends(t *testing.T) {
	if testing.Short() {
		t.Skip("builds generated code")
	}
	dir := newTestApp(t, NewAppConfig{})
	base := RouteConfig{AppDir: dir, Module: "purchase", Submodule: "verify", Methods: []string{"GET", "POST"}, BodyKind: "json", ResponseKind: "json"}

	cfg := base
	cfg.Route = "/purchase/verify"
	if _, err := NewRoute(cfg); err != nil {
		t.Fatalf("NewRoute: %v", err)
	}
	mustExist(t, dir, "handlers/purchase/verify", "models/purchase/verify", "services/purchase/verify", "store/purchase/verify")
	goRun(t, dir, "build", "./...")

	// Re-adding the same methods must not duplicate registrations.
	if _, err := NewRoute(cfg); err == nil {
		t.Log("re-adding existing methods was a no-op or reported; build must still pass")
	}
	goRun(t, dir, "build", "./...")

	// A second route in the same package collides unless IdentName is set.
	second := base
	second.Route = "/purchase/new"
	second.Methods = []string{"POST"}
	if _, err := NewRoute(second); err == nil {
		t.Error("expected identifier collision without IdentName")
	}
	second.IdentName = "New"
	if _, err := NewRoute(second); err != nil {
		t.Fatalf("NewRoute with IdentName: %v", err)
	}
	goRun(t, dir, "build", "./...")
}

func TestNewRoutePathParamsAndHTML(t *testing.T) {
	if testing.Short() {
		t.Skip("builds generated code")
	}
	dir := newTestApp(t, NewAppConfig{AuthKind: "jwt"})
	if _, err := NewRoute(RouteConfig{AppDir: dir, Route: "/items/{id}", Module: "items", Methods: []string{"GET", "DELETE"}, BodyKind: "json", ResponseKind: "json", Protected: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewRoute(RouteConfig{AppDir: dir, Route: "/pages/about", Module: "pages", Submodule: "about", Methods: []string{"GET"}, BodyKind: "json", ResponseKind: "html", LayoutKind: "shared"}); err != nil {
		t.Fatal(err)
	}
	goRun(t, dir, "build", "./...")
	goRun(t, dir, "vet", "./...")
}

func TestNewRouteRejectsBadInput(t *testing.T) {
	dir := newTestApp(t, NewAppConfig{})
	for name, cfg := range map[string]RouteConfig{
		"query in route": {Route: "/a?x=1", Module: "a"},
		"options":        {Route: "/a", Module: "a", Methods: []string{"OPTIONS"}},
	} {
		cfg.AppDir = dir
		if cfg.BodyKind == "" {
			cfg.BodyKind = "json"
		}
		if cfg.ResponseKind == "" {
			cfg.ResponseKind = "json"
		}
		if _, err := NewRoute(cfg); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "handlers", "a")); err == nil {
		t.Error("a rejected route must not write files")
	}
}

func TestUpdateIsIdempotent(t *testing.T) {
	dir := newTestApp(t, NewAppConfig{AuthKind: "jwt"})
	first, err := Update(dir)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if len(first.Failed) > 0 {
		t.Fatalf("fresh app should have no failed checks: %+v", first.Failed)
	}
	second, err := Update(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Applied) > 0 {
		t.Errorf("second Update should change nothing, applied: %v", second.Applied)
	}
}
