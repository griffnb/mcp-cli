package glob

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"*", "anything", true},
		{"get-*", "get-sum", true},
		{"get-*", "set-sum", false},
		{"**", "a/b/c", true},
		{"read_?", "read_x", true},
		{"read_?", "read_xy", false},
		{"ECHO", "echo", true}, // case-insensitive
		{"a*c", "abc", true},
		{"a*c", "ABXC", true},
		{"file.txt", "file.txt", true},
		{"file.txt", "fileXtxt", false}, // dot is literal
	}
	for _, c := range cases {
		if got := Match(c.pattern, c.name); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}
