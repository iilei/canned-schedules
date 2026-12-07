package editorkit

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/iilei/canned-schedules/internal/config"
)

const onCall = `[{"id":"Nobody","display-name":"Nobody"},{"id":"Team-EU","display-name":"Team EU"},` +
	`{"id":"Team-US","display-name":"Team US"}]`

func load(t *testing.T, overrides ...config.Override) *config.Config {
	t.Helper()

	cfg, diags := config.Load(overrides)
	if diags.HasErrors() {
		t.Fatal(diags)
	}

	return cfg
}

func TestFilesAreDeterministicAndStamped(t *testing.T) {
	t.Parallel()

	cfg := load(t)

	a, err := Files(cfg, "1.2.3")
	if err != nil {
		t.Fatal(err)
	}

	b, err := Files(cfg, "1.2.3")
	if err != nil {
		t.Fatal(err)
	}

	digest, _ := cfg.Digest()

	for name, data := range a {
		if !bytes.Equal(data, b[name]) {
			t.Errorf("%s differs between two runs", name)
		}

		// Every text file names the tool version and the config, so a kit can be traced to what made it.
		if strings.HasSuffix(name, ".vsix") || strings.HasSuffix(name, "language-configuration.json") {
			continue
		}

		if !strings.Contains(string(data), "1.2.3") || !strings.Contains(string(data), digest) {
			t.Errorf("%s: no stamp", name)
		}
	}

	if got := string(a["VERSION"]); got != "canned-schedules 1.2.3\nconfig "+digest+"\n" {
		t.Errorf("VERSION = %q", got)
	}
}

