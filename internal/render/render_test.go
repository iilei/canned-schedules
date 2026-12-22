package render

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/iilei/canned-schedules/internal/config"
	"github.com/iilei/canned-schedules/internal/schedule"
)

func evaluate(t *testing.T, src string, overrides ...config.Override) (*schedule.Output, *config.Config) {
	t.Helper()

	cfg, diags := config.Load(overrides)
	if cfg == nil {
		t.Fatalf("config: %v", diags)
	}

	out, diags := schedule.Evaluate([]byte(src), cfg, schedule.Options{SampleInterval: 1})
	if out == nil {
		t.Fatalf("evaluate: %v", diags)
	}

	return out, cfg
}

// TestGoldenSchedulesRender renders every valid golden case: well-formed XML, one row per day, one block per run.
func TestGoldenSchedulesRender(t *testing.T) {
	t.Parallel()

	inputs, err := filepath.Glob("../../testdata/golden/valid/*/input.md")
	if err != nil || len(inputs) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}

	for _, in := range inputs {
		src, err := os.ReadFile(in)
		if err != nil {
			t.Fatal(err)
		}

		out, cfg := evaluate(t, string(src))

		svg, err := SVG(out, cfg, 15, SVGOptions{Theme: ThemeAuto})
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}

		rects, err := countRects(svg)
		if err != nil {
			t.Errorf("%s: not well-formed XML: %v", in, err)

			continue
		}

		p := Downsample(out, cfg, 15)
		runs := 0

		for d := range days {
			runs += len(p.segments(d))
		}

		// Background + runs + one legend swatch per state.
		if want := 1 + runs + len(cfg.States); rects != want {
			t.Errorf("%s: %d rects, want %d", in, rects, want)
		}
	}
}

func countRects(svg []byte) (int, error) {
	dec := xml.NewDecoder(bytes.NewReader(svg))
	n := 0

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return n, nil
		}

		if err != nil {
			return n, err
		}

		if el, ok := tok.(xml.StartElement); ok && el.Name.Local == "rect" {
			n++
		}
	}
}

func TestEscaping(t *testing.T) {
	t.Parallel()

	out, cfg := evaluate(t, "# Plan\n\n> [!SCHEDULE-STATE] Maximum\n> - `06:00` to `22:00` MON\n",
		config.Override{Path: "states[3].display-name", Value: `"Max <b>&amp;</b> \"q\" \u0007"`})

	svg, err := SVG(out, cfg, 15, SVGOptions{Theme: ThemeAuto})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := countRects(svg); err != nil {
		t.Fatalf("hostile display name broke the XML: %v", err)
	}

	if !strings.Contains(string(svg), "Max &lt;b&gt;&amp;amp;&lt;/b&gt; &#34;q&#34; \\u0007") {
		t.Errorf("display name not escaped and sanitized:\n%s", svg)
	}
}

func TestBucketTicks(t *testing.T) {
	t.Parallel()

	out, cfg := evaluate(t, "# Plan\n\n> [!SCHEDULE-STATE] Medium\n> - `06:00` to `22:00` MON\n")

	for size, minor := range map[int]bool{60: false, 30: true, 15: true, 5: false, 1: false} {
		m := Build(out, cfg, Downsample(out, cfg, size), SVGOptions{Theme: ThemeAuto})
		if got := len(m.Ticks) > hoursPerDay+1; got != minor {
			t.Errorf("bucket %d: minor ticks = %v, want %v", size, got, minor)
		}
	}
}

