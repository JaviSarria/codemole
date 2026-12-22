package desktop

import (
	"strings"
	"testing"
)

func TestTemplatesAndArgumentGeneration(t *testing.T) {
	state := NewState()
	if got := len(Templates); got != 7 {
		t.Fatalf("template count = %d, want 7", got)
	}
	cases := []struct {
		index int
		lang  string
		mode  Mode
		want  []string
	}{
		{1, "java", Endpoint, []string{"--lang", "java", "--endpoint", "/api/users", "--path", "src"}},
		{2, "java", Function, []string{"--lang", "java", "--funcion", "getUserById", "--clase", "UserController", "--paquete", "com.example.users", "--path", "src"}},
		{3, "python", Endpoint, []string{"--lang", "python", "--endpoint", "/items/{id}", "--path", "src"}},
		{4, "python", Function, []string{"--lang", "python", "--funcion", "get_item", "--clase", "ItemService", "--modulo", "services.items", "--path", "src"}},
		{5, "go", Endpoint, []string{"--lang", "go", "--endpoint", "/health", "--path", "src"}},
		{6, "go", Function, []string{"--lang", "go", "--funcion", "GetHealth", "--modulo", "handlers", "--path", "src"}},
	}
	for _, tc := range cases {
		t.Run(Templates[tc.index], func(t *testing.T) {
			state.ApplyTemplate(tc.index)
			state.Path = " src "
			if state.Language != tc.lang || state.Mode != tc.mode {
				t.Fatalf("template state = (%q, %v), want (%q, %v)", state.Language, state.Mode, tc.lang, tc.mode)
			}
			if got := state.BuildArgs(); !equal(got, tc.want) {
				t.Fatalf("BuildArgs() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestValidationPreservesRequiredFields(t *testing.T) {
	cases := []struct {
		name  string
		state State
		want  int
	}{
		{"empty", NewState(), 2},
		{"valid endpoint", State{Language: "go", Mode: Endpoint, EndpointValue: "/health", Path: "."}, 0},
		{"Java function missing fields", State{Language: "java", Mode: Function, FunctionValue: "f", Path: "."}, 2},
		{"Python function missing fields", State{Language: "python", Mode: Function, FunctionValue: "f", Path: "."}, 2},
		{"Go function missing module", State{Language: "go", Mode: Function, FunctionValue: "f", Path: "."}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(tc.state.Validate()); got != tc.want {
				t.Fatalf("validation errors = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestStreamOutputPreservesLongLinesAndPrefixesStderr(t *testing.T) {
	input := strings.Repeat("x", 2*1024*1024) + "\r\nlast line"
	var got []string
	if err := StreamOutput(strings.NewReader(input), "[stderr] ", func(line string) { got = append(got, line) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "[stderr] "+strings.Repeat("x", 2*1024*1024) || got[1] != "[stderr] last line" {
		t.Fatalf("streamed output lengths/content unexpected: %d entries", len(got))
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