func TestVSIXHoldsTheUnpackedExtension(t *testing.T) {
	t.Parallel()

	kit, err := Files(load(t), "1.2.3")
	if err != nil {
		t.Fatal(err)
	}

	zr, err := zip.NewReader(bytes.NewReader(kit["canned-schedules.vsix"]), int64(len(kit["canned-schedules.vsix"])))
	if err != nil {
		t.Fatal(err)
	}

	var names []string

	for _, f := range zr.File {
		names = append(names, f.Name)

		rest, ok := strings.CutPrefix(f.Name, "extension/")
		if !ok {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}

		data, _ := io.ReadAll(rc)
		_ = rc.Close()

		if !bytes.Equal(data, kit["vscode/"+rest]) {
			t.Errorf("%s differs from vscode/%s", f.Name, rest)
		}
	}

	want := []string{
		"[Content_Types].xml", "extension.vsixmanifest", "extension/README.md", "extension/extension.js",
		"extension/package.json", "extension/syntaxes/canned-schedule.injection.tmLanguage.json",
	}
	if !slices.Equal(names, want) {
		t.Errorf("entries %v, want %v", names, want)
	}

	if !strings.Contains(string(kit["vscode/package.json"]), `"version": "1.2.3"`) {
		t.Error("the extension doesn't carry the tool's version")
	}

	// Restricted Mode disables extensions that don't declare support, grammar included: a fresh clone of a catalog
	// would show no colours.
	var pkg struct {
		Capabilities struct {
			UntrustedWorkspaces struct {
				Supported bool `json:"supported"`
			} `json:"untrustedWorkspaces"`
			VirtualWorkspaces bool `json:"virtualWorkspaces"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(kit["vscode/package.json"], &pkg); err != nil {
		t.Fatal(err)
	}

	if !pkg.Capabilities.UntrustedWorkspaces.Supported || !pkg.Capabilities.VirtualWorkspaces {
		t.Errorf("capabilities %+v, want untrusted and virtual workspaces supported", pkg.Capabilities)
	}
}

func TestStatesComeFromTheConfig(t *testing.T) {
	t.Parallel()

	kit, err := Files(load(t, config.Override{Path: "states", Value: onCall}), "1.2.3")
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{
		"nano/canned-schedule.nanorc", "textmate/syntaxes/canned-schedule.tmLanguage.json",
		"vscode/syntaxes/canned-schedule.injection.tmLanguage.json", "vscode/extension.js", "README.md",
	} {
		s := string(kit[name])
		if !strings.Contains(s, "Team-EU") || !strings.Contains(s, "Nobody") {
			t.Errorf("%s: the config's states are missing", name)
		}

		if strings.Contains(s, "Medium") || strings.Contains(s, "Maximum") {
			t.Errorf("%s: a built-in state is left although the config replaced the list", name)
		}
	}

	if !strings.Contains(string(kit["vscode/syntaxes/canned-schedule.injection.tmLanguage.json"]),
		StateScope(1)) {
		t.Error("no scope for the second state")
	}
}

func TestNanoBarsBlendTheDarkColours(t *testing.T) {
	t.Parallel()

	rc := string(nanorc(load(t), "stamp"))

	// The built-in dark colours over the dark background, as the ASCII preview's cells show them; black or white
	// text, whichever contrasts more.
	for _, want := range []string{
		`icolor bold,#fff,#446 start="^>[[:blank:]]*\[!(SCHEDULE)-(STATE|BASE)\][[:blank:]]+Off[[:blank:]]*$"`,
		`icolor bold,#000,#98d start=`, `icolor bold,#000,#87c start=`, `icolor bold,#fff,#64b start=`,
		`icolor bold,#000,#ccc start="^>[[:blank:]]*\[!(SCHEDULE)-(META)\]"`,
		`color bold,lime "\<(MON|TUE|WED|THU|FRI|SAT|SUN)\>"`,
		`color sky "[[:blank:]]-[[:blank:]]+(schema-version|x-[a-z0-9-]+)[[:blank:]]*:"`,
	} {
		if !strings.Contains(rc, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestNanoMarksBrokenRanges(t *testing.T) {
	t.Parallel()

	rc := string(nanorc(load(t), "stamp"))

	// A list item that starts with a time turns red, a well-formed range goes back to normal, and the range colours
	// paint on top of both, so only what they don't paint stays red. Order matters: later rules win in nano.
	order := []string{
		`color normal "[[:blank:]].*"`,
		"color bold,white,red \"[-*+][[:blank:]]+`?[0-9].*\"",
		"color normal \"[-*+][[:blank:]]+`([01]?[0-9]|2[0-3]):[0-5][0-9]`[[:blank:]]+to[[:blank:]]+",
		"color peach \"`([01]?[0-9]|2[0-3]):[0-5][0-9]`\"",
		"color bold,white,red \"`24:00`\"",
	}

	at := -1

	for _, want := range order {
		i := strings.Index(rc, want)
		if i < 0 {
			t.Fatalf("missing %q", want)
		}

		if i <= at {
			t.Errorf("%q comes too early", want)
		}

		at = i
	}
}

func TestMetaKeysComeFromTheSchema(t *testing.T) {
	t.Parallel()

	key, err := metaKeyPattern()
	if err != nil {
		t.Fatal(err)
	}

	if want := `(?:x-[a-z0-9](?:-?[a-z0-9]){0,39})|schema-version`; key != want {
		t.Errorf("key pattern %q, want %q", key, want)
	}
}

func TestExtVersion(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{"0.3.8": "0.3.8", "v0.3.8": "0.3.8", "dev": "0.0.0", "1.0.0-rc.1": "1.0.0-rc.1"} {
		if got := extVersion(in); got != want {
			t.Errorf("extVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPageCSSFollowsTheConfigAndTheTheme(t *testing.T) {
	t.Parallel()

	css := PageCSS(load(t, config.Override{
		Path:  "representation.styles.states[1]",
		Value: `{"symbol": ":", "color": {"light": "#11223344", "dark": "#55667788"}}`,
	}))

	for _, want := range []string{
		".cm-editor .cs-bar.state-1 { background-color: #11223344; }",
		`:root[data-theme="dark"] .cm-editor .cs-bar.state-1 { background-color: #55667788; }`,
		`@media (prefers-color-scheme: dark) { :root[data-theme="system"] .cm-editor .cs-bar.state-1 { background-color: #55667788; } }`,
		".cm-editor .cs-bar.state-3 {",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("missing %q in\n%s", want, css)
		}
	}
}