func TestDownsample(t *testing.T) {
	t.Parallel()

	// MON 06:07-09:52 Medium on base Off: 06:00 bucket has 8 Medium minutes, 09:45 bucket only 7.
	out, cfg := evaluate(
		t,
		"# Plan\n\n> [!SCHEDULE-BASE] Off\n\n> [!SCHEDULE-STATE] Medium\n> - `06:07` to `09:52` MON\n",
	)

	p := Downsample(out, cfg, 15)
	if p.Mixed != 2 {
		t.Errorf("mixed = %d, want 2", p.Mixed)
	}

	if got := p.segments(0); len(got) != 3 || got[1] != (segment{state: "Medium", from: 360, to: 585}) {
		t.Errorf("MON segments = %+v", got)
	}

	if exact := Downsample(out, cfg, 1); exact.Mixed != 0 || len(exact.Days[0]) != minutesPerDay {
		t.Errorf("1-minute buckets must be exact: %+v", exact.Mixed)
	}

	// A 30/30 tie goes to the later state in the config (Maximum after Off).
	out, cfg = evaluate(
		t,
		"# Plan\n\n> [!SCHEDULE-BASE] Off\n\n> [!SCHEDULE-STATE] Maximum\n> - `00:30` to `01:00` TUE\n",
	)
	if got := Downsample(out, cfg, 60).Days[1][0]; got != "Maximum" {
		t.Errorf("tie went to %s, want Maximum", got)
	}
}

func TestASCII(t *testing.T) {
	t.Parallel()

	out, cfg := evaluate(t, "# Plan\n\n> [!SCHEDULE-META] Office\n\n> [!SCHEDULE-BASE] Minimum\n\n"+
		"> [!SCHEDULE-STATE] Medium\n> - `06:00` to `22:00` MON-FRI\n")

	text, err := ASCII(out, cfg, 15, false)
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(string(text), "\n")
	if lines[0] != "Plan - Office" || !strings.HasPrefix(lines[2], "    00:00") {
		t.Errorf("header = %q", lines[:3])
	}

	for _, l := range lines {
		if n := len([]rune(l)); n > 100 {
			t.Errorf("line has %d columns, want at most 100: %q", n, l)
		}
	}

	if want := "MON " + strings.Repeat(":", 24) + strings.Repeat("=", 64) + strings.Repeat(":", 8); lines[4] != want {
		t.Errorf("MON row = %q", lines[4])
	}

	if strings.Contains(string(text), "\x1b") {
		t.Error("no colour codes without color")
	}

	for _, r := range string(text) {
		if r > 127 {
			t.Fatalf("the default preview must be pure ASCII, found %q", r)
		}
	}

	colored, err := ASCII(out, cfg, 15, true)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(colored), "\x1b[48;2;") || !strings.Contains(string(colored), ansiReset) {
		t.Error("colour codes missing with color")
	}
}

func TestBlend(t *testing.T) {
	t.Parallel()

	fg, _ := parseHex("#FF000080") // Red at about half opacity.
	bg, _ := parseHex("#000000")

	if r, g, b := blend(fg, bg); r != 128 || g != 0 || b != 0 {
		t.Errorf("blend = %d,%d,%d, want 128,0,0", r, g, b)
	}

	if _, ok := parseHex("red"); ok {
		t.Error("named colours are not hex")
	}
}

func TestTooltipsAndTable(t *testing.T) {
	t.Parallel()

	out, cfg := evaluate(t, "# Plan\n\n> [!SCHEDULE-BASE] Minimum\n\n> [!SCHEDULE-STATE] Medium\n"+
		"> - `06:00` to `22:00` MON-FRI\n> - `22:00` to `02:00` SAT,SUN\n")
	m := Build(out, cfg, Downsample(out, cfg, 15), SVGOptions{Theme: ThemeAuto})

	mon := m.Days[0].Runs
	if len(mon) != 4 || !strings.Contains(mon[2].Tooltip, "Medium · MON 06:00–22:00\nstarts: posix 0 6 * * 1-5") {
		t.Errorf("MON runs = %+v", mon)
	}

	if mon[0].Tooltip != "Medium · MON 00:00–02:00" {
		t.Errorf("the spill from SUN into MON has no transition of its own: %q", mon[0].Tooltip)
	}

	if !strings.Contains(mon[1].Tooltip, "Minimum · MON 02:00–06:00\nstarts: posix 0 2 * * 0-1") {
		t.Errorf("MON 02:00 run = %q", mon[1].Tooltip)
	}

	// SAT and SUN ranges spill into SUN and MON, so the switch back to the base happens on both days.
	if got := m.Transitions.Rows[0][0].Text; got != "MON,SUN 02:00 → Minimum" {
		t.Errorf("first row = %q", got)
	}

	if m.Legend.Swatches[1].Text.Text != "Minimum (base)" {
		t.Errorf("legend = %+v", m.Legend.Swatches)
	}
}

