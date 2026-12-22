package finder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindEndpointsAcrossOwnedLanguageFixtures(t *testing.T) {
	cases := []struct {
		lang, file, source, endpoint, class, method string
		line                                        int
	}{
		{"java", "Controller.java", "@RequestMapping(\"/api\")\nclass UserController {\n @GetMapping(\"/users\")\n public User list() {}\n}\n", "/api/users", "UserController", "list", 4},
		{"python", "routes.py", "@app.get(\"/users\")\ndef list_users():\n    pass\n", "/users", "routes", "list_users", 2},
		{"go", "routes.go", "package api\nfunc routes() {\n r.GET(\"/health\", h.GetHealth)\n}\nfunc (h *Handler) GetHealth() {}\n", "/health", "Handler", "GetHealth", 5},
	}
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, tc.file), []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := FindEndpoint(tc.lang, tc.endpoint, root)
			if err != nil {
				t.Fatal(err)
			}
			if got.Class != tc.class || got.Method != tc.method || got.Line != tc.line {
				t.Fatalf("entry = %+v", got)
			}
		})
	}
}

func TestFindFunctionModesAcrossOwnedLanguageFixtures(t *testing.T) {
	cases := []struct{ lang, file, source, name, class, scope string }{
		{"java", "src/UserService.java", "package users;\nclass UserService {\n public User load() { return null; }\n}", "load", "UserService", "users"},
		{"python", "services.py", "class UserService:\n    def load(self):\n        pass\n", "load", "UserService", "services"},
		{"go", filepath.Join("handlers", "handlers.go"), "package handlers\nfunc GetHealth() {}\n", "GetHealth", "", "handlers"},
	}
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, tc.file)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := FindFunction(tc.lang, tc.name, tc.class, tc.scope, root)
			if err != nil {
				t.Fatal(err)
			}
			if got.Method != tc.name || got.Class == "" {
				t.Fatalf("entry = %+v", got)
			}
		})
	}
}

func TestPythonFunctionModeSelectsRequestedClass(t *testing.T) {
	root := t.TempDir()
	data := "class Other:\n    def load(self): pass\n\nclass Wanted:\n    def load(self): pass\n"
	if err := os.WriteFile(filepath.Join(root, "services.py"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := FindFunction("python", "load", "Wanted", "services", root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Line != 5 {
		t.Fatalf("selected line %d, want 5", got.Line)
	}
}

func TestGinEndpointReportsHandlerDefinitionFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "routes.go"), []byte("package api\nfunc routes() { r.GET(\"/health\", h.GetHealth) }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "handlers.go"), []byte("package api\nfunc (h *Handler) GetHealth() {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := FindEndpoint("go", "/health", root)
	if err != nil {
		t.Fatal(err)
	}
	if got.File != "handlers.go" || got.Line != 2 {
		t.Fatalf("entry = %+v", got)
	}
}

func TestGinEndpointIncludesNestedGroupPrefixes(t *testing.T) {
	groups := map[string]groupPrefix{"v1": {parent: "r", prefix: "/api"}, "users": {parent: "v1", prefix: "/users"}}
	if got := ginFullPath("users", "/health", groups); got != "/api/users/health" {
		t.Fatalf("full path = %q", got)
	}
	root := t.TempDir()
	files := map[string]string{
		"routes.go":   "package api\nfunc routes() { v1 := r.Group(\"/api\"); users := v1.Group(\"/users\"); users.GET(\"/health\", h.GetHealth) }\n",
		"handlers.go": "package api\nfunc (h *Handler) GetHealth() {}\n",
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := FindEndpoint("go", "/api/users/health", root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Method != "GetHealth" {
		t.Fatalf("entry = %+v", got)
	}
}

func TestEndpointRouteMatchingPreservesLanguageSpecificSuffixAndWildcardRules(t *testing.T) {
	cases := []struct {
		lang, want, have string
		match            bool
	}{
		{"java", "/users/{id}", "/api/users/{id}", true},
		{"java", "/api/users/123", "/api/users/{id}", true},
		{"python", "/users/{id}", "/api/users/{id}", true},
		{"go", "/api/users/123", "/api/users/:id", true},
		{"go", "/users/123", "/api/users/:id", true},
		{"python", "/api/users", "/users", false},
	}
	for _, tc := range cases {
		t.Run(tc.lang+tc.want, func(t *testing.T) {
			if got := routeMatches(tc.lang, tc.want, tc.have); got != tc.match {
				t.Fatalf("routeMatches()=%v, want %v", got, tc.match)
			}
		})
	}
}
