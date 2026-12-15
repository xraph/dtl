package slug

import "testing"

func TestGenerate(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Hello World", "hello-world"},
		{"  Pump_A / Stage.2 -- Test  ", "pump-a-stage-2-test"},
		{"!!!", "untitled"},
		{"", "untitled"},
		{"already-slug-123", "already-slug-123"},
	}
	for _, tc := range cases {
		if got := Generate(tc.in); got != tc.want {
			t.Errorf("Generate(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
