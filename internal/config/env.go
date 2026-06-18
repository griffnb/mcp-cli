package config

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// varPattern matches ${VAR_NAME} references.
var varPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// substituteServer expands ${VAR} references across a server's string fields,
// reading values from the process environment. When strict is true, a missing
// variable is an error; otherwise it expands to the empty string.
func substituteServer(s *Server, strict bool) error {
	var missing []string
	sub := func(in string) string {
		return varPattern.ReplaceAllStringFunc(in, func(m string) string {
			name := varPattern.FindStringSubmatch(m)[1]
			val, ok := os.LookupEnv(name)
			if !ok {
				missing = append(missing, name)
			}
			return val
		})
	}

	s.Command = sub(s.Command)
	s.URL = sub(s.URL)
	for i, a := range s.Args {
		s.Args[i] = sub(a)
	}
	for k, v := range s.Env {
		s.Env[k] = sub(v)
	}
	for k, v := range s.Headers {
		s.Headers[k] = sub(v)
	}

	if strict && len(missing) > 0 {
		return fmt.Errorf("server %q: undefined environment variables: %s", s.Name, strings.Join(dedupe(missing), ", "))
	}
	return nil
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := in[:0]
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
