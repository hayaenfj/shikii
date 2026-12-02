package store

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// EscapePattern makes s match only itself in a pattern of GlobIn (filepath.Match): the characters it reads as pattern are escaped.
func EscapePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(s)
}

// GlobIn lists the files of dir whose names match pattern (a pattern for one name, as filepath.Match reads it), as paths under dir in
// name order. It is filepath.Glob for a folder that is a plain path: filepath.Glob reads the whole path as a pattern, so a project kept in
// a folder with [ or \ in its name (proj[1]/.shikii) matched nothing (or was a syntax error), and shikii status said "no records" and gc
// removed nothing; a name with only * or ? matched itself, so it worked by chance.
// A folder that cannot be read lists nothing, as Glob does. A name that is part of the pattern (a spec id in "<id>-v*.yaml") goes
// through EscapePattern. No code calls filepath.Glob: TestNoCodeCallsFilepathGlob fails when one does.
func GlobIn(dir, pattern string) ([]string, error) {
	if _, err := filepath.Match(pattern, ""); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	var out []string
	for _, e := range entries {
		if ok, _ := filepath.Match(pattern, e.Name()); ok {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}
