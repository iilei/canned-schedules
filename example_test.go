package cannedschedules_test

import (
	"bytes"
	"fmt"

	cs "github.com/iilei/canned-schedules"
)

func Example() {
	src := []byte("# Office Hours\n\n" +
		"> [!SCHEDULE-BASE] Off\n\n" +
		"> [!SCHEDULE-STATE] Medium\n" +
		"> - `08:00` to `18:00` MON-FRI\n")

	r, err := cs.Evaluate(src, &cs.Options{Preview: &cs.PreviewOptions{}})
	if err != nil {
		panic(err) // Only unusable options end here; document problems are diagnostics.
	}

	for _, d := range r.Diagnostics {
		fmt.Println(d)
	}

	if !r.Valid() {
		return
	}

	for _, t := range r.Output.Transitions {
		fmt.Println(t.Time, t.State, t.Cron.POSIX)
	}

	svg, err := r.SVG(cs.SVGOptions{Theme: cs.ThemeLight})
	if err != nil {
		panic(err)
	}

	fmt.Println(len(svg) > 0)
	// Output:
	// 08:00 Medium 0 8 * * 1-5
	// 18:00 Off 0 18 * * 1-5
	// true
}

func ExampleEvaluate_diagnostics() {
	r, err := cs.Evaluate([]byte("# Office Hours\n\n> [!SCHEDULE-STATE] Medium\n> - `08:00` to `24:00` MON\n"),
		nil)
	if err != nil {
		panic(err)
	}

	for _, d := range r.Diagnostics {
		fmt.Println(d.Severity, d.Line, d.Column, d.Code)
	}

	report, err := r.Report("schedule.md").Text()
	if err != nil {
		panic(err)
	}

	fmt.Print(string(report)[:len("schedule.md:4:")])
	// Output:
	// error 4 17 invalid-time
	// schedule.md:4:
}

// A bot that checks every new issue stays silent on text that isn't meant as a schedule. Valid can't tell: a heading
// and prose make a valid, empty schedule.
func ExampleResult_HasDirectives() {
	for _, body := range []string{
		"# A question\n\nWhat does `[!SCHEDULE-STATE]` do?\n",
		"# Office Hours\n\n> [!SCHEDULE-STATE] Medium\n> - `08:00` to `18:00` MON-FRI\n",
	} {
		r, err := cs.Evaluate([]byte(body), nil)
		if err != nil {
			panic(err)
		}

		fmt.Println(r.Valid(), r.HasDirectives())
	}
	// Output:
	// true false
	// true true
}

// A tool that writes a self-hosted playground's site.json checks it first: the page would ignore a broken one.
func ExampleCheckSite() {
	good := `{"args": ["--require-base", "true"], "propose": {"issue": "https://gitlab.example.com/acme/catalog/-/issues/new?issue[description]={content}"}}`
	bad := `{"propose": {"issue": "http://gitlab.example.com/acme/catalog/-/issues/new"}}`

	fmt.Println(len(cs.CheckSite([]byte(good))))

	for _, p := range cs.CheckSite([]byte(bad)) {
		fmt.Println(p)
	}
	// Output:
	// 0
	// propose.issue: needs {content}
	// propose.issue: must be an https URL with a host (http only for localhost)
}

// A catalog check compares a schedule's file with the name its H1 asks for.
func ExampleFileName() {
	r, err := cs.Evaluate([]byte("# Night Shift\n\n> [!SCHEDULE-STATE] Medium\n> - `22:00` to `06:00` MON-FRI\n"), nil)
	if err != nil {
		panic(err)
	}

	fmt.Println(cs.FileName(r.Output.Name))
	// Output:
	// night-shift.canned-schedule.md
}

// A catalog check builds the kit again with the version the committed kit names and compares, so only a changed
// config (or another generator) shows as drift.
func ExampleEditorKit() {
	committed, _, err := cs.EditorKit(nil, "0.3.9")
	if err != nil {
		panic(err)
	}

	version := cs.EditorKitVersion(committed["VERSION"])
	opts := &cs.Options{Config: []cs.ConfigOverride{
		{
			Path:  "states",
			Value: `[{"id": "Nobody", "display-name": "Nobody"}, {"id": "Team-EU", "display-name": "Team EU"}]`,
		},
	}}

	fresh, diags, err := cs.EditorKit(opts, version)
	if err != nil || len(diags) > 0 {
		panic(err)
	}

	fmt.Println(version, bytes.Equal(committed["nano/canned-schedule.nanorc"], fresh["nano/canned-schedule.nanorc"]))
	// Output:
	// 0.3.9 false
}