func TestCompactDays(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"MON TUE WED THU FRI":         "MON-FRI",
		"MON SAT SUN":                 "MON,SAT-SUN",
		"MON WED FRI":                 "MON,WED,FRI",
		"MON TUE WED THU FRI SAT SUN": "MON-SUN",
	} {
		if got := compactDays(strings.Fields(in)); got != want {
			t.Errorf("compactDays(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestSVGThemes(t *testing.T) {
	t.Parallel()

	out, cfg := evaluate(t, "# Plan\n\n> [!SCHEDULE-STATE] Medium\n> - `06:00` to `22:00` MON\n")
	light, dark := cfg.Representation.Theme.Light.Background, cfg.Representation.Theme.Dark.Background

	for theme, want := range map[string]struct {
		has, lacks []string
	}{
		ThemeAuto:  {has: []string{light, dark, "prefers-color-scheme", "color-scheme: light dark"}},
		ThemeLight: {has: []string{light, "color-scheme: light"}, lacks: []string{dark, "prefers-color-scheme"}},
		ThemeDark:  {has: []string{dark, "color-scheme: dark"}, lacks: []string{light, "prefers-color-scheme"}},
	} {
		svg, err := SVG(out, cfg, 15, SVGOptions{Theme: theme})
		if err != nil {
			t.Fatal(err)
		}

		for _, s := range want.has {
			if !strings.Contains(string(svg), s) {
				t.Errorf("%s: missing %q", theme, s)
			}
		}

		for _, s := range want.lacks {
			if strings.Contains(string(svg), s) {
				t.Errorf("%s: must not contain %q", theme, s)
			}
		}

		if strings.Contains(string(svg), "\n    .background") {
			t.Errorf("%s: rules must be scoped to .canned-schedule", theme)
		}
	}
}

// TestLegendWraps keeps a long list of states from widening the previews: the SVG legend wraps at the edge of
// everything above it, the ASCII legend at the rows' width.
func TestLegendWraps(t *testing.T) {
	t.Parallel()

	src := "# Roster\n\n> [!SCHEDULE-STATE] P1\n> - `08:00` to `16:00` MON\n"
	few, fewCfg := evaluate(
		t,
		src,
		config.Override{Path: "states", Value: `[{"id":"Off","display-name":"Off"},{"id":"P1","display-name":"P1"}]`},
	)

	// P1, the only state in the table, keeps its short name, so only the legend grows.
	states := `[{"id":"Off","display-name":"Off"},{"id":"P1","display-name":"P1"}`
	for i := 2; i <= 30; i++ {
		states += fmt.Sprintf(`,{"id":"P%d","display-name":"Person number %d with a long name"}`, i, i)
	}

	many, manyCfg := evaluate(t, src, config.Override{Path: "states", Value: states + "]"})

	a := Build(few, fewCfg, Downsample(few, fewCfg, 15), SVGOptions{})
	b := Build(many, manyCfg, Downsample(many, manyCfg, 15), SVGOptions{})

	if b.Width != a.Width {
		t.Errorf("width with 31 states = %v, want %v as with two", b.Width, a.Width)
	}

	last := b.Legend.Swatches[len(b.Legend.Swatches)-1]
	if b.Height <= a.Height || last.Y+20 > b.Height || last.Text.X >= b.Width {
		t.Errorf("height %v (two states: %v), last swatch at %v,%v", b.Height, a.Height, last.Text.X, last.Y)
	}

	m := BuildASCII(many, manyCfg, Downsample(many, manyCfg, 15), false)
	lines := strings.Split(m.Legend, "\n")

	if len(lines) < 2 {
		t.Fatalf("the ASCII legend must wrap:\n%s", m.Legend)
	}

	for _, l := range lines {
		if n := len([]rune(l)); n > asciiLabelW+96 || !strings.HasPrefix(l, "    ") {
			t.Errorf("legend line of %d runes: %q", n, l)
		}
	}
}

func TestASCIIRulerDimsMinorTicks(t *testing.T) {
	t.Parallel()

	plain := asciiRuler(15, false, false)
	colored := asciiRuler(15, true, false)

	if colored[0] != plain[0] {
		t.Errorf("the label line changed with colours: %q", colored[0])
	}

	if strings.Contains(plain[1], "\x1b") {
		t.Errorf("the plain tick line has escape codes: %q", plain[1])
	}

	// The + marks stay outside the dimmed runs, and without the codes the line is the plain one.
	want := "    +" + ansiDim + " : | : | : | : | : | : " + ansiReset + "+"
	if !strings.HasPrefix(colored[1], want) {
		t.Errorf("tick line %q, want it to start with %q", colored[1], want)
	}

	stripped := strings.NewReplacer(ansiDim, "", ansiReset, "").Replace(colored[1])
	if stripped != plain[1] {
		t.Errorf("without the codes the tick line is %q, want %q", stripped, plain[1])
	}
}

func TestASCIIRulerLabels(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		size   int
		center bool
		want   string
	}{
		{"start", 15, false, "    00:00                   06:00"},
		{"center", 15, true, "  00:00                   06:00"},
		{"center, an hour a column", 60, true, "  00:00 06:00 12:00 18:00"},
		{"start, an hour a column", 60, false, "    00:00 06:00 12:00 18:00"},
	} {
		got := asciiRuler(tc.size, false, tc.center)
		if !strings.HasPrefix(got[0], tc.want) {
			t.Errorf("%s: label line %q, want it to start with %q", tc.name, got[0], tc.want)
		}

		// A centred label's middle sits on its +.
		if tc.center {
			label, ticks := []rune(got[0]), []rune(got[1])
			for c, r := range ticks {
				if r == '+' && (c >= len(label) || label[c] != ':') {
					t.Errorf("%s: the label isn't centred on the + in column %d:\n%s\n%s", tc.name, c, got[0], got[1])
				}
			}
		}
	}
}

// TestSVGWeekOnly: without the column beside the week the picture ends at the week, or at a longer title, summary or
// legend entry; what stays is where it was.
func TestSVGWeekOnly(t *testing.T) {
	t.Parallel()

	const src = "\n\n> [!SCHEDULE-META] Weekdays only\n> - x-owner: `ops`\n\n> [!SCHEDULE-STATE] Medium\n" +
		"> - `08:00` to `18:00` MON-FRI\n"

	out, cfg := evaluate(t, "# Plan"+src)
	p := Downsample(out, cfg, 15)
	full, week := Build(out, cfg, p, SVGOptions{}), Build(out, cfg, p, SVGOptions{WeekOnly: true})

	if week.Divider != nil || week.Annotations != nil || len(week.Transitions.Headers) > 0 ||
		len(week.Transitions.Rows) > 0 {
		t.Errorf("something of the column is left: %+v", week)
	}

	if want := float64(labelW + dayW + margin); week.Width != want {
		t.Errorf("width %v, want the week's %v (full: %v)", week.Width, want, full.Width)
	}

	if !reflect.DeepEqual(week.Days, full.Days) || week.Title != full.Title || week.Summary != full.Summary {
		t.Error("the week, the title and the summary must stay as they are")
	}

	svg, err := SVG(out, cfg, 15, SVGOptions{WeekOnly: true})
	if err != nil {
		t.Fatal(err)
	}

	for _, gone := range []string{"POSIX cron", "AWS cron", `class="transitions"`, "x-owner"} {
		if strings.Contains(string(svg), gone) {
			t.Errorf("the SVG still has %q", gone)
		}
	}

	// A title wider than the week isn't cut off.
	name := strings.Repeat("a", 80)
	out, cfg = evaluate(t, "# "+name+src)

	if m := Build(out, cfg, p, SVGOptions{WeekOnly: true}); m.Width < m.Title.X+80*titleCharW {
		t.Errorf("width %v cuts off a title of 80 characters", m.Width)
	}
}
