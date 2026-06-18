// Package glob provides a small case-insensitive glob matcher supporting
// '*' (any run of characters), '**' (same, kept for familiarity), and '?'
// (a single character). It is shared by `grep` and the allowed/disabled
// tool filters so both behave identically.
package glob

import (
	"regexp"
	"strings"
	"sync"
)

var (
	mu    sync.Mutex
	cache = map[string]*regexp.Regexp{}
)

// Match reports whether name matches the glob pattern (case-insensitive).
func Match(pattern, name string) bool {
	return compile(pattern).MatchString(name)
}

// compile converts a glob to an anchored, case-insensitive regexp, memoized.
func compile(pattern string) *regexp.Regexp {
	mu.Lock()
	defer mu.Unlock()
	if re, ok := cache[pattern]; ok {
		return re
	}

	var b strings.Builder
	b.WriteString("(?i)^")
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '*':
			// collapse ** into * — both mean "any run of characters" for the
			// flat tool-name namespace.
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				i++
			}
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")

	re := regexp.MustCompile(b.String())
	cache[pattern] = re
	return re
}
