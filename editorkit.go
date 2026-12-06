package cannedschedules

import (
	"bytes"
	"fmt"
	"regexp"

	"github.com/iilei/canned-schedules/internal/config"
	"github.com/iilei/canned-schedules/internal/editorkit"
)

// EditorKitDir is where a catalog keeps its editor kit, as the consumer example's schedule:editor-kit task writes it.
const EditorKitDir = ".editor-support"

// kitVersion is a version an editor kit can be stamped with: a release (semver, without the leading v) or "dev".
var kitVersion = regexp.MustCompile(`^(?:dev|(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)(?:-[0-9A-Za-z.-]+)?)$`)

// EditorKit returns the editor kit for the config in opts exactly as `canned-schedules editor-kit` writes it: each
// file's content by its slash-separated path inside the kit's folder (VERSION, nano/…, canned-schedules.vsix,
// vscode/…, textmate/…, README.md). Only opts.Config shapes the kit; the other fields have no effect, as the CLI
// accepts the check's flags without effect. opts may be nil.
//
// version is the canned-schedules version stamped into every file, such as "0.3.9"; empty means this module's
// version. The same version and config give the same bytes, so a tool checks a committed kit by building it again
// with the version the kit names (EditorKitVersion) and comparing. Problems with opts.Config are diagnostics, and
// there are no files then; the error only wraps ErrInvalidOptions for a version that is no release.
func EditorKit(opts *Options, version string) (map[string][]byte, []Diagnostic, error) {
	if version == "" {
		version = moduleVersion()
	}

	if !kitVersion.MatchString(version) {
		return nil, nil, fmt.Errorf("%w: editor kit version %q: want a release such as 1.2.3", ErrInvalidOptions,
			version)
	}

	var overrides []config.Override
	if opts != nil {
		for _, o := range opts.Config {
			overrides = append(overrides, config.Override{Path: o.Path, Value: o.Value})
		}
	}

	cfg, diags := config.Load(overrides)
	if cfg == nil || diags.HasErrors() {
		return nil, diagnostics(diags), nil
	}

	files, err := editorkit.Files(cfg, version)
	if err != nil {
		return nil, diagnostics(diags), fmt.Errorf("editor kit: %w", err)
	}

	return files, diagnostics(diags), nil
}

// EditorKitVersion returns the canned-schedules version a kit was made with, from the content of its VERSION file;
// empty when the file isn't a kit's.
func EditorKitVersion(versionFile []byte) string {
	line, _, _ := bytes.Cut(versionFile, []byte("\n"))

	v, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("canned-schedules "))
	if !ok || !kitVersion.Match(v) {
		return ""
	}

	return string(v)
}
