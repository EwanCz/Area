// Package migrations tells which migrations this build of the back end expects
// the database to have. The migrations themselves are the .sql files of this
// folder, applied by the migrate service; Atlas ignores this Go file.
package migrations

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
)

// sum is atlas.sum, which Atlas keeps up to date with `atlas migrate hash`: it
// lists every migration file of the folder, so it cannot disagree with it.
//
//go:embed atlas.sum
var sum string

// files holds the migration files, so a test can create the tables in a
// database of its own without Atlas.
//
//go:embed *.sql
var files embed.FS

// SQL returns the content of every migration file, in the order Atlas applies
// them (the order of the file names).
func SQL() ([]string, error) {
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, err
	}
	contents := make([]string, len(names))
	for i, name := range names {
		b, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		contents[i] = string(b)
	}
	return contents, nil
}

// Versions returns the version of every migration of this build, in the order
// Atlas applies them (the order of the file names). A folder without migration
// gives no version.
func Versions() ([]string, error) {
	return parseVersions(sum)
}

// parseVersions reads the content of an atlas.sum: a first line "h1:<hash>",
// then one line "<file name>.sql h1:<hash>" per migration. The version of a
// migration is the part of its file name before the first underscore.
func parseVersions(sum string) ([]string, error) {
	lines := strings.Split(strings.TrimSpace(sum), "\n")
	if !strings.HasPrefix(lines[0], "h1:") {
		return nil, fmt.Errorf("atlas.sum: the first line %q is not a directory hash", lines[0])
	}
	versions := make([]string, 0, len(lines)-1)
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) != 2 || !strings.HasPrefix(fields[1], "h1:") {
			return nil, fmt.Errorf("atlas.sum: the line %q is not \"<file>.sql h1:<hash>\"", line)
		}
		name, ok := strings.CutSuffix(fields[0], ".sql")
		if !ok {
			return nil, fmt.Errorf("atlas.sum: %q is not a .sql file", fields[0])
		}
		version, _, _ := strings.Cut(name, "_")
		if version == "" {
			return nil, fmt.Errorf("atlas.sum: %q has no version before its underscore", fields[0])
		}
		versions = append(versions, version)
	}
	return versions, nil
}
