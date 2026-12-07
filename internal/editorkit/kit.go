// Package editorkit generates editor support for canned schedules from the effective config: a nano syntax file, a
// VS Code extension (a TextMate grammar injected into Markdown, plus the state colours), and a TextMate bundle for
// other editors such as JetBrains IDEs. The directives, weekdays and META keys come from the same definitions the
// parser and the schemas use; the states and their colours from the config, so a catalog's own states are
// highlighted without editing a grammar. Highlighting is never a check: the CLI decides what is valid.
package editorkit

import (
	"archive/zip"
	"bytes"
	_ "embed" // Required for go:embed.
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/iilei/canned-schedules/internal/config"
	"github.com/iilei/canned-schedules/schema"
	"github.com/iilei/canned-schedules/templates"
)

// Names of the extension, identical for every catalog: installing another catalog's kit replaces this one.
const (
	extPublisher = "canned-schedules"
	extName      = "editor-kit"
	vscodeEngine = "^1.75.0"
	// metaBarVSCode is the META block's bar in VS Code, a translucent grey that works on light and dark themes.
	metaBarVSCode = "#80808040"
)

var (
	//go:embed kit/extension.js.tmpl
	extensionTemplate string

	//go:embed kit/README.md.tmpl
	readmeTemplate string

	// semver is the official semver.org pattern; other versions (dev builds) become 0.0.0 in the extension.
	semver = regexp.MustCompile(
		`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)` +
			`(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+([0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`,
	)

	// modified is the timestamp of every entry in the .vsix, so the same input gives the same file.
	modified = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
)

type packageJSON struct {
	Name             string            `json:"name"`
	DisplayName      string            `json:"displayName"`
	Description      string            `json:"description"`
	Version          string            `json:"version"`
	Publisher        string            `json:"publisher"`
	License          string            `json:"license"`
	Engines          map[string]string `json:"engines"`
	Categories       []string          `json:"categories,omitempty"`
	Main             string            `json:"main,omitempty"`
	ActivationEvents []string          `json:"activationEvents,omitempty"`
	Capabilities     *capabilities     `json:"capabilities,omitempty"`
	Contributes      contributes       `json:"contributes"`
}

// capabilities lets VS Code run the extension in Restricted Mode and in virtual workspaces: its script only reads the
// open document and draws decorations (no files, settings or processes). Without it, a freshly cloned catalog opens
// without the grammar too, since Restricted Mode disables the whole extension.
type capabilities struct {
	UntrustedWorkspaces map[string]bool `json:"untrustedWorkspaces"`
	VirtualWorkspaces   bool            `json:"virtualWorkspaces"`
}

type contributes struct {
	Languages []language   `json:"languages,omitempty"`
	Grammars  []grammarRef `json:"grammars"`
}

type language struct {
	ID            string   `json:"id"`
	Configuration string   `json:"configuration"`
	Aliases       []string `json:"aliases"`
	Extensions    []string `json:"extensions"`
}

type grammarRef struct {
	Language  string   `json:"language,omitempty"`
	ScopeName string   `json:"scopeName"`
	Path      string   `json:"path"`
	InjectTo  []string `json:"injectTo,omitempty"`
}

// Files returns the kit's files by their path relative to the output directory. version is the tool's version
// (e.g. "0.3.8"); it and the config's digest are stamped into the files, so a kit can be traced to what made it.
func Files(cfg *config.Config, version string) (map[string][]byte, error) {
	digest, err := cfg.Digest()
	if err != nil {
		return nil, fmt.Errorf("editor kit: %w", err)
	}

	stamp := "canned-schedules " + version + ", config " + digest

	injection, full, err := textMate(cfg, stamp)
	if err != nil {
		return nil, err
	}

	vscode, err := vscodeFiles(cfg, stamp, extVersion(version), injection)
	if err != nil {
		return nil, err
	}

	vsix, err := vsixFile(vscode, extVersion(version))
	if err != nil {
		return nil, err
	}

	bundle, err := encode(packageJSON{
		Name: extName, DisplayName: "Canned Schedules", Description: stamp, Version: extVersion(version),
		Publisher: extPublisher, License: "FSL-1.1-ALv2", Engines: map[string]string{"vscode": vscodeEngine},
		Contributes: contributes{
			Languages: []language{
				{
					ID:            "canned-schedule",
					Aliases:       []string{"Canned Schedule"},
					Extensions:    []string{".canned-schedule.md"},
					Configuration: "./language-configuration.json",
				},
			},
			Grammars: []grammarRef{{
				Language: "canned-schedule", ScopeName: fullScope, Path: "./syntaxes/canned-schedule.tmLanguage.json",
			}},
		},
	})
	if err != nil {
		return nil, err
	}

	langConfig, err := encode(map[string]any{
		"comments":         map[string]any{"blockComment": []string{"<!--", "-->"}},
		"brackets":         [][]string{{"[", "]"}, {"(", ")"}},
		"autoClosingPairs": [][]string{{"[", "]"}, {"(", ")"}, {"`", "`"}},
	})
	if err != nil {
		return nil, err
	}

	readme, err := templates.Execute(readmeTemplate, map[string]string{"stamp": stamp, "states": stateList(cfg)})
	if err != nil {
		return nil, fmt.Errorf("editor kit: README.md: %w", err)
	}

	files := map[string][]byte{
		"VERSION":                              []byte("canned-schedules " + version + "\nconfig " + digest + "\n"),
		"README.md":                            readme,
		"nano/canned-schedule.nanorc":          nanorc(cfg, stamp),
		"canned-schedules.vsix":                vsix,
		"textmate/package.json":                bundle,
		"textmate/language-configuration.json": langConfig,
		"textmate/syntaxes/canned-schedule.tmLanguage.json": full,
	}

	for name, data := range vscode {
		files["vscode/"+name] = data
	}

	return files, nil
}

