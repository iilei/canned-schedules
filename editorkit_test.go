package cannedschedules_test

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	cs "github.com/iilei/canned-schedules"
	"github.com/iilei/canned-schedules/internal/diag"
)

var onCall = []cs.ConfigOverride{{
	Path:  "states",
	Value: `[{"id":"Nobody","display-name":"Nobody"},{"id":"Team-EU","display-name":"Team EU"}]`,
}}

// The library's kit is the CLI's, byte for byte, for the same version and config.
func TestEditorKitMatchesTheCLI(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("needs go to build the CLI")
	}

	dir := t.TempDir()
	cmd := exec.CommandContext(
		t.Context(),
		"go",
		"run",
		"-ldflags",
		"-X main.version=9.8.7",
		"./cmd/canned-schedules",
		"editor-kit",
		"--output-dir",
		dir,
		"--set-config-at",
		onCall[0].Path,
		"--set-config-value",
		onCall[0].Value,
	)

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	files, diags, err := cs.EditorKit(&cs.Options{Config: onCall}, "9.8.7")
	if err != nil || len(diags) != 0 {
		t.Fatalf("err %v, diagnostics %v", err, diags)
	}

	var written []string

	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		rel, _ := filepath.Rel(dir, path)
		written = append(written, filepath.ToSlash(rel))

		got, err := os.ReadFile(path)
		if err == nil && !bytes.Equal(got, files[filepath.ToSlash(rel)]) {
			t.Errorf("%s differs from the CLI's", rel)
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := slices.Sorted(maps.Keys(files)); !slices.Equal(slices.Sorted(slices.Values(written)), want) {
		t.Errorf("the CLI wrote %v, the library has %v", written, want)
	}
}

func TestEditorKitVersion(t *testing.T) {
	t.Parallel()

	files, _, err := cs.EditorKit(nil, "0.3.9")
	if err != nil {
		t.Fatal(err)
	}

	for in, want := range map[string]string{
		string(files["VERSION"]):          "0.3.9",
		"canned-schedules dev\n":          "dev",
		"canned-schedules 1.2.3-rc.1\r\n": "1.2.3-rc.1",
		"canned-schedules v1.2.3\n":       "",
		"canned-schedules 1.2\n":          "",
		"something else 1.2.3\n":          "",
		"":                                "",
	} {
		if got := cs.EditorKitVersion([]byte(in)); got != want {
			t.Errorf("EditorKitVersion(%q) = %q, want %q", in, got, want)
		}
	}

	if _, _, err := cs.EditorKit(nil, "1.2.3\n# injected"); !errors.Is(err, cs.ErrInvalidOptions) {
		t.Errorf("a version that is no release: err = %v", err)
	}

	again, _, _ := cs.EditorKit(nil, "0.3.9")
	if !maps.EqualFunc(files, again, bytes.Equal) {
		t.Error("the same version and config must give the same files")
	}
}

func TestEditorKitConfigProblems(t *testing.T) {
	t.Parallel()

	files, diags, err := cs.EditorKit(&cs.Options{Config: []cs.ConfigOverride{{Path: "states", Value: "[]"}}}, "")
	if err != nil || files != nil || len(diags) == 0 || diags[0].Code != diag.CodeConfigSchema {
		t.Errorf("files %d, diagnostics %v, err %v", len(files), diags, err)
	}
}
