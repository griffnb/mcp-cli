package cli

import "testing"

func TestParseCallArgs(t *testing.T) {
	cases := []struct {
		args                 []string
		server, tool, inline string
		wantErr              bool
	}{
		{args: []string{"srv", "tool", `{"a":1}`}, server: "srv", tool: "tool", inline: `{"a":1}`},
		{args: []string{"srv", "tool"}, server: "srv", tool: "tool"},
		{args: []string{"srv/tool", `{"a":1}`}, server: "srv", tool: "tool", inline: `{"a":1}`},
		{args: []string{"srv/tool"}, server: "srv", tool: "tool"},
		{args: []string{"srv"}, wantErr: true},  // no tool
		{args: []string{"srv/"}, wantErr: true}, // empty tool
	}
	for _, c := range cases {
		s, tl, in, err := parseCallArgs(c.args)
		if c.wantErr {
			if err == nil {
				t.Errorf("parseCallArgs(%v): expected error", c.args)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseCallArgs(%v): %v", c.args, err)
			continue
		}
		if s != c.server || tl != c.tool || in != c.inline {
			t.Errorf("parseCallArgs(%v) = (%q,%q,%q), want (%q,%q,%q)", c.args, s, tl, in, c.server, c.tool, c.inline)
		}
	}
}