// vscodeFiles is the extension: the injection grammar, the script that paints the state colours, its manifest.
func vscodeFiles(cfg *config.Config, stamp, version string, injection []byte) (map[string][]byte, error) {
	manifest, err := encode(packageJSON{
		Name: extName, DisplayName: "Canned Schedules", Description: stamp, Version: version, Publisher: extPublisher,
		License: "FSL-1.1-ALv2", Engines: map[string]string{"vscode": vscodeEngine},
		Categories: []string{"Programming Languages"}, Main: "./extension.js",
		ActivationEvents: []string{"onLanguage:markdown"},
		Capabilities: &capabilities{
			UntrustedWorkspaces: map[string]bool{"supported": true}, VirtualWorkspaces: true,
		},
		Contributes: contributes{Grammars: []grammarRef{{
			ScopeName: injectionScope, Path: "./syntaxes/canned-schedule.injection.tmLanguage.json",
			InjectTo: []string{markdownScope},
		}}},
	})
	if err != nil {
		return nil, err
	}

	type colors struct {
		ID    string `json:"id,omitempty"`
		Light string `json:"light"`
		Dark  string `json:"dark"`
	}

	kit := struct {
		Hover  hoverKit `json:"hover"`
		Marker string   `json:"marker"`
		Meta   colors   `json:"meta"`
		States []colors `json:"states"`
	}{
		Marker: MarkerJS(),
		Meta:   colors{Light: metaBarVSCode, Dark: metaBarVSCode},
		Hover:  hovers(cfg),
	}

	for i, s := range cfg.States {
		c := cfg.Style(i).Color
		kit.States = append(kit.States, colors{ID: s.ID, Light: c.Light, Dark: c.Dark})
	}

	data, err := encode(kit)
	if err != nil {
		return nil, err
	}

	script, err := templates.Execute(extensionTemplate,
		map[string]string{"stamp": stamp, "kit": strings.TrimSpace(string(data))})
	if err != nil {
		return nil, fmt.Errorf("editor kit: extension.js: %w", err)
	}

	return map[string][]byte{
		"package.json": manifest,
		"extension.js": script,
		"syntaxes/canned-schedule.injection.tmLanguage.json": injection,
		"README.md": []byte("# Canned Schedules\n\nHighlighting for canned schedules in Markdown, generated by " +
			"`canned-schedules editor-kit`.\n\n" + stamp + "\n"),
	}, nil
}

// vsixFile packs the extension as VS Code installs it: the files under extension/, a manifest and the content types.
func vsixFile(ext map[string][]byte, version string) ([]byte, error) {
	files := map[string][]byte{
		"[Content_Types].xml": []byte(`<?xml version="1.0" encoding="utf-8"?>` + "\n" +
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension=".json" ContentType="application/json"/>` +
			`<Default Extension=".js" ContentType="application/javascript"/>` +
			`<Default Extension=".md" ContentType="text/markdown"/>` +
			`<Default Extension=".vsixmanifest" ContentType="text/xml"/></Types>` + "\n"),
		"extension.vsixmanifest": []byte(`<?xml version="1.0" encoding="utf-8"?>
<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011" xmlns:d="http://schemas.microsoft.com/developer/vsx-schema-design/2011">
  <Metadata>
    <Identity Language="en-US" Id="` + extName + `" Version="` + version + `" Publisher="` + extPublisher + `"/>
    <DisplayName>Canned Schedules</DisplayName>
    <Description xml:space="preserve">Highlighting for canned schedules in Markdown</Description>
    <Categories>Programming Languages</Categories>
    <Properties>
      <Property Id="Microsoft.VisualStudio.Code.Engine" Value="` + vscodeEngine + `"/>
    </Properties>
  </Metadata>
  <Installation>
    <InstallationTarget Id="Microsoft.VisualStudio.Code"/>
  </Installation>
  <Dependencies/>
  <Assets>
    <Asset Type="Microsoft.VisualStudio.Code.Manifest" Path="extension/package.json" Addressable="true"/>
  </Assets>
</PackageManifest>
`),
	}

	for name, data := range ext {
		files["extension/"+name] = data
	}

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}

	slices.Sort(names)

	var buf bytes.Buffer

	zw := zip.NewWriter(&buf)

	for _, name := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified})
		if err != nil {
			return nil, fmt.Errorf("editor kit: %w", err)
		}

		if _, err := w.Write(files[name]); err != nil {
			return nil, fmt.Errorf("editor kit: %w", err)
		}
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("editor kit: %w", err)
	}

	return buf.Bytes(), nil
}

// extVersion is the tool's version as the extension's version: semver without a leading v, else 0.0.0.
func extVersion(v string) string {
	v = strings.TrimPrefix(v, "v")
	if semver.MatchString(v) {
		return v
	}

	return "0.0.0"
}

func stateList(cfg *config.Config) string {
	ids := make([]string, len(cfg.States))
	for i, s := range cfg.States {
		ids[i] = "`" + s.ID + "`"
	}

	return strings.Join(ids, ", ")
}

func metaSchema() []byte { return schema.MetaSchema }

func sortStrings(s []string) { slices.Sort(s) }
