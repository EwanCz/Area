package migrations

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestParseVersions(t *testing.T) {
	const hash = "h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="
	tests := []struct {
		name string
		sum  string
		want []string
	}{
		{"an empty folder has only the directory hash", hash + "\n", []string{}},
		{"one migration", hash + "\n20261202000001_users.sql h1:aaa=\n", []string{"20261202000001"}},
		{
			"two migrations, in file order",
			hash + "\n20261202000001_users.sql h1:aaa=\n20261203000001_workflows.sql h1:bbb=\n",
			[]string{"20261202000001", "20261203000001"},
		},
		{"a name without underscore is its own version", hash + "\n7.sql h1:aaa=\n", []string{"7"}},
		{"no final newline", hash + "\n1_a.sql h1:aaa=", []string{"1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseVersions(tt.sum)
			if err != nil {
				t.Fatalf("parseVersions: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("versions = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestParseVersionsRefusesAMalformedFile(t *testing.T) {
	tests := map[string]string{
		"empty file":                    "",
		"no directory hash":             "1_a.sql h1:aaa=\n",
		"a line without hash":           "h1:x=\n1_a.sql\n",
		"a line with a third field":     "h1:x=\n1_a.sql h1:aaa= extra\n",
		"a file that is not .sql":       "h1:x=\n1_a.txt h1:aaa=\n",
		"a name starting by underscore": "h1:x=\n_a.sql h1:aaa=\n",
	}
	for name, sum := range tests {
		t.Run(name, func(t *testing.T) {
			if got, err := parseVersions(sum); err == nil {
				t.Fatalf("parseVersions gave %#v, want an error", got)
			}
		})
	}
}

// The embedded atlas.sum must list exactly the .sql files of the folder: a
// migration added without `atlas migrate hash` would otherwise be applied by
// Atlas and never expected by the back end, or the other way round.
func TestVersionsMatchTheSQLFilesOfTheFolder(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{}
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".sql"); ok {
			version, _, _ := strings.Cut(name, "_")
			want = append(want, version)
		}
	}
	got, err := Versions()
	if err != nil {
		t.Fatalf("Versions: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("atlas.sum lists %#v but the folder has %#v: run `atlas migrate hash --dir file://migrations`", got, want)
	}
}
