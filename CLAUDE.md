# Agent steering — canned-schedules (work in progress)

Read this before changing anything. The decisions and the syntax below are the spec; the golden fixtures in
`testdata/golden` are its executable form. Update the "Decisions" and "Open" sections when an item is resolved or a
new one appears.

## Goal

Contributors propose weekly schedules (capacity, on-call, support hours) through a GitHub/GitLab **issue template**
written in simple Markdown. The Markdown is parsed, validated and rendered as a preview (ASCII/SVG). The core model
has to work with any cloud provider. The first target is AWS ASG scheduled actions. **Readability for humans comes
first**: the input contract should read like prose, with backticks marking only the values a machine has to read
precisely.

## How the design evolved (newest last)

Earlier designs were removed on 2026-10-24 after the Go tool replaced them; they're in the git history if needed.

1. **CUE catalog:** schedules as 48-char slot strings per weekday, rendered by shell scripts and gomplate templates.
2. **Range-based Markdown (`7d9edcb`):** one `## Tier` heading per tier, `**MON-FRI**`, then a list of ranges.
3. **Admonition transitions (`3ec7494`):** `> [!Tier-X]` blocks with transition times, parsed by markdown-tool, jq
   and a regex. Its bugs (case-dependent alert names, silently dropped prose and nested or bold markers, NOTE alerts
   read as tiers, unchecked tier names) are covered by negative golden fixtures.
4. **Current design:** a single Go binary, the namespaced `[!SCHEDULE:*]` syntax with ranges, a painting evaluator, a
   JSON config validated by JSON Schema, error reports and previews. Everything below.

## Decisions — architecture

- **Vocabulary: "schedule", not "request" (decided 2026-11-08).** The Markdown document is *the schedule* (its H1 is
  the schedule's name, files are `*.canned-schedule.md`); what the page and the previews draw is *the week*; JSON,
  SVG, text form and MyST are outputs of the schedule; "canonical form" names the normalised schedule. "Proposal", not
  "request" (decided 2026-11-21): someone hands in a finished schedule for the catalog and asks for approval, so the issue
  templates are "Schedule proposal: …", the workflow is "schedule proposal", docs speak of proposals, and the page's
  buttons say "Propose". ("Request" had replaced nothing better: it suggests someone else writes the schedule.)
  Technical names stay, being identifiers or contract: the marker `canned-schedules:issue-preview`,
  `schedule-request.yml`, `canned_schedule_request.md`, flags and `schedule:check`. Examples use `schedule.md` as the input file (the page's reports and CLI
  flags box too). Applies to the page, `--help`, usage strings, messages, code comments and the README.
- **"Playground" for a team's copy, "preflight page" for the public one (decided 2026-11-21):** the self-hosted page
  with a `site.json` (docs, the companion's `playground build`, the bot's "Try this schedule in the playground") is the
  *playground*; the instance on github.io keeps the name *preflight page*. The bot's two jobs keep their names:
  *issue preview* (issues) and *merge request review* (merge requests), as in the companion's commands.
- **"Catalog", not "shelf" (decided 2026-11-21).** The repository with a team's approved schedules, its playground and
  its bots is a *schedule catalog*; `schedules/` is the catalog's folder (`catalog.dir`, `catalog.names`,
  `--catalog-dir`). "Shelf" fit the can metaphor but needed explaining; "pantry", "library" (clashes with the Go
  library) and "registry" (sounds like an API service) were rejected too. The product name keeps the cans. Guide:
  `docs/self-hosted-catalog.md`.
- **One Go binary (decided).** No CUE (dropped 2026-10-24), no jq, yq, gomplate, `markdown-tool` or sh glue at
  runtime. `rumdl` and `mise` stay as development tools.
  - **Parsing with goldmark:** byte offsets from goldmark segments make `file:line:col` errors possible. Block nodes:
    `Lines()` segments. Code spans: the segments of their text children. Inline nodes other than text take their
    position from their first text child. Count columns in runes.
  - **Validation with JSON Schema everywhere:** the config, document META, and the tool's own generated output (as a
    safety net). Pick a maintained Go JSON Schema library (for example `santhosh-tekuri/jsonschema`; check the current
    version and draft support first).
  - **Rendering with `text/template`.** The old templates use only `add`, `sub`, `strings.Repeat`, `tmpl.Exec` and
    `test.Fail`, so they port with a small FuncMap if any are reused.
  - **Same code builds as a CLI and as WASM.** Dropping CUE keeps the WASM file small.
  - **Build stage by stage** (parse → normalise → evaluate → validate → render), with golden fixtures written from this
    spec. Remove the old mise tasks when the Go tool replaces them.
  - YAML isn't needed any more. If it comes back: `go.yaml.in/yaml/v3` parses YAML only, not frontmatter, so split it
    off yourself and use `yaml.Node` for line numbers.
- **No digests (removed 2026-10-26, `v0.2.0`).** The output carried `digests.schedule` (SHA-256 of compact
  `{"base", "week"}`) until `schema-version` `2026-10-25`. Removed for the same reasons as the transitions' `sha`:
  `base` and `week` are canonical, so consumers compare or hash them themselves (`jq -c '{base, week}' | sha256sum`),
  a field with a definition is contract surface (its inputs could change silently), and in a catalog `git diff` and
  the signed `checksums.txt` cover change detection. Any id, hash, nonce or provenance a user needs goes into an `x-*`
  META key (`x-id`, an issue link, a commit), which passes through to `annotations` with the user's meaning. The SVG
  embed lost its `digest` attribute; the embedded canonical source is the tie to the JSON. A request digest (a hash
  of the input bytes) had already been dropped on 2026-10-25.
  - Storing the source next to its outputs is decided as the `*.canned-schedule.md` convention (see "Schedule files
    and generated outputs"). Consumers read only the output; the raw Markdown is never part of the contract.
- **Linting (decided 2026-10-25).** rumdl has no custom rules, and a markdownlint-cli2 JS rule would be a second
  parser, so rumdl checks generic style only and the CLI checks schedules.
  - rumdl is pinned in `mise.toml` and runs as `lint:md`, part of `mise run check` (so CI runs it); `fmt:md` fixes
    what it can. `.rumdl.toml` ignores MD028/MD032 for schedule documents (adjacent alerts, lists under the marker),
    MD025 for the GitHub template (frontmatter title), MD036 for `docs/usage.md` (the generated flag tables label groups
    in bold), and excludes golden inputs and `LICENSE.md` (the licence template, kept verbatim).
  - The proposed `lint-schedule` task is **superseded**: the CLI's txt report already is `path:line:col:
    severity[code]: message`, and `schedule:render` / `schedule:pre-commit` run it over schedule files.

## Input syntax

No frontmatter. Everything uses one grammar: an alert whose type is the `SCHEDULE` namespace, a hyphen and a kind.

```markdown
# Schedule-Name

> [!SCHEDULE-META]
> - schema-version: `2026-12-22`
> - x-owner: `team-xyz`

> [!SCHEDULE-BASE] Minimum

> [!SCHEDULE-STATE] Regular
> - `06:00` to `22:00` MON-FRI
> - `10:00` to `00:00` SAT,SUN

> [!SCHEDULE-STATE] Maximum
> - `22:00` to `02:00` FRI
```

### Structure (decided)

- **Namespace: a fixed allowlist, not configurable** (decided 2026-10-24). **Only `SCHEDULE` for now** (decided
  2026-10-25: keep the spec tight; the aliases `CANNED-SCHEDULE`, `TO-SCHEDULE`, `CAN-SCHED` and `CONFIG-SCHED` were
  dropped). `document.Namespaces` stays a list, so an alias can come back. It is read case-insensitively. Adding an
  alias takes a merge request and a new release; aliases would be normalised to `SCHEDULE`.
  - **Hyphen, not colon (decided 2026-10-25):** `[!SCHEDULE-STATE]`. Callout tools that accept custom types (Obsidian
    convention: rehype-callouts `[\w-]+`, mkdocs-callouts, Obsidian) reject `:`, so the hyphen lets documents render
    as callouts elsewhere. `document.SplitMarker` is the one place that recognises directives (the parser and the
    page's preview use it). The old colon form (`[!SCHEDULE:STATE]`) is an `invalid-marker` error pointing to the
    hyphen.
  - **Other alerts are prose by default** (NOTE, TIP, custom callouts such as `[!custom-question]`), including
    near-misses of the namespace (`[!SCHEDUEL-STATE]`): no fuzzy matching in the parser.
  - **`--error-unless-alert-pattern <regex>` (decided 2026-10-25)** makes this strict: every alert that isn't a
    schedule directive must match, otherwise `disallowed-alert` at the marker. Go RE2 syntax, `(?i)` for case, and the
    tool anchors it (`^(?:…)$`), because an unanchored `^A|B$` silently splits the anchors. Schedule directives are
    always allowed, so forgetting `SCHEDULE-` in the pattern can't reject every directive. An invalid pattern is
    `invalid-flag`. CI and issue bots should set it (e.g. `'(?i)NOTE|TIP|IMPORTANT|WARNING|CAUTION'`) to catch
    namespace typos. A customisable prefix (env var or flag) was considered and rejected: hidden state, and the page
    and templates couldn't follow it.
  - An unknown kind in a known namespace (`SCHEDULE-TEIR`) is a hard error (`unknown-kind`).
- **Title on the marker line** carries the name (`STATE`, `BASE`). GitHub and GitLab show custom alerts as literal
  text; the Obsidian callout convention (custom type plus title) matches this shape, and our goldmark extension
  defines the grammar.
- **META** is a list of `key: `value`` items, in one form only. A list renders the same everywhere, while `>` lines
  without a list form one paragraph, and whether they break depends on the renderer.
  - Allowed keys: `schema-version` and `x-*` (free-form). Nothing else for now. Shortened from `x-custom-*` on
    2026-10-25: `x-` is the OpenAPI convention, and RFC 6648's objection to `X-` headers doesn't apply, because these
    keys are user bookkeeping and never become standard. Keys without `x-` stay reserved for the spec. Old
    `x-custom-*` keys still validate as `x-` keys named `custom-*`.
  - **The META block and its `schema-version` are both optional.** Whenever `schema-version` is missing, whether the
    block is absent or just lacks the key, the version built into the binary (currently `"2026-12-22"`) applies.
  - **Text after the META marker is the schedule's summary** (`[!SCHEDULE-META] Office hours only`). It is trimmed, then
    validated with the same rule as the name (see below), and output as `summary`. A META block with a summary and no items is
    allowed.
  - **`summary`, not `hint` (renamed 2026-10-25):** "hint" read like advice for the reader; the field is a one-line
    subtitle of at most 80 characters. `summary` follows the OpenAPI split (short `summary`, long `description`) and
    keeps `description` free for long text later. Renamed everywhere: the output key, `invalid-summary`, Go fields,
    render models and docs.
  - `x-*` keys are allowed **only in META**. Their values are uninterpreted strings, passed through to the output
    (for example under `annotations`). They must never affect the domain model.
- **STATE items as ranges:** in each item, the times are code spans, `to` is a literal keyword that is part of the
  contract, and the weekday expression is plain text. In goldmark, an item is `Code, Text(" to "), Code, Text(days)`.
  Only `to` is accepted (no `-`, `–` or `until`).

### Time and weekday rules (decided)

- **Ranges are half-open**, `[start, end)`: `00:00` to `06:00` means `[00:00, 06:00)`.
- **Crossing midnight:** the weekday names the start day. The part after midnight spills into the next day even if
  that day isn't listed (`22:00` to `02:00` FRI covers FRI 22:00 to SAT 02:00).
- **`24:00` is rejected.** It is the same time as `00:00`; the message says "there is no 24:00" and that a range
  running until midnight ends at `00:00`, since the end is exclusive (two facts, no "because" between them). **Never
  name `23:59` as the last valid time** in messages, docs or examples: readers then end ranges at `23:59` and leave a
  one-minute gap. `docs/syntax.md` explains it under the anchor `midnight`, citing NIST's Times of Day FAQs for the
  ambiguity of midnight (their remedies, `2400` and 11:59 p.m., are what these rules avoid).
- **`end-one-minute-early` (decided 2026-11-30, the compatible step):** a range whose end is `HH:59` warns at the end
  time, with the docs link and the example `` `start` to `HH+1:00` `` (start as written). A start at `HH:59` is fine.
  **Since `2026-12-22` such ends are errors by default** (`--sample-interval 15`), with the same remedy and example on the
  `sample-interval` error; the warning is left for `--sample-interval 1`. Fixtures:
  `warn/end-one-minute-before-midnight`, `warn/end-one-minute-before-the-hour`,
  `error/sample-interval-end-before-midnight`, `valid/start-one-minute-before-midnight`; `gen.py` can now pin a warning's `example`.
- **Time format:** `H:MM` or `HH:MM` (decided 2026-10-24): `6:00` and `06:00` are both fine. Hours `0`–`23`, minutes
  always two digits (`6:0` and `006:00` are rejected). The output always uses `HH:MM`.
- **Start == end means a full 24 h** that spills into the next day: `` `08:00` to `08:00` MON `` covers MON 08:00 to
  TUE 08:00.
- **Weekdays:** English three-letter names in uppercase only: `MON TUE WED THU FRI SAT SUN`. No aliases, no lowercase
  or mixed case, no trailing dots, no other variants.
  - Ranges (`MON-FRI`) and comma lists (`SAT,SUN`) are allowed. Wrap-around ranges are allowed (`FRI-MON` = FRI, SAT,
    SUN, MON).
  - **Weekday bounds are inclusive** (`MON-FRI` includes FRI), unlike times, whose end is exclusive. Documented in the
    README and the issue templates.
  - **Each abbreviation is written at most once per item (decided 2026-10-24):** `MON,MON`, `WED-WED` and
    `MON-WED,WED` are errors (`duplicate-weekday`, at the second occurrence). One-day ranges are therefore not
    allowed; write the single day.
  - **A day already covered by an earlier part warns** (`repeated-weekday`, at the part that introduces it, once per
    item): `MON-WED,TUE`, `FRI-MON,SUN`. The range still applies.
  - Whitespace from the first weekday name to the end of the line is ignored (`SAT, SUN` and `MON - FRI` are fine).
- **No-break space is whitespace (decided 2026-10-25):** `document.IsSpace` (space, tab, U+00A0) is the one rule for
  every place the grammar allows whitespace: trimming of name, summary and titles (with matching columns), around ` to `,
  before and inside weekday expressions, around the colon of META keys. Copy and paste brings U+00A0 in, and it
  renders like a space. Other invisible characters (zero-width space, …) are not whitespace and stay errors, escaped in
  messages. U+202F (narrow no-break space) only on request. Fixtures: `valid/nbsp-as-whitespace`,
  `error/zero-width-space-in-weekdays`.
- **Cron forms are not accepted** as input.
- **`--sample-interval <minutes>`** (renamed from `--granularity`, 2026-10-24, for one vocabulary with
  `--preview-downsample`): default `15` (`schedule.DefaultSampleInterval`; `1` until `2026-12-22`, raised so ends such as
  `23:59` fail and previews in default buckets are exact). The playground's control starts at the same value
  (`TestPageSampleIntervalDefault`), and the library's 0 means it. It must divide 60 evenly (1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30, 60). Every
  time must be a multiple of it, otherwise it's an error (`sample-interval`). This is an **input rule**: there is no
  rounding, ever.
- **Item details (decided 2026-10-24):** `to` is lowercase only and needs whitespace on both sides (`TO` and
  `` `06:00`to`22:00` `` are `invalid-range`); at least one space is required between the end time and the weekdays
  (`` `22:00`MON `` is `invalid-range`); a range item that spans two lines is `invalid-range`.
- **No time zones (decided 2026-10-24):** schedules are wall-clock times without a zone, and cron strings carry none.
  Time zones stay out of this tool. UTC is the recommended convention; a team that needs another zone writes a
  separate schedule for it, and downstream tooling (ASG `TimeZone`, EventBridge `ScheduleExpressionTimezone`) sets
  the zone.

### Evaluation (decided)

- **Painting in minutes:** start with every minute of the week set to BASE, then paint each range in source order,
  with later ranges winning where they overlap. Every minute gets exactly one state. The transitions for ASG scheduled
  actions are derived from the painted week as an output, not written by the user.
- **BASE via CLI flags:**
  - `--require-base true`: the document must contain `[!SCHEDULE-BASE]`. `--base` must not be given (error).
  - `--require-base false` (**the default**): the base comes from the first of these that exists: the document's
    BASE, then `--base <state>` (must name a valid state), then the first state (index 0) in the config.
- **Preview downsampling (visual only, decided 2026-10-24; supersedes the earlier GCD-based grid):** previews (SVG
  and ASCII) show buckets of N minutes. (none) or `--preview-downsample` → 15 (96 columns, `MON` + 96 = 100
  characters); `--preview-downsample=N` → N (must divide 60; the value must be attached with `=`);
  `--no-preview-downsample` → 1 (1440 columns). Combining the last two is `invalid-flag`.
  - **Never applied to the canonical JSON** (week and transitions stay exact) and never to input reading.
  - A bucket shows the state covering most of its minutes; ties go to the state that comes later in the config. When
    buckets mix states, a `preview-approximate` warning says how many; it appears only when a preview is requested.
  - With the default `--sample-interval 15` previews in the default buckets are exact; a finer interval can make them
    approximate.
- **Warnings in the canonical JSON (decided 2026-10-24):** `warnings` lists every warning (`code`, `message`, and
  `line`/`column`/`excerpt` when positioned), sorted by position. No file names, so the output doesn't depend on where
  the file lives. Golden fixtures don't pin warning messages (`"…"`).

### State names (decided)

- **STATE, not TIER (decided 2026-10-25):** the model maps every minute to one value from an ordered list, which fits
  more than capacity tiers (on-call teams, support hours, maintenance modes). "Tier" implied ranking and clashed with
  escalation tiers in on-call. Renamed everywhere: the kind (`[!SCHEDULE-STATE]`), `state` in `week` and
  `transitions`, the config's `states` and `representation.styles.states`, error codes (`empty-state`,
  `unknown-state`, …), CSS classes (`schedule-state`, `state-N`, `--state`). No `TIER` alias. Config order stays a
  technical detail (default base, preview tie-breaking), not "more" or "less". The defaults remain the capacity
  example (`Off`, `Minimum`, `Medium`, `Maximum`).
- Pattern `^[A-Za-z][A-Za-z0-9]*(?:-[A-Za-z0-9]+)*$`, 1–32 chars, ASCII, hyphen as the only separator. Names work
  directly as MyST/CSS classes.
- Case-insensitive. Canonical key = upper-cased name. Reject configs whose state ids collide after upper-casing. Display
  name = `display-name` from the config.
- Rejected: base64-encoding names (`markdown-tool` upper-cased them, which corrupts base64, and the result is
  unreadable).

## Config (decided)

Draft files (validated with `mise exec -- jsonschema validate`): `schema/config.schema.json`, `schema/config.json`
(defaults taken from the old CUE values), `schema/meta.schema.json`. JSON Schema draft 2020-12.

- **A repo-level JSON file with a JSON Schema next to it**, both embedded in the binary with `go:embed`. The built-in
  config is validated by **tests**, not at runtime.
- **No custom schema.** The schema is fixed. Extension happens only through `x-*` keys in document META.
- **Shape:** domain and representation are kept separate.

  ```text
  schema-version            const "2026-12-22" (the stability date, see "Stability")
  states[]                   {id, display-name}: ordered, index 0 = default base
  representation.theme      {light, dark} × {background, label}: page-level colours
  representation.ascii      {symbols, ruler-labels}: ascii | braille | styles; start | center
  representation.styles.states[]
                            {symbol, color: {light, dark}}: round robin, no state id
  ```

  - Styles carry **no state id**, so round robin works: state *i* gets `styles.states[i mod len]`. Users steer the
    mapping by ordering both lists.
  - Colours: `#RRGGBB` or `#RRGGBBAA` (`"color": {"light": "#54C6A5D9", "dark": "#9D82EAD9"}`).
  - `symbol` is one character, used by the ASCII preview with the `styles` preset.
  - Every object has `additionalProperties: false`. `x-*` is not allowed in the config.
- **Checks JSON Schema can't express** (done in Go, covered by tests):
  - state ids unique after upper-casing;
  - repeated style symbols are a **warning** (`config-duplicate-symbol`, decided 2026-10-24: permissive), because
    colours can still tell states apart;
  - **WARN** if `len(styles) < len(states)`: round robin then repeats symbols and colours, so the ASCII grid and legend
    become ambiguous.
- **No namespace in the config** any more (`parser.namespace` was removed). The namespaces are a constant in the Go code
  (`document.Namespaces`). Each one matches `^[A-Z](?:-?[A-Z0-9])*$`: a letter first, a letter or digit last, single hyphens between.
- **State id pattern:** `^[A-Za-z](?:-?[A-Za-z0-9])*$`, max 32 chars. It's the same rule as before, written in the same
  style as the namespace rule.
- **Document META** (`schema/meta.schema.json`):
  - `schema-version` is optional, defaulting to the built-in version. It is the **string** `"2026-12-22"`, because every META
    value comes from a code span.
  - Otherwise only `x-<name>` keys, with `<name>` lowercase letters/digits and single hyphens, up to 40 chars.
  - At most 40 custom keys (`maxProperties: 41`). Each value is a string of at most 48 chars, so 40 × 48 = 1920 chars,
    which stays under the 2 KB budget for ASCII. JSON Schema counts code points, not bytes, so non-ASCII values can
    exceed 2 KB slightly. That was accepted in exchange for checking everything in the schema.
- **Overrides via repeatable flag pairs** `--set-config-at <path>` / `--set-config-value <json>`. File paths are not
  accepted. Users who want a file can pass `"$(cat file.json)"`.

  ```sh
  --set-config-at 'representation.styles.states[0]' \
  --set-config-value '{"symbol": "░", "color": {"light": "#A7DCC840", "dark": "#B9A5FF40"}}'
  ```

  - The pairs are matched by position: the n-th `-at` goes with the n-th `-value`. Unequal counts are an error.
  - The path syntax is dot-separated keys plus `[index]`.
  - The full config is validated against the embedded schema **after** all overrides are applied, when the tool is
    invoked.
- The `_` protected-key convention is **dropped**.
- **Override semantics:** replace the value at the path, never deep-merge. Pairs are applied in order. An index must
  already exist, and an unknown key in the path is an error, so a typo can't create a key. To add or remove states,
  replace the whole list (`--set-config-at states`).
- **Out of scope:** capacity numbers and any other provider-specific settings (for example ASG `min`/`desired`/`max`).
  **State ids are the integration edge:** downstream tooling attaches provider config to state ids. Never add such fields
  to the config or the output.
- **`schema-version` is a string date** (`"2026-12-22"`) everywhere: config, META, output and report. See "Stability".
- **Schema `$id`s** are `https://iilei.github.io/canned-schedules/schema/<date>/<name>.schema.json`, built from
  `schema.Version` and `schema.BaseURL`; `config.json` references its schema through `$schema`.
  `TestVersionIsTheSingleSource` keeps the JSON files in step with the constant.

### Constraints in the output (decided 2026-11-18)

- `constraints` records what limited the author: `states`, `sample-interval`, `require-base`, `default-base` (`null` when
  BASE is required) and `alert-pattern` (`null` allows any alert, while `""` rejects every other alert). Effective values
  only, without saying whether a flag or a default set them, so the same rules give the same output. Visual settings,
  output paths and the fixed grammar (identified by `schema-version`) stay out.
- **Required, on purpose:** consumers can rely on the block being present, so it became a breaking change with the new
  `schema-version` `2026-11-18` instead of an optional addition.
- **The schema is deliberately wider than the CLI for `sample-interval`:** it also allows full hours up to 1440, so a more
  permissive flag later can't surprise consumers. The CLI still accepts only divisors of 60, and a test requires each of
  them to fit the schema.

### Transitions in the output (decided 2026-10-24)

- Part of the **canonical output** (`transitions`), derived from the painted week. `week` stays the primary data,
  because transitions alone don't give the state in effect right now.
- Each entry: `time`, `days` (**full list**, Monday first), `state`, and `cron` with two dialects: `posix` (five
  fields, numeric weekdays, 0 = SUN; EC2 Auto Scaling) and `aws` (six-field EventBridge format, weekday names). Real
  Quartz (with a seconds field) only if someone needs it.
- **No id or hash per transition (decided 2026-10-25).** A short `sha` over `{"time","days","state"}` shipped in
  `0.0.1-pre.5` and was removed right after: identity is the consumer's concern (an environment, a prefix, whether
  changed days should replace or update an action), and a field whose meaning could change silently is the riskiest
  kind of contract. The AWS recipes (`docs/aws.md`) key on `<HHMM>-<days>-<state>` (`2200-FRI_SAT-Minimum`): every fact,
  readable, unique within one schedule; changed days give a new name, so the action is replaced (leave the days out
  to update in place). Not unique across schedules: when several share a group or a `for_each` map, the schedule's
  name goes into the key. No hash variant: a readable key carries the same information.
- Grouped by (time of day, state); ordered by first minute in the week, then state. Cron day lists are Sunday-first and
  never wrap around the week. All seven days become `*`. No time zone in cron strings.
- Implemented in `internal/schedule/transitions.go`, with an independent reference in `testdata/golden/gen.py`.
- **`occurrences` (decided 2026-11-18):** the same switches one weekday per entry, in the order of the week: `dow`, `time`,
  `state` and a `cron` for that day only. For consumers that need a different value per day (who comes before and after a
  shift) without editing a cron. A compatible addition, so optional in the schema and no new `schema-version`; outputs stored
  before it still validate.

### Document structure rules (decided 2026-10-24)

- **The H1 is mandatory** and becomes `name` in the output. There must be exactly one (`missing-name`,
  `duplicate-name`).
- **Name and summary share one text rule** (`invalid-name`, `invalid-summary`): trimmed, 1–80 chars, ASCII; starts with a
  letter; may contain letters, digits, spaces and `-`; ends with a letter or digit. Regex:
  `^[A-Za-z](?:[A-Za-z0-9 -]{0,78}[A-Za-z0-9])?$`.
- **A marker with a namespace but no kind** (`[!SCHEDULE]`, `[!SCHEDULE-]`) is an error (`missing-kind`).
- **At most one META block and one BASE block** (`duplicate-block`, reported at the second one).
- **A STATE block must contain at least one range** (`empty-state`).
- **Directives only count at the top level.** A directive nested in a list or another container, or a bold-wrapped
  marker (`> **[!SCHEDULE-STATE]**`), is an error (`misplaced-directive`). It is never silently ignored.

## Schedule files and generated outputs (decided and implemented 2026-10-25)

- **Glued blocks (decided 2026-11-08):** Markdown keeps a quote going through a line without `>` that follows it
  directly (a lazy continuation line, e.g. a stray `.`) and through quoted lines without an empty line, so the next
  marker sits inside the block above. That stays `misplaced-directive` (codes are contract), at the marker, but the
  message is plain, without Markdown jargon: "line N seems to be a stray line between two blocks; put a blank line
  above and below it (or delete it), so this block starts on its own" when a stray line glued them (quoting that
  line with "> " is never suggested: the block above would still swallow the marker), and "Did you mean to put a
  blank line above? Without it, this block continues the previous one." when only the blank line is missing. No example, since the generic marker example misled. The block above stops at the culprit
  (or the marker), so its swallowed lines raise nothing else. `internal/document/glued.go`; fixtures
  `error/blocks-glued-by-lazy-line`, `error/blocks-glued-after-range`, `error/blocks-without-blank-line`.
- **Suffix `*.canned-schedule.md`** for schedules tracked in a repo, e.g.
  `schedules/on-call.canned-schedule.md`. `.schedule.md` was rejected as too generic (cron jobs, GitHub Actions
  `on: schedule`, shift plans), because globbing tools (hook, render task, rumdl ignores, the Sphinx idea) would trip
  over unrelated files; `.canned.md` and `.cs.md` don't explain themselves. Issue templates and golden inputs don't
  match the glob. The CLI itself never looks at file names; a check that the file name matches the H1 belongs in a
  task or a pipeline. Since the playground's proposals derive the name from the H1 (see "Self-hosted playground and
  proposals"), that check is worth building.
- **Generated files sit next to the source** and are **gitignored by default**, with the pattern limited to the catalog
  folder (`/schedules/*.canned-schedule.json`, `.svg`, `.txt`), so unrelated files are never caught. Exception: an
  SVG that should show on GitHub (README) is committed, with a drift check in CI (render, then `git diff
  --exit-code`), the same choice the docs' recipe offers for MyST.
  - `.canned-schedule.json`: the canonical output.
  - `.canned-schedule.svg`: the week preview, with the canonical source embedded (below).
  - `.canned-schedule.txt`: the **text form**: the canonical Markdown with the ASCII preview in a `~~~text` fence
    after the H1. A top-level code block is prose to the parser, so the `.txt` is itself a valid input document that
    evaluates to the same output; the suffix only tells people it's plain text.
- **Canonical writer** (`internal/canonical`, next to `internal/myst`): emits only what the contract defines: H1, META
  (summary, `schema-version`, `x-*` items in source order), BASE, STATE blocks and ranges in source order. Drops
  prose, other alerts and links. Normalises spelling only: `HH:MM` times, no whitespace inside weekday expressions
  (`SAT, SUN` → `SAT,SUN`), one blank line between blocks. The author's grouping stays (`MON-WED,TUE` keeps its
  `repeated-weekday` warning), and ranges never change order. Text goes through `diag.Sanitize`. Test: every valid
  golden fixture, written canonically and evaluated again, gives the same `want.json`. The same
  writer serves the SVG embed, a later `canned-schedules fmt`, and the TOML converter's target.
- **SVG source embed:** `--svg-embed-source` (opt-in, because `x-*` values such as owners or issue links would travel
  with every shared picture) puts the canonical Markdown into SVG `<metadata>` as a namespaced element with the
  generator version as an attribute (e.g. `<cs:source media-type="text/markdown"
  generator="canned-schedules 0.2.0">`; until `0.1.0` also a `digest` attribute). XML-escaped text via the template's `html` builtin, not
  CDATA: user text could contain `]]>`. The canonical form rather than the raw source, so prose doesn't travel. The
  Markdown, not the JSON: the source regenerates everything, which ties the picture to its JSON. Reading
  it back works with any XML tool; an `extract-source` helper only if asked. Markdown stays the only input format.
- **New CLI outputs**, following the rules of the others (atomic, only without errors): `--json-output-file <path>`
  (before, JSON could only go to stdout, so one run couldn't print a preview and save the JSON), `--text-output-file
  <path>` (the text form) and `--output text` for stdout. The terminal gets colours under `--color auto`; files only
  with `--color always`. `--svg-embed-source` without `--svg-output-file` is `invalid-flag`. The text form and the
  SVG embed count as previews (`preview-approximate` applies).
- **Implementation:** `internal/canonical` (`Render`, `Text`; code spans get a longer backtick fence and space
  padding when a value needs it, the preview fence grows past any tilde run in the preview), `cli.Canonical`,
  `cli.Text`, `cli.SVG(opts, out, src, generator)`, `render.Source` in the SVG model (key `source`, always emitted,
  `null` without the embed; namespace `render.SourceNamespace`). Tests: `TestCanonicalRoundTrip` (every valid and
  warn fixture, canonical and text form, same output with warnings reduced to codes, canonical form a fixed point),
  `internal/canonical` unit tests (exact spelling, code spans parsed back by goldmark, fences), and
  `TestCatalogOutputs` (the render task's call; the text form and the source read back from the SVG with
  `encoding/xml` give the same `base` and `week`). The SVG template with a source is byte-identical under gomplate 5.2.0, and
  librsvg renders it. `xmllint --xpath 'string(//*[local-name()="source"])'` reads the source back.
- **Consumer example** (`examples/consumer/`): `mise.toml` (the pinned release via the `github:` backend and three
  tasks), `scripts/canned-schedule` (the tasks in POSIX `sh`, also runnable without mise), `canned-schedules.args`
  (flags for every call, one per line; the example sets `--error-unless-alert-pattern` to the five GFM alert types),
  `.gitignore`, the issue template, `schedules/office-hours.canned-schedule.md` (the GitLab template, so
  it can't drift) and `.github/workflows/schedule-request.yml`. `CANNED_SCHEDULES` overrides the binary,
  `CANNED_SCHEDULES_ARGS` the args file.
  - `schedule:render [file…]` (default: `git ls-files --cached --others --exclude-standard`, else `find`): one CLI
    call per file writes the three outputs and prints the text form (colour reaches a terminal through `mise run`).
    Keeps going after errors and fails at the end. Deletes the outputs of a source that failed, and (full runs
    only) outputs whose source is gone, but **never a file git tracks**. A plain CLI run still leaves earlier
    outputs alone.
  - `schedule:watch <file>` (decided 2026-12-11, moved into the binary 2026-12-12): `exec`s `canned-schedules watch`
    with the args file's arguments and the three outputs next to the file (see "Watch subcommand"), so `mise use`
    alone brings it. It needs a release with the subcommand: the example's pin moves with that release. Replaced a
    shell loop polling `cksum` every half second, which watched the args file too and removed the outputs when the
    file broke; now flags are read once and the outputs of the last valid save stay, the CLI's rule. `raw = true`, so
    Ctrl+C reaches it; mise doesn't pass a plain `kill` on, so `example:test` ends the process tree itself.
  - `schedule:check <file> [out-dir]`: `report.md` (markdown-gfm), `report.json`, `comment.md` (first line the
    marker `<!-- canned-schedules:issue-preview -->`, then the report, and for a valid request the text form in an
    8-tilde fence) and, when valid, `schedule.json`, `schedule.txt` and `schedule.svg` (`--svg-theme auto`, no
    source embed). Issue bodies arrive with CRLF line endings; that works.
  - `schedule:pre-commit`: checks the **staged** content (`git diff --cached --name-only --diff-filter=ACMR`, then
    `git show ":$f"` into a temporary directory at the same relative path, so reports name the repo path), and exits
    with the worst code (1 document errors, 2 usage). Installed with `mise generate git-pre-commit --write --task
    schedule:pre-commit`.
  - Task arguments use mise's `usage` spec. With `usage`, mise passes arguments only as `$usage_<name>`; a variadic
    one is a shell-quoted string, unpacked with `eval "set -- ${usage_file:-}"` (checked with quotes, spaces and
    `$(…)` in names).
  - The issue workflow (step 1 of #38, see "Companion tooling") writes the body to a file from an env var, exactly
    (`printf '%s'`, no added newline), reads `canned-schedules.args` and calls the companion's action, pinned to its
    commit SHA. The action uploads the SVG unzipped (valid requests only) and every file as one zip, then keeps one
    comment. The workflow runs on `opened`, `reopened` and `edited` when the body contains `[!SCHEDULE` or the issue
    has the `Schedule` label, which the action sets and removes (see "Issue trigger and label"), one run per issue
    (`concurrency`
    with `cancel-in-progress`), with `contents: read` and `issues: write` only (job permissions replace the workflow's,
    so both are listed): it never writes to the repository. `schedule:check` stays as the local task.
  - **mise's `github:` backend** checks a download against the SHA-256 digest the GitHub API records for the asset,
    then looks for GitHub artifact attestations and SLSA provenance. It doesn't check the GPG signatures. Adding
    `actions/attest-build-provenance` to the release workflow would make every consumer's mise verify provenance.
  - The example pins `0.4.0`, the first with `--sample-interval 15` as the default and `--svg-week-only` (`0.3.12` was the
    first with `watch --highlight-changes`, which the example's `schedule:watch` passes on, and
    `representation.ascii.ruler-labels`, `0.3.11` was the first with `canned-schedules watch`, `0.3.10` the first whose editor kit marks broken range items, explains them in VS Code hovers
    and runs in Restricted Mode, `0.3.9` the first whose library has `EditorKit`, `0.3.8` the first with `editor-kit`, which
    the example's `schedule:editor-kit` needs, and the playground editor's state bars, `0.3.7` bundled `@codemirror/lint` 6.9.8, `0.3.6` was the first with the warning
    `end-one-minute-early`, `0.3.5` the first whose
    playground uses Noto Sans Mono for its code, `0.3.4` the first that
    allows http proposal targets on this machine, `0.3.3` the first
    with the playground's `site.json`, the site zip and `CheckSite`, `0.3.2` the first whose library has
    `Result.HasDirectives`, `0.3.1` the first with `occurrences` in the output, `0.3.0` the first with `constraints`, `0.2.3` the first whose library doesn't
    link the Sphinx kit, `0.2.2` the first with `?arg=`,
    preset flags and locked links on the page, `0.2.1` the first with the Go library, `0.2.0` was the first without `digests`, `0.1.0` the
    first regular release, `0.0.1-pre.6` the first with the date as `schema-version`, `0.0.1-pre.4` the first with provenance attestations, which mise
    verifies on install). Bump it
    in the same PR that prepares a release, then tag right after the merge, so the release's own README and example
    reference it; `example:test` builds from source, so CI passes before the tag exists. If the release run fails,
    the draft and tag can be deleted and the same version tagged again, since nothing was published.
  - `.pre-commit-hooks.yaml` in this repo (`language: golang`, `entry: sh -c` looping over the files, since the CLI
    takes one file per call) for teams without mise; checked with `pre-commit try-repo`.
- **Tasks in this repo:** `golden:check`, `release:smoke <archive> [--dir]` (`shell = "bash -c"` for the Windows
  runners), `release:verify <dir>` (a throwaway `GNUPGHOME` with only `release-key.asc`, so no other key of the
  user's can satisfy a signature; `VALIDSIG` must name the release fingerprint; the site zip has no `.sig` and is
  checked through the signed `checksums.txt`), and `example:test`
  (`examples/test-consumer.sh`: the example's tasks in a throwaway git repo with the binary built from the checkout,
  `MISE_DISABLE_TOOLS` skipping the pinned release). The release key's public half is committed as
  `release-key.asc` (no email in the user ID, on purpose) and published on `github.com/iilei.gpg`, keys.openpgp.org
  (findable by fingerprint only, since it has no email) and keyserver.ubuntu.com.
- **AWS example (decided 2026-11-18):** `examples/aws` holds the AWS recipes of `docs/aws.md` as working files, and
  `TestAWSRecipesMatchTheExample` keeps the two identical. `mise run example:aws` (`examples/test-aws.sh`, checks in
  `examples/aws/test/verify.py`, standard library only) applies them to a local `aws-emulator`: on a free port, telemetry
  off, schedules rendered by this checkout. **It can't reach a real account:** it drops every `AWS_*` variable and config
  file of the caller, blocks non-loopback traffic through a dead proxy (after `terraform init`), and stops unless the
  endpoint is loopback and the account is `000000000000`. It replays the stored crons against `week` and checks plans and CLI calls. It
  isn't part of `check` or CI, because the emulator isn't on the runners. Since 2026-12-13 it counts as the recipes'
  verification (item 4 under "Open"); the emulator can't delete EC2 scheduled actions yet and doesn't run actions at
  their times. Terraform, the AWS CLI and jq
  are pinned as tools of that task only, so regular runs don't install them. The AWS provider is pinned exactly in
  `infrastructure.tf`, under the two-week rule.
- **On-call example (decided 2026-11-18):** `examples/aws/on-call/main.tf` turns a schedule into one EventBridge Scheduler
  schedule per shift start, each writing a ready-made JSON value to one SSM parameter (no Lambda):
  `on_call_previous`, `on_call_current` and `on_call_next`, each `{id, dow, time}`, where `id` is the state id (display names aren't in the output). **Terraform
  never builds or edits a cron:** each entry of `occurrences` is one schedule with its `cron.aws` unchanged, and the neighbours
  are the entries before and after it. **The week repeats** (the tool's model: no dates),
  so Sunday's last shift hands over to Monday's first; a different roster is a new deployment. `example:aws` runs the
  page's `on-call-roster` preset and a rota with repeated shifts through it, and writes each schedule's input to the parameter itself,
  because the emulator doesn't fire schedules.
- **Live on-call test (built and passed 2026-12-13):** `mise run aws:live` (`examples/test-aws-live.sh`,
  `examples/aws/live/`) deploys the on-call recipe unchanged to a real account, plus a REST call per shift start (a
  second schedule per shift start puts an event on a bus of its own; a rule hands it to an EventBridge API destination
  with an API key, so still no code runs; numbers from `contacts.json`, keyed by state id) and a recording stand-in (an
  API Gateway REST API that needs the key and writes each call to SQS; Lambda was explicitly denied in the sandbox). A
  rota rendered by the checkout hands over three times, 7, 10 and 13 minutes out; the checks want the parameter and
  exactly one PUT with the right number per shift start. Guards: `ALLOW_CANNED_SCHEDULES_AWS_TEST=true`, `AWS_PROFILE`,
  `CANNED_SCHEDULES_AWS_TEST_ACCOUNT` must match, eu-central-1 only, `LC_ALL=C` (weekday names), every name starts
  with `cs-live-`, teardown in a trap, and `sweep.sh` removes leftovers by name before a run and checks after it.
  `policy.json` is the profile's managed policy (inline is capped at 2048 characters); the account also needs the
  API destinations' service-linked role, which the first run creates. Scheduler fires within the minute: the calls
  arrived 20–30 s after the shift start. Not in `check` or CI (billable).
- **CI calls mise tasks only:** a workflow prepares the environment and runs tasks, so every failure reproduces
  locally with the same command. `check.yml` runs `golden:check`, `check`, `api:diff` (into the job summary),
  `coverage`, `test:wasm`, `web:build` and `example:test`; the release build job runs `api:diff --release`; the release smoke job runs `release:smoke` with `install: false` and
  `MISE_TASK_RUN_AUTO_INSTALL=false`, so five runners don't install Go and Node. Publishing steps (`goreleaser
  release`, `gh release edit`, posting issue comments) stay in workflows: **tasks never talk to GitHub**, so a local
  run can't post anything. Issue bodies reach tasks only as files (written from an env var, never interpolated with
  `${{ }}`); task scripts are POSIX `sh`.

## Companion tooling (decided 2026-11-08, #38)

- **A separate project, not this repo.** Everything that talks to a forge (issue comments, uploads, reviews, publishing,
  housekeeping) lives in a companion project: a Go binary built on the
  library (below) from step 1 on, wrapped by a thin GitHub Action and a GitLab CI/CD component that only install and
  run it, so later steps extend the binary instead of rewriting shell steps. This repo
  keeps its guarantee whole: nothing here calls a forge API (apart from its own CI and release), and forge clients,
  tokens and their dependencies stay out of `go.mod`, the SBOMs and Dependabot.
- **It imports a Go library, not the CLI (decided 2026-11-08, revising the same day's "runs the released CLI").** One
  small facade package at the module root (`github.com/iilei/canned-schedules`, package `cannedschedules`); everything
  else stays under `internal/`. The companion pins the module in its `go.mod`, the same tag as the binary release, so
  it is one binary on a runner: no download, no subprocess, typed diagnostics.
  - **What is contract:** the facade's exported API, under the module's semver (before 1.0 a breaking API change raises
    the minor, like a new `schema-version`; after 1.0 it needs the `/v2` path). Checked by `apidiff` (see
    `api:diff` below). The CLI's flags, exit codes and stdout stay a human interface and need
    no contract of their own; the CLI becomes a user of the facade, so the two can't drift. `schema-version`, the
    JSON schemas and the output types are unchanged: the facade's output types mirror them.
  - **Keep it narrow:** only what a consumer needs, so refactoring `internal/` stays free. `internal/web.Evaluate`
    (the WASM page's facade) is the precedent.
  - **Implemented (2026-11-08):** `cannedschedules.go`, `types.go`, `svg.go` at the root, on top of the CLI's own
    pipeline functions (`cli.Evaluate`, split out of `cli.Run`, plus `cli.JSON`, `cli.SVG`, …), so library and CLI
    can't produce different results.
    - `Evaluate(src []byte, opts *Options) (*Result, error)`; `nil` options are the defaults (a pointer because
      `Options` is large). The error only wraps `ErrInvalidOptions` (a sample interval or downsample that doesn't
      divide 60, `Base` with `RequireBase`, a bad `AlertPattern`, anchored by the library); document and config
      problems are `Result.Diagnostics` (`Severity`, `Code`, `Message`, `Example`, `Line`, `Column`, with message and
      example sanitized like every CLI output).
    - `Options`: `SampleInterval`, `RequireBase`, `Base`, `AlertPattern`, `Config []ConfigOverride{Path, Value}`
      and `Preview *PreviewOptions{Downsample}`. **A preview is planned up front**, as with the CLI's preview flags:
      only then does the output carry `preview-approximate`, and the preview renderers return `ErrNoPreview`
      without it, so a library user never gets different warnings than a CLI run with the same previews.
    - `FileName(name) string` and `FileSuffix`: the catalog file name for a schedule's H1 (`schedule.FileName`), for
      catalog checks such as the companion's merge request review.
    - `EditorKit(opts, version) (files, diagnostics, error)` and `EditorKitVersion(versionFile)` (decided 2026-12-06,
      a compatible addition): the editor kit as `canned-schedules editor-kit` writes it (only `opts.Config` shapes
      it; `version` stamps the files, empty means the module's; anything but a release or `dev` wraps
      `ErrInvalidOptions`, so a version read from a committed file can't inject text), and the version a kit's
      `VERSION` names. For the companion's drift check: build again with the committed kit's version and compare,
      so only a changed config or generator shows. `EditorKitDir` is `.editor-support`.
      `TestEditorKitMatchesTheCLI` requires the CLI's bytes.
    - `CheckSite(siteJSON) []string`: the problems of a self-hosted playground's `site.json`, empty when the page
      will use it (for tools that write one, such as the companion's `playground build`).
    - `Result`: `Output *Output` (nil on errors), `Diagnostics`, `Valid()`, `HasDirectives()` (whether the text
      holds any schedule marker, for bots that check every issue), `JSON()` (the CLI's exact bytes),
      `Canonical()` (for proposals and the review's digest), `Text(color)`, `ASCII(color)`, `SVG(SVGOptions)`, `Report(file)`. Renderers of
      an invalid document return `ErrInvalidDocument`.
    - `SVGOptions`: `Theme` (`ThemeAuto` when empty, `ThemeLight`, `ThemeDark`), `EmbedSource`, `Generator` (empty
      means `canned-schedules <this module's version>` from the build info, the dependency's version in a
      companion), `Annotations`.
    - `RenderSVG(out *Output, opts *Options, o SVGOptions)` renders a stored output with `opts.Config` and
      `opts.Preview` only; it validates the output against its schema and requires every state it names in the
      config. `EmbedSource` is refused there (no document).
    - `Report` is opaque: `JSON()`, `Markdown()`, `Text()`, `Errors()`, `Warnings()`; the structure is the JSON
      report's schema.
    - `Output` and its parts mirror `schedule.Output` field by field, converted through JSON.
    - **Tests:** `TestGoldenParity` runs every golden fixture through the library and the CLI pipeline with the same
      options (flag-error fixtures skipped) and requires identical diagnostics, JSON, encoded `Output`, reports,
      canonical form, ASCII, text form, SVG and `RenderSVG`; `Example` tests are the godoc. The root package is in
      `test:wasm`.
    - **`api:diff` (decided 2026-11-08):** `apidiff` (`golang.org/x/exp/cmd/apidiff`, pinned in `mise.toml` as a
      pseudo-version at least two weeks old; x/exp has no tags, and Dependabot doesn't read mise) compares the root
      package with the newest regular release (no pre-release suffix) the code contains, from that tag's export data
      written in a throwaway worktree. Without flags it only prints the compatible and incompatible changes: a PR
      can't know the next version, and before 1.0 a break is allowed with a new minor. `check.yml` puts the output
      into the job summary (checkout with `fetch-depth: 0` for the tags). `--release <tag>` (the checked-out tag) is
      the gate: incompatible changes need a new minor before 1.0 and a new major after; the release workflow's
      build job runs it before goreleaser, so a too small bump fails before any draft exists (delete and re-tag, as
      for any failed release run). `--base <ref>` overrides the base. Only the root package: gorelease was rejected
      because it always takes the whole module. A base without the library (`v0.2.0`) reports everything as new.
      An API break without a data break raises the minor but keeps `schema-version`.
    - **`schema` and `templates` are not stable API:** they sit outside `internal/` only because `go:embed` can't
      reach parent directories; their package docs say so, and `api:diff` ignores them.
    - **The library never links the Sphinx kit (decided 2026-11-09):** the kit (`internal/sphinxkit.Kit`, with the
      embedded fonts in `assets`) is built by its only two users, the CLI binary (`--sphinx-kit-output-file`) and the
      page (`web.SphinxKit`), from `cli.Config(opts)`; `internal/cli` doesn't import `internal/sphinxkit`. So the
      root package doesn't depend on `assets` (`go list -deps .`), and an importer like the companion can render
      SVG, ASCII and the text form without the kit, its fonts or their licences. The kit and MyST stay outside the
      library's API.
    - **Not done yet:** moving `cmd/canned-schedules` and `internal/web` onto the facade (optional: parity is
      tested).
  - **Licence:** importers are bound by FSL-1.1-ALv2, like users of the binary.
- **The companion project (decided 2026-11-08):**
  - **Name:** `github.com/iilei/canned-schedules-companion`, public; the binary has the same name. The
    `canned-schedules-` prefix sorts it next to the core and gives mise `github:iilei/canned-schedules-companion`;
    `-bot`, `-ci` and `-forge` were rejected because the binary runs locally too, `-shelf` because step 1 isn't
    about the shelf (since 2026-11-21 called the catalog).
  - **The binary is the core of the design,** usable locally as well as in CI: for reproducing CI, for forges other
    than GitHub and GitLab, and for teams without an issue bot. Every step splits into a **local part** (files in,
    files out; no network, no tokens, the core's guarantees) and a thin **forge part** (posting, opening, uploading).
    The Action and the GitLab component only install the binary and run it.
  - **Commands are `<step> <verb>`,** and the verb says whether it writes to a forge: local `render`, `prepare`,
    `check`; forge `post`, `open`, `publish`, `retire` (e.g. `preview render` / `preview post`, `publish prepare` /
    `publish post`, `housekeep check` / `housekeep retire`). Forge verbs support `--dry-run` and take the forge
    explicitly (`--forge github|gitlab`), never guessed from `GITHUB_ACTIONS` or `GITLAB_CI` (hidden state, as with
    the rejected custom prefix). Markers are `<!-- canned-schedules:<step> -->`.
  - **Action** at the repo root (`uses: iilei/canned-schedules-companion@v…`), subfolders once there are several
    steps. On GitHub the binary can't upload workflow artifacts itself: render → `actions/upload-artifact` → post
    with the links.
  - **Versions:** its own semver from `v0.1.0`, independent of the core, which its `go.mod` pins and its release
    notes name; the core's release pipeline (goreleaser, signing, attestations, install via mise) is reused.
  - **Licence: FSL-1.1-ALv2, like the core.** The binary compiles the core in, so a permissive licence for the
    companion's own code would free little (every copy of the binary is bound by the core's terms anyway) and
    confuse more; and a hosted request bot, the likeliest commercial product, is closer to the companion than to the
    core. Apache-2.0 only if outside contributions (adapters for Forgejo, Bitbucket, Azure DevOps) need it, since
    loosening later is easy and the reverse isn't. `THIRD_PARTY_LICENSES.md` lists the core with its licence; no
    CLA.
  - `examples/consumer/scripts/canned-schedule` is the shell version of the local part, for repos without the
    companion; the example's issue workflow calls the companion's action.
- **GitLab:** a catalog component needs a GitLab project with a top-level `templates/` directory (taken here by the
  Go templates), another reason for the separate project.
- **What stays here:** the forge-free parts (the library, `schedule:check` and its outputs) and `examples/consumer`,
  whose workflow calls the companion's action for step 1.
- **Step 1, issue feedback** (designed in the issue's comment): one comment per issue, found by the marker
  `<!-- canned-schedules:issue-preview -->` and the bot author, edited in place; on GitHub the text form inline and
  the SVG as a workflow artifact (GitHub strips inline SVG and `data:` URIs, and bots can't attach files); on GitLab
  an issue webhook calls the pipeline trigger URL (`TRIGGER_PAYLOAD`), the SVG goes through the uploads API and
  shows inline in a note (a project access token; `CI_JOB_TOKEN` can do neither). Steps that write to a forge say
  so in their names and support a dry run. Left for later: `source.md` in the artifact (the body hash and the tool
  version in the marker are decided, see "Issue trigger and label").
  - **Built in the companion (2026-11-08):** `preview render` (the files and comment of `schedule:check`, byte for
    byte, except the comment's marker line, which carries the stamp since companion `v0.2.0`) and `preview post
    --forge github` (canned-schedules-companion #2, #3).
- **Previews are CI's job; the playground link is opt-in (decided 2026-11-08).** By default the comment carries the
  report and the text form, and the files stay where the team's workflow puts them, so nobody has to wonder where a
  request's data lands (company restrictions). The bot never links to the public Pages site. A team that hosts the
  preflight page itself (`mise run web:build`, served from its own Pages site or intranet) opts in with the
  companion's `preview render --fiddle-link-base-uri <https URI>`: the comment then ends with "Try this schedule in
  the playground and see its week", linking to that page with the schedule in `#doc=` (base64url, no padding, as
  `fromHash` in `web/app.js` reads it). Browsers never send the fragment to the server, so the schedule stays in
  the reader's browser even on the team's own host. Valid requests travel in canonical form, invalid ones as
  written, so the playground marks their errors; links over 32 KiB give way to a notice. The label names the
  playground (the full page with its editor): a week-only view (`?show=week`) was discussed but not built.
  - **Considered and rejected:** the public page as a default link target (data would leave the forge without the
    team deciding it), and an image URL from the page (Pages is static: an `<img>` or GitHub's image proxy never
    runs the WebAssembly, so it can't return an SVG).
  - The page as a release asset is decided, see "Self-hosted playground and proposals".
- **Self-hosted playground and proposals (decided 2026-11-21).** A team hosts the page itself, set up for its catalog,
  and a valid schedule goes from the editor straight to the forge as a merge request (or an issue).
  - **Built so far (2026-11-21): the Go side.** `schema/site.schema.json` (a compatible addition, same date, published
    with the others); `web.CheckSite` (WASM `cannedSchedules.checkSite(json)` → `{site, errors}`): the schema, then
    the URL templates (only the three placeholders, the required ones per target, https with a host, no user info or
    fragment), `catalog.dir` without `..`, and the flags through `checkLink` (a site may set exactly a link's flags)
    and the CLI's parser. A site with any error isn't used at all; the result carries the defaults (`dir`
    `schedules`, `max-length` 8000, `update` as `{url, prefill}`) and lists rather than nulls. `file` in the
    evaluate result comes from `schedule.FileName` (`FileStem` plus `FileSuffix`), only for a valid document.
  - **The page (2026-11-21):** `app.js` fetches `site.json` (`cache: no-cache`) beside the WebAssembly, checks it
    with `checkSite`, and on errors shows them in red under the options and runs without the site. The site's `args`
    come first in `linked()` (site, preset, link), so the Equivalent CLI flags box shows them and a preset's or link's
    flags win on the same path; a note counts them, with no Drop button. `name` goes under the title and into the
    document title. A page with a `site.json` calls itself a playground (heading "canned-schedules playground", tab
    "<name> · canned-schedules playground", the home link's label), even when the file has errors, since it is still
    a team's copy; without one it stays the preflight page (`nameAsPlayground`, 2026-11-21). The SVG's and the Sphinx
    kit's generator follow (`web.Playground`). The proposal box under the status line appears only for a valid
    document with a fitting target:
    **Propose new schedule** (`create`) or **Propose change** (`update`, when `catalog.names` has the file's stem),
    and **Open as issue**; a note names the file. A click fills the template (`{path}` keeps its slashes) with the
    text the result was checked from and opens a new tab (`noopener`); without prefill or above `max-length` the
    schedule goes to the clipboard first and the note says where to paste it. `propose.fork` (a plain https URL)
    adds "Not a member of the project? Fork it first". The URL rules live in Go (`checkTemplate`), not the schema,
    so a wrong template gets one clear message (jsonschema's `oneOf` reported both branches).
  - **`{content}` is verbatim (decided 2026-11-21):** exactly the text the result was checked from, prose, comments
    and an ASCII preview fence included as they stand (a text form's fence may be stale; nothing refreshes or strips
    it). Not the canonical form: it rewrites the author's text, drops the issue's "Why this schedule", and would pick
    a form for the author once the compact form exists. Normalising catalog files is CI's job (a canonical-form
    check, later `canned-schedules fmt`). The compact form's conversions (an update keeps the file's form, a new file
    takes `catalog.form`) are the only exception, and only when the target needs the other form. Checked in Chrome
    against the GitHub demo (change: edit page plus clipboard; new: new-file page prefilled with the canonical form;
    issue) and with an http `site.json` (refused, page runs without it). The site zip ships with
    every release (see "Licence and releases").
  - **The library checks site.json too (2026-11-21):** `cannedschedules.CheckSite(siteJSON) []string` (a compatible
    addition). The check moved to `internal/site`, and the flag rules links, presets and sites share to
    `internal/linkargs`, because `internal/web` links the Sphinx kit, which the library must not
    (`TestLibraryDependencies` runs `go list -deps .`; skipped where `go` isn't on the path, as in `test:wasm`).
  - **http for loopback hosts only (decided 2026-11-21):** proposal targets need https, except on this machine
    (`localhost`, `*.localhost`, `127.0.0.0/8`, `::1`; `site.Loopback`), as browsers treat those as secure contexts
    too. For a forge in Docker (the local GitLab demo with Pages); a compatible relaxation. Lookalikes such as
    `localhost.example.com` stay refused.
  - **The site's flags win (decided 2026-11-21):** the page passes them separately (`evaluate(markdown, args,
    linkArgs, siteArgs)`, `web.EvaluateSite`), and they come last, after the link's, the preset's and the page's
    own, so nothing loosens the team's check. A link or preset flag the site sets (same flag; for `--set-config-at`
    the same or an overlapping path, `linkargs.Conflicts`) is an `invalid-flag` error and the link's flags are left
    out, as for a disallowed link flag. A site may set `--sample-interval` (`linkargs.CheckSite`), which changes
    what is valid; the page shows the value in the control and locks it, and locks the States panel when the site
    sets the states. The palette stays free (look only). Before this, a link could loosen a site's
    `--error-unless-alert-pattern` or `--require-base`, and the page would offer to propose what CI then rejects.
  - **Companion `playground build` (planned 2026-11-21):** the binary writes `site.json` only (the local part:
    flags from `canned-schedules.args`, `catalog.names` from the catalog folder, URL templates from forge, server,
    project and branch, optionally `name` and `fork`), checked with `CheckSite` before writing. The wrappers download
    and verify the zip (signature on `checksums.txt`, then the hash), unzip it and publish: a GitLab `pages` job with
    `public/`, GitHub's `upload-pages-artifact` and `deploy-pages`. Run on every merge to the default branch, so
    `catalog.names` stays current. The docs say `site.json` is as public as the Pages site (for private catalogs:
    restrict GitLab Pages to members; GitHub depends on the plan).
  - **The page stays in this repo**, not a playground repo of its own. It wraps `internal/web` (trace, highlights,
    `jsonmap`, `htmlpreview`, MyST, the Sphinx kit), which another repo can't import, and its tests (`TestPresets`,
    `TestPalettes`, `TestHighlightInkContrast`, `test:wasm`) check Go and page together. A split would turn the
    evaluate result into a contract between two repos. The boundary that matters is forge-free versus forge-facing:
    the page is forge-free; deploying it and knowing forge URLs are the companion's.
  - **Core:** the built site as a release asset, `canned-schedules-site_<version>.zip`, signed and listed in
    `checksums.txt`, so a team hosts exactly the version its companion pins. The page reads an optional `site.json`
    next to `index.html` at startup, validated by its own schema. It is a separate file, so the zip stays
    byte-identical to the signed asset. Keys:
    - `args`: the site's flags in the format of `canned-schedules.args`, the same file the bot uses, so a schedule
      valid in the playground is valid in CI. Checked like `?arg=`, applied like a locked link the reader can't drop.
    - `catalog`: `dir` (default `schedules`), `names` (the existing schedules' slugs, i.e. file names without
      `.canned-schedule.md`) to choose between a new file and a change, and `form` (`markdown`, `compact` or `any`, the default) for new files.
    - `propose`: URL templates `create`, `update` and `issue`, https only, with the placeholders `{path}`, `{content}`
      (the schedule verbatim, see below) and `{name}`, filled with `encodeURIComponent`. `update` may be `{"url": …, "prefill":
      false}`: copy the schedule to the clipboard, then open the page. Above `max-length` (default 8000) the page
      copies and opens the empty form instead.
    - optionally a name and footer, so a team's instance doesn't pass itself off as the public page.
  - **The core knows no forge URL shapes:** it only fills placeholders; the companion writes the templates. The
    proposal buttons show only while the document has no errors.
  - **Targets come from `site.json` only, never from `?` parameters,** or a crafted link could send a schedule to any
    URL. The public Pages site ships without `site.json`, so it has no proposal buttons; the bot still never links
    to it.
  - **The file name comes from the H1,** derived once in Go and returned as `file` in the evaluate result: lower case,
    spaces become `-`, then `.canned-schedule.md` (`Night Shift` → `night-shift.canned-schedule.md`). The name rule
    already rules out `/`, `..` and everything else. A schedule whose name exists in `catalog.names` gets the `update`
    link, otherwise `create`; a stale list only means the forge reports that the file exists.
  - **The suffix follows the form (decided 2026-11-21),** once the compact form exists: `night-shift.canned-schedule.md`
    for Markdown, `night-shift.canned-schedule` for compact, so CI picks `--input-format` from the proposed file's
    name. Both forms write the same outputs (`night-shift.canned-schedule.json`, …), so one slug must never have two
    sources:
    - **Matching is by slug:** `names` keeps its meaning (slugs of Markdown files); compact files get a list of their
      own, `catalog.compact-names` (optional, a compatible addition), so the page knows each file's form. A slug in
      either list gets `update`; a slug in both is a `site.json` error.
    - **An update keeps the catalog file's form:** the page converts the editor content to that form (the switch's
      conversion) before filling `{content}`; a change of form is a deliberate rename, never a side effect of the
      toggle.
    - **A new file takes `catalog.form`:** `markdown` or `compact` fix the form for the team, whatever the reader's
      toggle says; `any` follows the toggle.
    - **CI rejects two sources with one slug** (`schedule:render`, the merge request check), naming both files, so a
      stale `catalog.names` can't slip one through.
  - **Companion:** `playground build --forge gitlab|github --project … --branch … --catalog-dir … --args …` (a local
    verb, values passed explicitly as everywhere) fetches the pinned core's site zip, checks it against the signed
    checksums and writes `site.json`. An Action subfolder and a GitLab component deploy it to Pages. Redeploy on every
    merge to the default branch, so `catalog.names` stays fresh. Self-hosting without the companion: download the
    zip, verify the signature, write `site.json` by hand, serve it from any static host.
  - **GitLab first, merge requests as well as issues.** Verified 2026-11-21 on GitLab CE 19.4.1 (the local instance)
    and on github.com as a collaborator (the demo repo):
    - New file: GitLab `/-/new/<branch>?file_name=<dir/file>&content=…` and GitHub
      `/new/<branch>?filename=<dir/file>&value=…` (not officially documented) both prefill folder, name and content.
    - Change a file: neither forge prefills an existing file's edit page, so `update` is `{"url": …, "prefill": false}`
      on both (the page copies and opens). GitHub ignores `value` on `/edit/…`; GitLab 19.4 renders `?content=` into
      the page, but its editor then loads the stored file through the API (`getRawFile` whenever a file path is set),
      so the text is lost. Found on 2026-11-21 while writing `docs/stories/shift-swap`; the earlier note here said
      GitLab replaced the text.
    - Issue: GitLab `/-/issues/new?issue[title]=…&issue[description]=…`, GitHub `/issues/new?title=…&body=…`
      (documented).
    - Non-members on GitLab: 404 on new, the read-only view on edit (content lost) until they have a fork; then
      commits go to `patch-N` in the fork and end on the prefilled new merge request form. Not tested on GitHub.
    - URL length: about 8 KB on GitLab, then 414; GitHub documents 414 for URLs that are too long.
    - Not settable from a URL on GitLab: branch name, commit message, merge request title.
  - **The merge request route skips the issue.** The MR pipeline recognises a request by the changed
    `*.canned-schedule.md` files, checks them, posts the report, sets the label and renames the MR from the H1.
    Whether to merge stays the repo's setting. The setup docs recommend a protected default branch: members with push
    rights could otherwise commit straight to it from these pages.
  - **Non-members on GitLab need a fork first:** the page shows a hint with a fork link; `site.json` says whether
    readers are expected to be members.
  - **Issues from the playground use no issue template:** title `{name}`, body the canonical form. The templates are
    the entry point for people who start on the forge.
- **Issue trigger and label (decided and implemented 2026-11-21), the same on GitHub and GitLab.** In the companion
  since `v0.2.0` (with core `v0.3.2` for `Result.HasDirectives`); the templates here set no `Schedule` label any
  more, and the example workflow triggers on the directive or the label.
  - **A check runs when the body contains a schedule directive** (`[!SCHEDULE-`, case-insensitive) **or the issue has
    the label.** On GitHub the workflow's `if:` filters cheaply (`contains()` ignores case for strings); on GitLab the
    companion filters the webhook's events. A title marker was considered and rejected: GitLab templates can't set
    the title, and one rule on both forges is easier to explain.
  - **The companion stays silent** (no comment, no label) when the body has no directive, so issues that only quote
    the syntax in backticks or a code block get nothing. The library answers it with `Result.HasDirectives()` (added
    2026-11-21, a compatible addition): every marker the parser recognises (top-level, also with an unknown or
    missing kind, the old colon form, misplaced ones) counts, code doesn't. `Valid()` can't tell, because a heading
    and prose make a valid, empty schedule and text without a heading is invalid.
  - **The label means "holds a valid schedule", and only CI sets it:** valid adds it, invalid removes it and the
    comment carries the report. So the templates stop setting `Schedule` (GitHub `labels:`, GitLab `/label
    ~Schedule`), which also needed label rights the author may not have. The label stays in the trigger, so a run
    still removes it after an edit breaks the schedule, even without a directive left in the body.
  - **No loops:** a label set with `GITHUB_TOKEN` starts no workflow; on GitLab the webhook fires for the bot's own
    label change too, so the companion skips events whose `changes` touch only labels.
  - **Idempotent by digest, not by timestamp:** the marker records what was checked,
    `<!-- canned-schedules:issue-preview sha256=<body> tool=<version> args=<sha256 of the args> -->`, and a run that
    finds its own comment (marker and bot author) with the same three values stops. The body is hashed after the same
    line-ending handling the check uses. Before posting, the run checks that the body hasn't changed, and otherwise
    drops its result (the next event's run takes over). A skipped run leaves the label as the stored result says,
    and puts it back if someone removed it by hand. Timestamps were rejected: `updated_at` moves with every comment
    and label, "last body edit" is a different field on each forge, a run racing an edit can record the wrong
    order, and a new release or changed args must recheck the same body. The hash leaks nothing (the body is public
    on the issue), and only the bot's own comment counts, so nobody can plant a "skip".
- **Every merge request comes from its author's own account (decided 2026-12-13, built in the companion,
  `v0.4.0`):** the bot never opens requests or writes schedule commits. The issue preview's comment leads the author
  to their own request: the team's playground (`--fiddle-link-base-uri`, the recommended setup) or, without one,
  direct new-file and edit links. The companion's review links request and issue by the canonical form's digest
  (on the preview comment's second line), notes both sides and appends `Closes #N` to the request's description, so
  the merge closes the issue. The rule that the bot never links to the public Pages site stands. Live-tested on the
  local GitLab (2026-12-13). The companion's CLAUDE.md has the details.
  - **Promotion is gone** (step 2, decided 2026-11-21): a `Schedule approved` label had the companion's `promote
    prepare` / `promote open` open the request with the issue's text. Removed without a deprecation release, because
    the request was the bot's and the issue's author only its claim. Approval now happens in the request, by whoever
    may merge. The recorded stories (Classroom Capacity, Nighthawks) still show it, under a note.
- **Catalog versioning is git (decided 2026-11-21):** a catalog file's history is its commits, reviewed in merge
  requests; canned-schedules adds no version scheme. A consumer pins a commit or tag, and rolling back is a revert.
- **Step 3, publishing (designed 2026-11-21 and 2026-11-22, built 2026-11-22):** what a merged merge request changed in the
  catalog gets published, rendered by trusted code and tied to its review by digest, with its provenance; where it
  goes is the team's choice.
  - **Digests, as Docker writes them (decided 2026-11-22):** every hash in this step is a *digest* with its algorithm,
    `sha256:<64 hex>`, in the review's summary, the provenance, the manifest and the templates' `{digest}`. The prefix
    lets the algorithm change later as a new value rather than a changed meaning.
  - **The review vouches by digest only (decided 2026-11-22, revising "the review attaches its outputs"):** its stamped
    comment records each changed schedule file's **digest** (of the bytes as reviewed, with its path). It attaches no
    outputs for publishing: they would come from the merge request's own pipeline, which the merge request can change,
    so reusing them could publish crafted files under a correct-looking provenance (and their retention stops
    mattering).
  - **Content, not commits, ties the publish to the review (decided 2026-11-21):** squash and rebase merges give new
    commit SHAs, and author and commit dates are whatever a machine said, so neither identifies what was reviewed. On
    merge, the publish action / component asks the forge which merge request the pushed commit came from (GitHub
    `GET commits/<sha>/pulls`, GitLab `GET repository/commits/<sha>/merge_requests`, both work after a squash) and
    reads the digests from that merge request's newest review comment by the bot.
  - **Always rendered from the raw input (decided 2026-11-22):** the publish job, which runs trusted code, renders
    every changed schedule from the file as merged with the args file of the commit being published (the branch the
    merge request targeted, as it is after the merge), and puts the outputs under a path set by its inputs, together
    with the **raw input** and a **provenance file**. A file that doesn't render without errors fails the publish.
  - **A differing digest is a loud signal, not a block (decided 2026-11-22):** after a rebase, an edit after the last
    review, a conflict resolved in the merge, a file the review didn't cover or a merge request without a review, the
    schedule is published anyway with `reviewed: false` and a reason (`changed`, `not-reviewed`, `no-review`), and
    the publish posts a note on the merged merge request naming the file and both digests. Blocking was rejected:
    after the merge, git and the published files would disagree until someone re-ran it.
  - **Provenance** (the companion's file, not part of the core's output contract), from the forge's records rather
    than git metadata: the merge request (URL, number, title, author, **created at**, merged at, merged by, target
    branch), the schedule file's path and digest, the review (its comment's URL, the reviewed digest, whether they
    match and why not), the companion and core versions with the digest of the flags, and every output's digest. The
    merge commit SHA may be listed for reference, never used for matching. The digests stay out of the canonical JSON
    (see "No digests"); here they tie the published files to the review.
  - **One schedule is the unit, never the merge request (decided 2026-11-22),** so one schedule or many give the same
    structure:
    - **The path template names one schedule's folder** and is applied once per changed schedule; merge request
      variables have the same value for each.
    - **Files keep their catalog names:** `<slug>.canned-schedule.md` (the raw input), `.json`, `.svg`, `.txt`, plus
      `<slug>.canned-schedule.provenance.json`, so a consumer sees the names git shows, and
      they stay unique when a template leaves the slug out.
    - **`manifest.json` at the output root always holds a list,** `{"schedules": [ … ]}` (folder, files, digest,
      metadata per entry); one schedule is a list of one, a merge request without schedule changes an empty list.
    - **The post-fetch script runs once per publish** and loops over the list.
  - **Templates for the path and the metadata (decided 2026-11-22):** the same `{…}` placeholders as `site.json`, and
    every variable is allowed in both: schedule (`name`, `slug`, `path`, `digest`), merge request (`mr`, `title`,
    `author`, `merged-by`, `created-at`, `merged-at`, `merged-date`; times from the forge, UTC), origin (`forge`,
    `host`, `project`, `branch`) and run (`tool-version`, `core-version`), plus `reviewed` (`true`/`false`). Values
    print in full (`{mr}` unpadded, `{digest}` with its prefix).
    - **Helpers, chained with `|`:** `toLower`, `toUpper`, `reverseByDotDelim` (`gitlab.example.com` →
      `com.example.gitlab`) and `truncate N` (the first N characters, prefix included: `{digest | truncate 19}` is
      `sha256:` plus 12 hex). Nothing else: padding, replacing and the like are the post-fetch script's (`sed`).
    - **Designing the path is the user's job:** no required variable. Checked only so a run can't break: an unknown
      variable or helper is an error (a typo would otherwise vanish), and the path must stay inside the output
      directory (relative, no `..`), since values like the project or branch come from outside. The default is
      `{slug}/{mr}-{digest | truncate 19}`.
    - **Two schedules writing one file fail the run,** naming both and the path; `--force-overwrite` (input
      `force-overwrite`) opts out. The check covers the file paths of every manifest entry.
    - **Metadata:** an input with one `key=value` per line, the same template language, with a default set when
      empty. Values can be user-typed (names, titles), so the companion encodes them, not the script: each manifest
      entry has the map, an Artifactory form (percent-encoded `;key=value` matrix parameters for the PUT URL) and an
      S3 form (`aws s3 cp --metadata`, or `x-amz-meta-*` headers; lowercase keys, 2 KB in total, non-ASCII RFC 2047
      encoded), so the post-fetch script only passes strings on.
  - **Commands (decided 2026-11-22):** `publish fetch --forge …` (forge, read-only: finds the merge request and reads
    its review's digests) and `publish prepare` (local: renders, compares digests, writes the layout, provenance,
    metadata and manifest); a forge verb posts the note for a differing digest. The wrapper then runs the post-fetch
    script.
  - **A user-provided post-fetch script** then runs with the output directory, e.g. to upload to S3 or Artifactory or
    to commit to another repository. It runs only on pushes to the branch the merge request targeted (trusted code)
    with the job's secrets, which the team provides. Example scripts for Artifactory and S3 belong in the docs; a
    local Artifactory OSS in Docker serves as the GitLab test target.
  - **Built (2026-11-22), in the companion:** the review's digest block, `publish fetch`, `publish prepare`, `publish
    post`, the template helper `afterLast` and `{{`/`}}` escapes (the default path became
    `{slug}/{mr}-{digest | afterLast ":" | truncate 12}`: Windows refuses `:` in file names), the GitLab component
    `templates/publish.yml` and the action `publish/action.yml` (see its CLAUDE.md for fields, default metadata keys
    and the version field that stands in for a JSON Schema). The component ran end to end on the local GitLab against
    the local Artifactory (reviewed, changed after the review, direct push); the S3 form against a local S3 emulator.
    `docs/self-hosted-catalog.md` step 7 documents it, from companion v0.3.5.
- **Minimal token scopes (decided and tested 2026-11-28):** in the companion's CLAUDE.md and its
  `docs/permissions.md`. GitLab: issue preview and publishing Planner, review Developer, and a
  `token-variable` input per component so a team can split them. GitHub: a pull request's comments and labels need
  `pull-requests: write` (`issues: write` alone is 403), so review and publishing take `contents: read` plus
  `pull-requests: write`; publishing's earlier `pull-requests: read` plus `issues: write` couldn't post its note.
- **Still open:** the project's name and the demo repo (`canned-schedules-demo`) for the screen
  recording.

## Stability (decided and implemented 2026-10-25)

- **Until 1.0 anything may break,** as semver allows for 0.x, but every breaking change gets a new `schema-version`.
- **`schema-version` is the date of the last breaking change** to any contract (document syntax and META, config,
  output, report): one date for all, `schema.Version` the single source. It replaced `"1"`; a document declaring
  another version gets `meta-schema` at the value with the version this binary reads (and, for `1`, why it changed),
  plus the line to copy. Chosen over semver-like numbers because a date can't be confused with the tool's release
  version and says nothing about "how much" changed.
- **Compatible (same date):** new output or report fields, new warning codes, new flags, accepting more input,
  description fixes. The output and report schemas therefore **allow additional properties** (except the data-keyed
  maps `annotations` and `week`), and additions go into the schema as optional even when the tool always writes them.
  Consumers must read tolerantly (ignore unknown fields and codes); the README says so. The tool's self-check against
  its schema no longer catches a misspelled extra key; the golden fixtures (exact text) still do.
- **Breaking (new date):** removing, renaming, retyping, newly requiring, tightening a pattern, rejecting input that
  was accepted, and **changing a field's meaning** (the worst kind: no validator notices).
  Meaning changes come as a new field; the old one goes at the next breaking date. Semver-wise: description fix =
  patch, addition = minor, both same date; everything breaking = major = new date.
- **Not contract:** diagnostic messages (codes are), preview layout, JSON key order (stable in practice), and the
  paint trace (`--verbose` lines, `--trace-output-file` and `schema/trace.schema.json`, decided 2026-11-08: a
  debugging aid; its schema has a versioned `$id` but no `schema-version`, so nobody mistakes it for contract).
- **Publishing:** Pages serves `schema/<date>/` (`web:build` copies `schema/*.schema.json` there, plus
  `schema/archive/<date>/`, where a breaking change moves the previous files so published `$id`s never disappear);
  every release attaches the schemas and lists them in `checksums.txt` (signed, attested).
- **History:** `2026-10-25` (`v0.0.1-pre.6`, replaced `"1"`), `2026-10-26` (`v0.2.0`, `digests` removed; the
  first use of the archive: `schema/archive/2026-10-25/` keeps that date's schemas published), `2026-11-18` (`v0.3.0`,
  `constraints` required in the output; `schema/archive/2026-10-26/` keeps the previous schemas published), `2026-12-22`
  (`v0.4.0`, `--sample-interval` defaults to 15; `schema/archive/2026-11-18/`). `docs/stability.md` lists the dates for
  users, with upgrade notes.
- **On the next breaking change:** move the current `schema/*.schema.json` to `schema/archive/<old date>/`, set
  `schema.Version`, the four `$id`s, the `const`s and `config.json` (the test fails until they agree), `VERSION` in
  `gen.py`, regenerate the fixtures, and note what broke in the release notes.

## Error reporting (decided and implemented 2026-10-24)

- **Non-goal: the CLI never contributes to repos.** No posting of issue comments, no API calls. Integrations (CI
  jobs, bots) take the report and do that themselves.
- **Input:** always exactly one file after the flags (no stdin). Opened once; the *opened* file must be a regular file
  (no directories, devices, pipes); at most 256 KiB (GitHub issue bodies are capped at 65,536 characters).
- **Paths in messages and reports** (`report.DisplayPath`): as given, except that absolute paths inside the home
  directory become `~/…` (OS-specific separator), so reports don't spell out the user name. Never resolved to real
  paths: that adds no safety for a CLI running with the caller's rights, is racy (TOCTOU), breaks symlinked setups,
  and makes paths absolute, which leaks more. OS errors are reduced to their reason (`report.Reason`), because
  `*fs.PathError` texts repeat the full path. File access always uses the path as given. In CI, relative paths keep
  annotations working (runner workspaces often lie inside home). If a bot ever passes attacker-derived names,
  confinement via `os.Root` (`--root`) would be the tool; not built.
- **Flags:** `--error-output-file <path>`, `--error-output-format txt|json` (default `txt`), `--error-report-template
  markdown-gfm`. Format and template are mutually exclusive (`invalid-flag`).
- **The file is always written** when `--error-output-file` is given, even with zero diagnostics, so CI never reads a
  stale report. Without it, the report goes to stderr only when there is something to report.
- **JSON report** (`internal/report`, `schema/report.schema.json`): `schema-version`, `file`, `summary` (errors,
  warnings), `diagnostics` with `severity`, `code`, `file`, `line`, `column`, `location` (ready-made `path:line:col`;
  structured fields stay because paths may contain `:`), `message`, `excerpt` (`text` + `marker` with a caret).
  Warnings are included.
- **Template:** exactly one, `templates/markdown-gfm.tmpl` (package `templates`, embedded). Plain Go `text/template`,
  no functions beyond the builtins, executed on the report decoded from its own JSON, so it runs unchanged with
  gomplate: `gomplate -c .=report.json -f templates/markdown-gfm.tmpl` is byte-identical to the built-in output
  (verified with gomplate 5.2.0). No custom template flag; other layouts use the JSON with gomplate.
- **Output safety:**
  - The report file is written atomically (temp file in the same directory + rename, mode 0644). A planted symlink is
    replaced, not written through. Directories are refused.
  - `diag.Sanitize` escapes control characters (except tab), U+2028/U+2029 and bidi formatting characters as
    `\uXXXX` in every echoed path and message (log-line forgery, GitHub `::` workflow commands, "Trojan Source").
  - In the Markdown, every user-derived string (file, message, excerpt) is printed only inside a `~~~~~~` fence, so
    Markdown, HTML, links, `@mentions` and `#references` don't render. Source lines starting with `~~~` get no excerpt,
    so they can't close the fence.
- **Examples are a separate field (decided 2026-10-24):** `diag.Diagnostic.Example` holds the exact text to type
  (Markdown, backticks included); `Message` is plain prose without "e.g." tails. txt appends `; e.g. <example>`, the
  JSON report and the canonical JSON warnings carry `example`, the Markdown report puts it in its own `~~~~~~markdown`
  fence, and the page shows it as code with a copy button. No control characters or markup inside messages.
- **Exit codes:** 0 ok, 1 errors in the document or flag values, 2 unusable command line or environment
  (`invalid-args`, `input-file`, report not writable).

## SVG preview (implemented 2026-10-24)

- `--svg-output-file <path>`: written atomically (`files.WriteFile`), **only when the document has no errors**, so a
  failed run leaves an earlier preview untouched.
- Same approach as the old gomplate renderer and the error report: a repo-baked template (`templates/schedule-svg.tmpl`,
  embedded) rendering a JSON data shape. **Layout arithmetic lives in Go** (`internal/render`: render model with every
  coordinate, colour, label and tooltip); the template only emits markup and escapes text with the builtin `html`.
- Visual design follows the old renderer: monospace labels, one row per day (24 px per hour), a ruler with labels every
  6 h, faint guides, the transition table (POSIX + AWS cron), a legend with the base state marked, tooltips (state, range,
  starting cron). Days are drawn as merged bucket segments (see preview downsampling); minor ruler ticks appear at
  the bucket size when it is 15–30 minutes. An approximate preview shows a note in the legend line; the transition
  table always stays exact. **The legend wraps (decided 2026-11-09)** into rows at the right edge of everything
  above it, so a long list of states (the 30-person roster preset) doesn't widen the picture; an entry wider than
  that gets a row of its own.
- Colours: plain per-state `fill` rules, repeated in `@media (prefers-color-scheme: dark)`. **No CSS custom
  properties**: librsvg (and other converters / PDF pipelines) render them black.
- **Templates must be gomplate-compatible:** builtins only, and Go executes them with the default strict
  `missingkey=error` like gomplate. The SVG model always emits every key; the report template reads optional keys with
  `index`. Verified byte-identical with gomplate 5.2.0 (`gomplate -c .=model.json -f templates/schedule-svg.tmpl`).
- **`--svg-week-only` (decided 2026-12-22, the user's request, a compatible addition):** leaves out the column beside the
  week (transition table, META section, divider), so the picture is as wide as the week, or a longer title or summary. The
  tooltips keep their cron. With `--svg-annotations` it is `invalid-flag`, since that adds to the column. CLI and library
  (`SVGOptions.WeekOnly`) only: the page needs the rows for its highlights. Model keys `divider` and
  `transitions.headers` are `null` then.
- `docs/office-hours.svg` is the README image, rendered from the issue template; `TestDocsPreview` fails when it is
  stale.

## ASCII preview (implemented 2026-10-24)

- `--output json|ascii`: what stdout carries (default `json`). `--ascii-output-file <path>`: saves the preview
  (atomic, only without errors, like the SVG). With `--output ascii` and errors, stdout stays empty.
- Layout: title (`name - summary`), a ruler (labels every 6 h; `+` every 6 h, `|` every hour, `:` every half hour;
  with colours `|` and `:` are dimmed, so the labels and their `+` stand out, decided 2026-12-12: an inverted `+` was
  rejected, since a solid block reads like a cell of the week), one
  row per day (`MON` + one symbol per bucket), a legend with the base state marked (wrapped at the rows' width,
  each line indented like the rows), and the `~` approximation note.
  Rendered through `templates/schedule-ascii.tmpl` on a model computed in `internal/render` (same gomplate rules).
- **`representation.ascii.ruler-labels` (decided 2026-12-12, a compatible addition):** `start` (default, and when the
  key is missing, so configs and overrides written before still validate) puts each label at its `+`; `center`
  centres it on the tick, so a label's middle colon sits on the `+` and `00:00` reaches into the day names' columns.
  Config only, no shorthand flag; `config.json` carries the key so `--set-config-at` can reach it.
- **Pure ASCII by default (decided 2026-10-24):** block characters (`▒▓█`, lower blocks, `║`, `—`, `≈`) have East Asian
  Width "ambiguous" and turn double-width in CJK terminals, so the ruler and text are always ASCII and the symbols
  come from a preset in `representation.ascii.symbols`:
  - `ascii` (default): `. : = #` by state order, round robin.
  - `braille`: `⠀ ⣀ ⣤ ⣶ ⣿`, neutral width, so single-width everywhere too. Needs a font with braille glyphs.
  - `styles`: each style's own `symbol` (the built-in ones are ASCII as well). Repeated style symbols only warn, and
    only with this preset.
  - Blocks were rejected as a preset. `--ascii-symbols <preset>` is shorthand for the override; it is applied after
    `--set-config-at` pairs, so the dedicated flag wins.
- Colours: `--color auto|always|never` (default `auto`: only on a terminal that handles escape sequences (a character
  device, not `TERM=dumb`, on Windows a console with ANSI processing, which `main` turns on at start with
  `SetConsoleMode` from kernel32 and gives back on exit; decided 2026-12-12, after gitsnitch's fail-closed check, but
  asking the console rather than reading `WT_SESSION`, `ConEmuANSI` and the like; `CLICOLOR*` and `FORCE_COLOR` stay
  out, since `--color` is the explicit way), and only when `NO_COLOR` is unset or
  empty). The cell **background** gets the dark theme's state colour (24-bit, alpha-blended over the dark background);
  the symbol is drawn in the background colour and stays as the fallback without colour. Files get colours only with
  `--color always`.

## Preflight page (implemented 2026-10-24)

- A static page (`web/`) runs the pipeline compiled to WebAssembly (`cmd/canned-schedules-wasm`, a thin
  `syscall/js` wrapper around `internal/web.Evaluate`). Nothing leaves the browser.
- Shows: the SVG week (showcase, rendered with `--svg-theme` matching the page theme; it always embeds the canonical
  schedule in canonical form like `--svg-embed-source`, set in `web.Evaluate` because the page has no `--svg-output-file`, with the
  generator `canned-schedules preflight page <module version>`, or `canned-schedules playground <module version>` on a
  team's copy (the page passes `playground` to `evaluate` and `sphinxKit`); the inline copy shows none of it), **Download text**
  (`text` in the evaluate result: the text form with the page's preview settings, `schedule.txt`, disabled while
  the document has errors), the Markdown as a Sphinx page
  with custom admonitions (the default, left in the switch) or as a GitHub issue (`internal/htmlpreview`), diagnostics that jump to `line:col` in the
  editor, the JSON and the ASCII preview. Options: preview buckets, sample interval, ASCII symbols. Theme toggle
  (system/light/dark, saved in localStorage); `?preset=`, `?theme=`, `?view=`, `?tab=`, `?downsample=`,
  `?sample-interval=` and `?symbols=` make views linkable, and `#doc=<base64url>` opens a document (a fragment, so it
  never reaches the server). **Copy link** builds that URL from the current state (`permalink()` in `app.js`: every
  knob explicitly, defaults included since 2026-11-09 (`lock=false`, `theme=system`, `palette=built-in`), so whoever
  edits the link sees what they can change; `states` only when custom, `arg` only when present, `#doc=` only when the
  editor differs from the preset), copies
  it and puts it in the address bar.
- **States editor and CLI flags (decided 2026-10-26, #39):** the options hold a "States" panel (rows of id and
  display name; add, remove, reorder, reset). The rows go to the checker as `--set-config-at states
  --set-config-value '[…]'`, only while they differ from the built-in states, so the checker validates them as the CLI
  does (`config-*` diagnostics; the panel's summary turns red on a config error). The defaults come from `states` in
  the evaluate result (the effective states after overrides; the page asks once with an empty document), so they
  live in `schema/config.json` only. `cliArgs()` in `app.js` lists only the flags that differ from the CLI defaults
  and is the single source for the checker, the Sphinx kit and the **Equivalent CLI flags** box (shell command with
  POSIX quoting, or one argument per line for `canned-schedules.args`); `args()` adds only `--svg-theme`. Permalink:
  repeated `?states=<id>` or `?states=<id>:<display name>` (split at the first colon; ids can't contain one), written
  only for custom states; a link with them opens the panel. Still open: an add-phase form (#41), presets with their own
  states.
- **Flags from a link (decided 2026-11-09):** `?arg=` (repeatable, one argument each, in order, e.g.
  `?arg=--error-unless-alert-pattern&arg=(?i)NOTE|TIP`) carries the flags the page has no control for:
  `--require-base`, `--base`, `--error-unless-alert-pattern` and `--set-config-at`/`--set-config-value` pairs, with
  the value as the next `arg` or attached with `=`. Checked in Go (`internal/web/link.go`, `checkLink`): a flag with a
  page control (`--sample-interval`, `--preview-downsample`, `--no-preview-downsample`, `--ascii-symbols`) is
  `invalid-flag` naming its parameter (`?sample-interval=`, …), so the control shows the value and the reader can
  change it; anything else (output files, `--svg-theme`, `--output`, `--verbose`, unknown flags, words that aren't
  flags) is `invalid-flag` too, and the link's flags are then left out entirely while the page's still apply. Values
  go through the CLI's parser. The link's flags come **before** the page's (`web.Evaluate(src, link, args)`, the
  WASM's third argument), so the States panel and the palette win on the same config path; the panel's defaults are
  the states after the link's overrides. They show in the **Equivalent CLI flags** box, a note under the options says
  how many there are, with **Drop them**, and the permalink keeps them. Not "fixed": the reader can always drop
  them. The sample-interval and preview-bucket dropdowns list every divisor of 60, so every CLI value has a control
  (before, `?sample-interval=10` was dropped without a word). The companion's `--fiddle-link-base-uri` link carries
  its run's options this way.
- **Locked links (decided 2026-11-09):** `?lock=true` (or `1`) locks every control that isn't Markdown: the preset
  dropdown, the options (buckets, sample interval, colours, ASCII symbols), the States panel (both are `<fieldset>`s,
  disabled as a whole) and **Drop them** (hidden). The reader edits the schedule only; the link's author owns the
  flags it is checked with, so the split between the document and its flags shows on the page. **Visibly locked:**
  the settings (options, notes, States and Equivalent CLI flags, in `#settings`) sit in a dashed accent frame under
  a lock banner ("Locked by the link. Whoever shared it set these options and flags; …"), a lock badge stands before
  the preset dropdown, the States summary ends in "locked", and every locked control's tooltip says "Locked by the
  link". Theme, view and tabs
  stay free (they only change the look); Copy link writes `lock=true` or `lock=false` (`1` and `0` are read too). Separation of concerns, not security: anyone can
  edit the address, and the logo leads to the unlocked page.
- **ASCII symbols stay URL-only (decided 2026-11-09):** no page UI for single symbols (a power-user feature). A link
  sets them with `?symbols=styles` plus `?arg=` pairs such as `--set-config-at representation.styles.states[3].symbol`
  / `--set-config-value "@"`; per-index paths apply after a palette's or a preset's full styles list, so they stack.
- **Colour palettes (decided 2026-10-26, #40):** page only, no `--palette` CLI flag (no new contract; the CLI flags
  box shows the override). `web/palettes/index.json` lists them (`id`, `label`, `kind` sequential|categorical,
  `description`, `styles`); the dropdown groups them by kind, the choice goes out as `--set-config-at
  representation.styles.states`, and `?palette=<id>` links it. The first, `built-in`, has no styles (the config's
  own). Sequential ones use four of Grafana's named shades (super-light, light, base, dark; reversed with a dim first
  state in dark mode, so later states get brighter there) plus Grafana's green–yellow–red; categorical ones
  (Grafana's classic palette, Okabe–Ito for colour-blind readers) start with a neutral grey for the base.
  `TestPalettes` applies each to the issue template and requires no diagnostics (schema valid, a style per built-in
  state).
- **Source highlight (decided 2026-11-08):** with the editor cursor in a STATE item, its block (marker to last item)
  or the BASE line, the SVG week gets dots where that entry paints: dense where its state shows, sparse where a
  later range paints over it (a block shows all its items). A status bar under the editor gives
  the trace summary in exact minutes (`Trace.Summary`: state, days, times, how much is effective, or "no effect" when
  nothing shows; no list of the lines that paint over it, kept short on purpose; `--verbose` has the details). It is always two lines tall (one
  entry per line, cut off with "…", full text on hover, "+N more" from the third entry; a hint when nothing is
  under the cursor), so the page never shifts while the cursor moves; it used to sit under the SVG and made the
  page jump. Ranges without effect get no warning on purpose (decided 2026-11-08): while drafting they are
  usually unfinished copies, and nothing of it reaches the JSON. Page only and DOM only: `state.svg` (Download SVG) never carries the overlay, and the
  canonical JSON is untouched. **Resolution follows `--preview-downsample`** (decided with the user): rects sit on
  the preview's buckets. A bucket is an entry's when it shows the entry's state and the entry paints the most of
  that state's minutes there (ties to the later range); shadowed when the range covers at least half of it but
  doesn't own it. Data flow: `schedule.Explain` → `Trace` (built on `paintOwners`, which `paint` shares, so the two
  can't disagree) → `render.Highlights` (all coordinates in Go) → `highlights` in the evaluate result →
  `applyHighlight` in `app.js` via the adapter's `onCursor`. The same `Trace` feeds `--verbose` (stderr,
  `path:line:col: info[paint]: …`, after the report, never redirected by `--error-output-file`) and
  `--trace-output-file` (see "Stability"). This is #42 (cursor → week).
  **No reverse direction (decided 2026-11-08):** clicking a segment would move the editor cursor and steal focus
  (too invasive), and even a hover that only marks the source lines isn't needed: the week stays a pure output, and
  the way from the week back to the text is to put the cursor on a line. So no `data-` attributes on SVG segments,
  no per-cell stack of covered items, no document-version counter. #41 (the editing form) reads the cursor.
  **The legend pins a state (decided 2026-11-09)**, which doesn't break that rule: a click on a legend swatch or
  its label (Enter/Space when focused) only drives the highlight, never the cursor, the selection, the focus of the
  editor or the document. The highlight then shows every entry that paints the state (the base and all its ranges:
  stripes, source lines (whole STATE blocks, marker line included), JSON lines, status bar), e.g. all shifts of one person in the roster. Clicking again,
  Escape or moving the cursor ends it; it survives re-evaluation while the legend has the state. The template
  groups each swatch with its label (`<g class="legend-entry legend-state-N">`, preview layout, not contract);
  `wireLegend` in `app.js` makes the groups toggle buttons in the page's DOM only (`tabindex`, `role`,
  `aria-pressed`, `cs-hl-pinned` ringing the swatch), the listeners sit on the SVG's frame.
  - **Black-and-white ink, one per entry (decided 2026-11-08):** the overlay never uses a theme or state colour.
    An entry's areas get **diagonal stripes in one ink**, black or white, whichever contrasts more with the entry's
    own state colour (`contrastInk` in `app.js`): the page reads the browser's computed `fill` of an element with the
    state's class (the SVG is rendered in the page's theme, so palette, overrides and theme are resolved), blends it
    over the SVG background and compares WCAG contrast. Where a later range paints over the entry, the stripes keep
    the entry's ink whatever the fill there, so one entry always reads in one ink (easier to reason about than the
    best contrast per area). Stripes tilted by 45°, each a solid core fading to transparent at
    both edges and half transparent overall (`STRIPE_OPACITY`), so they blend into the state colour; 2.5 px every 7 px where the state shows, every 13 px where a
    later range paints over it, so most of the area keeps the state colour. Tried and dropped the same day: static
    dots on a 45° grid (both inks), hand-drawn noise phases, `feTurbulence` static and two-ink stripes pulsing as a
    standing wave; none of the animations ran reliably in Brave.
    **Classes, not inline fills (decided 2026-11-08, for debugging):** every overlay rect says what it is, e.g.
    `cs-hl-area cs-hl-range cs-hl-line-20 cs-hl-state-2 cs-hl-dense cs-hl-ink-dark` (text marks: `cs-hl-marker`, kind,
    line, `cs-hl-key-<key>` for META items, `cs-hl-transition` for table rows; pattern stripes: `cs-hl-stripe-<ink>`), and `style.css` assigns the
    fills by density and ink. The overlay sits on top in `<g class="cs-highlight">`, so the **segments under it are
    marked too** (`cs-hl-under cs-hl-under-dense cs-hl-under-line-20`, removed by the next highlight; DOM only, the
    downloaded SVG is the checker's text). No outline around the areas (it confused more than it helped).
    **Text gets a highlighter mark (decided 2026-11-09)**, not a frame: the name, summary, META rows and the
    transition rows get a tint behind the text, `--text-marker` in `style.css` (light: yellow at 55 %, dark: amber
    at 30 %, about 6:1 for the dark theme's labels), in a layer (`cs-highlight-marks`) inserted right above the SVG
    background, so the text stays on top. Replaced the dashed frames in both themes' text colours (outline clutter
    on text; before that, a black dashed line over a white halo was too heavy).
    **Transition rows (decided 2026-11-09):** base and ranges mark the table rows they cause:
    `schedule.Trace.Switches` (the entry paints the switch minute on at least one of the row's days) is the one rule,
    used for the JSON's `transitions` lines (`paintPaths`) and the SVG rows (`Highlight.Transitions`, boxes computed
    in Go like the annotation rows). The template groups each row (`<g class="transition-row transition-N">`).
    **The legend shows the cursor's state (decided 2026-11-09):** a dashed ring and a bold label (`cs-hl-current`) on
    the state of the painted entries under the cursor, steady rather than a blink (readable whenever one looks, no
    SVG animation); a pin's solid ring wins.
    **Transition rows pin too (decided 2026-11-09):** clicking a row (Enter/Space when focused) pins it like a legend
    entry: the highlight shows the entries that cause it (`Switches`) with all they produce, their own source lines
    only (other items of their blocks may not cause the row), and the pinned row's text turns bold. Rows carry
    their index (`RowBox.Row`, as in the output's `transitions`); `wireToggles` makes legend entries and rows
    toggle buttons, and `pinned` is `{state}` or `{row}`.
    **The title and the META section pin too (decided 2026-11-18):** the title pins the H1, the META heading and the
    summary pin the whole META block, and a META row pins its item (`{kind}`, plus `key` for a row), with the marks,
    source lines, JSON lines and status bar the cursor on that line shows. The template names the targets
    (`schedule-title`, `meta-heading`, `meta-summary`, `<g class="annotation-row annotation-<key>">`; preview layout,
    not contract). Every colour contrasts at least 4.58:1
    with black or white, so the picked ink always stands out, whatever the palette, theme or override. Tried and
    dropped: two-tone diagonal stripes (hid the state colour), dots as a black core in a white ring (blurred to grey
    at 1:1). Considered and rejected: stripes in the text colour (vanish on fills close to it), black/white picked
    in Go (the page's computed style already resolves the theme, and the downloaded SVG never carries the overlay),
    and `mix-blend-mode: difference` (worst
    case 2.96:1: an inverted dark fill is far less bright than white). `INK` in `app.js` is the single source;
    `TestHighlightInkContrast` reads it and requires at least 4.5:1 for the better ink on every palette fill in
    both themes, blended over the theme background (worst today: 4.65:1, classic, dark).
  - **Header entries and the JSON tab (decided 2026-11-08):** the H1 (`name`) and each META item are highlight
    entries too: a highlighter mark on the title or the annotation row in the SVG, and in the JSON tab the lines of
    `name`, `schema-version` or `annotations.<key>`. The **META marker line** is its own entry (`meta-block`) for
    everything the block produces: in the JSON, `summary`, the whole `annotations` object (braces included, when the
    block has `x-*` keys) and `schema-version` (when declared), one contiguous run thanks to the key order; in the
    SVG, marks on the summary and the whole META section. Base and ranges mark the `week` runs they paint a
    minute of and the `transitions` that switch to them at a minute they paint. The JSON spans come from
    `internal/web/jsonmap.go` (`json.Decoder` offsets over the exact text the page shows); the viewer scrolls only
    its own box, never the page. Matching in `app.js`: the entries on the cursor line; on a line without one (a
    STATE marker, a blank line inside a block), every entry of the block around it. The trace carries `name` and
    `meta` (block, summary, items with positions) for this. While another tab is open and the JSON marks lines,
    the JSON tab glows where a selected tab shows its underline (`has-marks`): three pulses when the marked lines
    change, then a steady glow until the tab is opened; no pulse with `prefers-reduced-motion`, and nothing until
    the user moves the cursor in the focused editor (loading a document puts the cursor on the H1).
    The editor marks the source of what is highlighted (`cm-src-line`, the JSON viewer's tint): the whole block
    for the META marker and for a block matched as a whole (STATE marker, blank line inside a block), otherwise the
    entry's own line (range item, META item, BASE, H1). The marks follow edits until the next evaluation; on the
    cursor line they beat the active-line colour, so a block reads as one, and error and warning backgrounds beat
    both.
  - **Output key order (decided 2026-11-08):** `schema-version, name, summary, annotations, constraints, base, week,
    transitions, warnings`, so what H1 and META produce is one block and `base` sits next to `week`. Key order is not contract,
    so no new `schema-version`; `gen.py` and the fixtures were regenerated.
  - **`--svg-annotations` (decided 2026-11-08):** a META section in the right column above the transition table:
    the heading, the summary (italic; it then leaves its place beside the title, so it reads as part of META) and
    the annotation rows sorted by key like the JSON, then a divider rule with `sectionGap` above and below before
    the table. Without the flag the layout is unchanged.
    Opt-in (needs `--svg-output-file`) for the same reason as `--svg-embed-source`; the page always shows it.
    Template key `annotations`, `null` without the flag (gomplate's strict missing keys).
- **Loading overlay:** `#hud` covers the page until the WebAssembly checker runs (`start()` hides it), and stays with
  the reason when loading fails (no WebAssembly, `app.wasm` not loadable). `fetchWasm()` streams the download to show
  the megabytes loaded, with a total and percentage only when the response isn't content-encoded (Content-Length
  would count compressed bytes), then compiles from the bytes. The note says it keeps working offline in this tab;
  no service worker, so a reload offline isn't promised. The logo links to the page itself
  (`location.pathname`, no query or fragment) to start over.
- **Resizable editor:** a splitter between the panes (`role="separator"`) sets the editor's share of the width
  (`--editor-width`, 20–70 %, default 33.3 %): drag, arrow keys or Home/End, double-click to reset. Saved in
  localStorage as a per-browser convenience, not part of the permalink. Hidden below 1100 px, where the panes stack.
- **Editor (decided 2026-10-24): CodeMirror 6**, in `editor/` (`src/editor.js`, `build.mjs`, `package.json` with
  exact versions and a lockfile; `.npmrc` turns install scripts off). `web:build` runs `npm ci --prefix editor` and
  `node editor/build.mjs dist/site`, which bundles with esbuild into `editor.js` (IIFE, sets
  `globalThis.CannedEditor`) and writes `editor-licenses.txt` for every package with code in the bundle. Only the
  page grows (412 KB minified, ~134 KB gzip); the CLI and `app.wasm` are unaffected.
  - Markdown via `markdownLanguage` plus the list/quote continuation commands, **not `markdown()`**: its defaults pull
    in the HTML, CSS and JavaScript modes (569 KB). Schedule and alert markers get their own colour (they parse as
    links). Colours are `--hl-*` CSS variables, so the theme toggle needs no reconfiguration.
  - Diagnostics: `@codemirror/lint` squiggles (the word at `line:col`, columns in code points) with gutter icons and
    tooltips, plus whole-line backgrounds (`cm-diag-line-error` wins over `-warn`). The JSON tab is a read-only view
    with folding.
  - `app.js` talks to an adapter (`value`, `onChange`, `focus`, `selectAll`, `jumpTo`, `setDiagnostics`); without
    `editor.js` it wraps the plain textarea and `<pre>`, which stay in `index.html` as fallbacks.
  - Versions follow the two-week rule: installed with `npm install --before=<date two weeks back>`.
- Presets: `web/presets/index.json` lists them (id, label, category), `web/presets/<id>.md` holds the text. `office-hours` is
  the GitLab office hours template, copied in by `web:build`, so it never drifts. `TestPresets` (internal/web) requires every
  preset to evaluate without diagnostics (with its flags and options) and the index and files to match.
  - **Categories and preset flags (decided 2026-11-09)** showcase use cases beyond capacity: the dropdown groups
    presets by `category` (optgroups in order of first appearance: Capacity, Support hours, On-call). With
    `"args": true`, `web/presets/<id>.args` holds flags in the format of the consumer example's
    `canned-schedules.args` (one argument per line, blank lines and `#` comments skipped). They go to the checker
    like a link's `?arg=` (same check, before the link's and the page's flags) and show under Equivalent CLI
    flags, with a note "This preset sets N flags"; the permalink needs only `?preset=`. `"options"` presets the
    page's controls (`{"symbols": "styles"}`); a control the previous preset set returns to its default on switching,
    and controls named in the URL stay as linked. The States panel and the first palette entry name where their
    defaults come from ("the preset's", "the link's", built-in). The symbols dropdown gained **Style symbols**
    (`--ascii-symbols styles`). Presets: `support-desk` (four states of its own: which channels customers reach)
    and `on-call-roster` (30 invented people plus `Unstaffed` as states, one colour and letter each, styles
    symbols; one STATE block per shift). **Easter egg:** `yolo` is marked
  `"hidden": true`, so it stays out of the dropdown and only opens by link (`?preset=yolo`): the week spells YOLO in
  a 3×5 pixel font. Keep it; it is not dead code. The dropdown replaces the editor content
  (asking first when there are unsaved edits); Reset is disabled until the editor differs from the selected preset.
  **A link with `#doc=` and no `?preset=` (decided 2026-11-21)**, such as the bot's playground link, gets a
  "Linked schedule" entry at the top of the dropdown instead of the default preset: no preset's flags or options
  apply, Reset brings the linked text back, switching to a preset and back to the entry restores it, and Copy link
  writes the document without `?preset=` (`linkedDoc` in `app.js`; `TestPresets` keeps the id `linked` free). A
  link with both still shows its preset, since the document is an edit of it.
- `--svg-theme auto|light|dark` (CLI too): an inline SVG's `prefers-color-scheme` follows the OS, not the page, so
  pages with their own toggle render a fixed palette. SVG rules are scoped under `.canned-schedule` because inline
  SVG styles are global in HTML.
- `internal/htmlpreview`: goldmark + GFM in safe mode (raw HTML dropped, dangerous links removed).
  - GitHub mode: NOTE/TIP/IMPORTANT/WARNING/CAUTION become GitHub callouts (only when the marker stands alone);
    schedule directives stay quotes with the literal marker, as GitHub really shows them.
  - Sphinx mode: all alerts become admonitions; schedule directives get `admonition schedule schedule-state state-N`
    with the state's display name, coloured by `sphinxkit.CSS(cfg, sphinxkit.Page)` (see "Sphinx kit"). BASE gets
    the body `myst.BaseText`; a META block without items keeps an invisible `&nbsp;` body, like in the MyST output.
  - `web/style.css` imitates Furo's admonitions with Furo's variable names, so the generated schedule stylesheet works
    unchanged on the page and in a real Furo build.
- Fonts: Ubuntu + Ubuntu Mono, **self-hosted** in `assets/fonts` (embedded by `assets/embed.go` for the Sphinx kit,
  copied to `dist/site/fonts` by `web:build`; Ubuntu Font Licence, `UFL.txt`): no requests to Google
  (a German court treated Google Fonts loading as a privacy violation), works offline.
  - **The page's code font is Noto Sans Mono (decided 2026-11-28, as in the companion's docs):** the editor, `pre`,
    `code` and the diagnostics use `--mono`, now Noto Sans Mono (the Latin and Latin Extended subsets of
    `@fontsource-variable/noto-sans-mono` 5.3.0, variable weight, SIL OFL). It sits in `web/fonts`, not `assets/fonts`,
    so neither the binary nor the Sphinx kit embeds it; `web:build` merges both folders into `fonts/`. The week's
    SVG names it first (`Noto Sans Mono, Ubuntu Mono, 'Courier New', …`), so on the page it matches the editor and
    elsewhere it shows where installed. Its layout reserves about 0.6 em per character (`charW` 7.5 at 12px,
    `headerCharW`, `titleCharW`), which Noto's 0.6 em cells fit, and Ubuntu Mono's 0.5 em ones underfill. The Sphinx
    kit still ships only Ubuntu (Mono), so Sphinx sites show Noto only where it is installed. Ubuntu stays the text
    font; colours unchanged.
  - Ubuntu Mono has **no braille glyphs** and narrow cells (0.5 em); fallback fonts draw braille wider, so braille rows
    overshot the ruler. The ASCII tab therefore always uses `Schedule Braille Mono` (for every preset): a renamed subset (ASCII,
    Latin-1, Braille Patterns, no OpenType features, 16 KB) of Cascadia Mono 2407.24, where every glyph has one width.
    Renamed because the SIL OFL reserves the name "Cascadia Code" for unmodified fonts
    (`fonts/OFL-schedule-braille-mono.txt`). DejaVu Sans Mono was checked first and has no braille.
  - **Reproducible:** `mise run fonts:braille` runs `assets/build-schedule-braille-mono.py`. It downloads the
    Cascadia release, checks the zip's SHA-256, runs pyftsubset with the original arguments, renames the font and
    sets a fixed `head.modified`. With the pinned fontTools 4.55.3 and brotli 1.2.0 the output is byte-identical to
    the committed font. The script sits outside `assets/fonts`, so it is neither embedded nor published.
  - In terminals the user's font decides; terminals keep a fixed cell width, but the font needs braille glyphs.
- Build: `mise run web:build` → `dist/site` (static files; `web/style.css` stays readable in the repo and is minified
  into the build by the editor's pinned esbuild; `app.wasm` ~10 MB raw / ~2.4 MB gzip, Go's matching
  `wasm_exec.js`, the GitLab template as `template.md`, `version.txt`, which identifies the deployed build but is not shown on the page). `mise run web:serve [--port N]` serves it on 127.0.0.1 only (default port 8080).
- **Cache busting (decided 2026-11-08):** Pages lets browsers reuse each file for 10 minutes on its own clock, so
  a deploy could pair a new `app.js` with an old `app.wasm` (their evaluate result has no version). `web:build`
  ends with `editor/stamp-assets.mjs`: content hashes (`?v=<12 hex>`, SHA-256 per file) on the scripts and the
  stylesheet in `index.html`, plus a JSON manifest (`#asset-versions`) of the files `app.js` fetches (`app.wasm`,
  presets, palettes), which `asset()` in `app.js` appends; without the manifest (raw `web/`) plain names are used.
  Per-file hashes keep unchanged files cached across deploys. `index.html` stays unhashed (up to 10 minutes stale,
  but consistent with everything it loads); fonts and the dated schemas are left alone. The script fails the
  build when a local script or stylesheet in `index.html` has no hash. Verified by driving Chromium over the
  DevTools protocol (headless screenshots with `--timeout` stall the WebAssembly start and prove nothing).
- Parity: `mise run test:wasm` runs all test suites compiled to WebAssembly under Node (pinned in `mise.toml`), with a
  minimal environment because Go's WebAssembly runner caps command line plus environment at a few KB. CI runs it.
- **Documentation site (decided and built 2026-11-22, the user's request: compact READMEs, docs on Pages with the
  playground as one page among others):** Sphinx with Furo and MyST (the user's choice over Hugo and MkDocs), sources
  in `docs/`, built by `mise run docs:build` (`docs/build.sh`) into `dist/docs` with `-W`, so broken references fail.
  - **The Sphinx kit as an adopter uses it (the user: don't reinvent it):** the build makes the kit with this
    checkout's CLI (`--sphinx-kit-output-file`), unpacks its `_ext` into `docs/_ext` (gitignored) and loads
    `canned_schedules` in `conf.py`; `docs/examples.md` lists every non-hidden preset rendered with
    `--myst-output-file` (with the preset's args) into `docs/_generated/examples/`. No extension of our own: the
    README's two GitHub alerts are `:::{note}` / `:::{warning}` on the pages.
  - **Tools:** `docs/requirements.txt`, hash-pinned with `uv pip compile --generate-hashes --exclude-newer <two weeks
    back>` from `docs/requirements.in` (sphinx 9.2.0, furo 2025.12.19, myst-parser 5.2.0, the kit's checked
    versions); a virtualenv cached under `~/.cache/canned-schedules/docs-venv`, rebuilt when the file's hash changes.
  - **Pages layout (the user's choice):** `mise run pages:build` puts the docs at the root, the playground
    (`dist/site`, unchanged, so the release zip is too) under `playground/`, and the schemas at `schema/<date>/`
    (their `$id`s). Links shared from the old root (`?preset=`, `?arg=`, `#doc=`, …) go on to `playground/` with
    everything kept (`docs/_static/legacy-links.js`, start page only). `check.yml` and `pages.yml` run `pages:build`.
  - **The README** keeps the pitch, the example and its SVG, how to start and a map of the docs; the sections moved
    verbatim to pages (headings up one level, anchors rewritten to the page that holds them, repo paths as GitHub
    URLs). The generated references and the AWS recipes moved with their tests (`TestDocsReference`,
    `TestAWSRecipesMatchTheExample`). Issue templates, `--help`, the kit's README and the page's footer link the
    docs site; the SVG namespace URI `…#svg-source` stays, being an identifier.
  - **Fonts, accents and highlighting as in the companion's docs (decided 2026-11-28):** both sites look alike.
    `docs/_static/fonts.css`, `theme.css`, `fonts/` and `docs/_templates/base.html` are copies of the companion's
    (Source Serif 4 Black for headings, Inter for text, Noto Sans Mono for code, self-hosted Fontsource subsets with
    their OFL licences; the Noto files are the same bytes as `web/fonts`), and `conf.py` sets the same Furo variables
    (the playground's teal and violet) and Pygments `a11y-light` / `a11y-dark`. Change both repos together. The
    schedule admonitions keep the Sphinx kit's Ubuntu fonts, as an adopter's site shows them.
  - **Repository link and licence page (decided 2026-12-22):** every page links the repository under the site's name in
    the sidebar (`docs/_templates/sidebar/repository.html`), and the start page names it right after the playground.
    `docs/license.md` says in plain language what FSL-1.1-ALv2 allows; keep it in step with `LICENSE.md` and the
    README's "License".
  - **The start page's week follows Furo's theme switch (fixed 2026-11-22):** an SVG in an `<img>` only sees the
    system's `prefers-color-scheme`, not Furo's `data-theme`, so a dark Furo on a light system showed a bright week.
    The build renders it twice (`--svg-theme light|dark` into `docs/_generated/`) and the page shows Furo's
    `only-light` / `only-dark` image; the README keeps `docs/office-hours.svg` (theme auto) for GitHub.
  - **PlantUML diagrams, rendered once and committed (decided 2026-11-28, the user's choice; Mermaid from
    2026-11-22):** `docs/diagrams/<name>.puml` is the source; `mise run docs:diagrams` (`docs/diagrams/render.sh`)
    renders `<name>-light.svg` and `<name>-dark.svg` with a local `plantuml` (Java and Graphviz; no server), dark
    with `-DDARK=1`, which the source reads with `!ifdef`. Each SVG starts with a comment holding the source's
    digest, and they are committed; the docs build and CI need neither PlantUML nor network, and
    `TestDiagramsAreRendered` fails when a `.puml` changed and its SVGs weren't rendered again. Pages show them with
    `only-light` / `only-dark`. The diagrams use Inter (the docs' text font), which must be installed where they are
    rendered, since PlantUML lays out with its metrics; the SVGs name Helvetica, Arial and sans-serif as fallbacks.
    Switched because the lifecycle diagram needs a Z (the catalog's row, publish down to the store, the consumer's
    row) with `linetype ortho`: Mermaid's default layout drops a row's direction when an arrow points at one of its
    boxes, and its ELK layout isn't bundled. Before Mermaid, mermaid-cli (about 200 npm packages, 484 MB, plus
    Chrome) was rejected as too heavy.
  - **Screenshots open at full size (decided 2026-11-30, the user's request):** the stories store their stills larger
    than the page shows them (the Nighthawks stills as 1512×945 PNG, cut 1:1 from the 1080p recording, slides scaled
    down) and write them as `![alt](file.png){width="100%"}` (MyST `attrs_inline`; quoted, since an unquoted `100%`
    is silently dropped). A width makes Sphinx link the image to its file (`html_scaled_image_link`), so without
    JavaScript a click opens the file in the tab, which the browser fits to the window. `docs/_static/zoom.js` and
    `zoom.css` turn that link into an overlay as large as the window allows (click, Escape, Enter or Space closes it,
    focus returns to the link). No naming convention: the displayed file is the big one. sphinxcontrib-images was
    considered and rejected: a new dependency with jQuery and LightBox2, unchecked with Sphinx 9.1, for an overlay
    instead of a tab. On GitHub's view of the Markdown the attribute shows as text after the image.
- **Google Analytics, on the public site only (2026-12-22, the user's request):** `pages:build` runs
  `pages/inject-analytics.mjs` on `dist/pages` when `GA_MEASUREMENT_ID` is set (`pages.yml` passes the repository
  variable), so `dist/site` and the release zip teams host never contain it. Don't move the tag into `web/index.html`.
  After Accept, `pages/analytics.js` opens a hidden same-origin frame (`pages/analytics-frame.html`) that runs gtag.js
  with the page's address and referrer, both without query and fragment, since playground links carry schedules and
  flags. Not in the page itself: the served tag configures itself from the GA console, ignored `page_location` and
  `cookie_path`, and has link, form and history tracking on (tested 2026-12-22). `docs/privacy.md` describes what is
  sent; change both together.
  - **Clicks (2026-12-22, the user's request):** links to the repository, companion and demo send `repo_click`,
    `companion_click` and `demo_click`, without parameters. In the playground only links in the header and footer count,
    since the others can come from a schedule. Collecting more means a new number in the consent key, so readers are
    asked again.
  - The playground's header links to the docs (**Docs**, in a new tab, so edits stay).
- Deploy: `.github/workflows/pages.yml` publishes `dist/pages` (docs, playground under `playground/`) on pushes to `master` (SHA-pinned
  `upload-pages-artifact`/`deploy-pages`). Live at <https://iilei.github.io/canned-schedules/> since 2026-10-25 (Pages source "GitHub Actions", HTTPS
  enforced).
- Verified on the first deploy: GitHub Pages serves `app.wasm` gzip-compressed (about 3 MB over the wire for the
  11.5 MB file), so the loading overlay shows "MB loaded" without a total there.

## Sphinx kit (implemented 2026-10-24)

- Goal: Sphinx docs (Furo first) get exactly the page's Sphinx look. Decided: CLI flag plus page button, a local
  extension folder rather than a PyPI package, fonts only inside schedule admonitions.
- `templates/sphinx-schedule.css.tmpl` is the **single source** of the schedule admonition styles, rendered by
  `internal/sphinxkit.CSS(cfg, target)` for two targets that differ only in selectors: `Page` (scope
  `.rendered.sphinx`, `:root[data-theme=dark|system]`) and `Furo` (no scope, `body[data-theme="dark"]`, auto =
  `body:not([data-theme="light"])` inside a dark media query). It only sets Furo's variables
  (`--color-admonition-title`, `-title-background`, `--color-admonition-background`, `--icon-admonition-default` for
  the state swatch) from `--state`; checked against furo 2025.12.19.
- `templates.Execute` is the shared JSON-shaped template runner (render, report, CSS, kit templates).
- `internal/myst`: a valid schedule → MyST (H1, META always as a `Schedule: summary` admonition, BASE with
  `BaseText`, STATE items written as in the schedule). docutils requires admonition content, hence BaseText. Text goes
  through `diag.Sanitize`, so a newline in a display name can't inject directive options. Needs `colon_fence`.
  **Blank lines around admonition bodies (decided 2026-11-09):** after the `:class:` option and before the closing
  `:::`, so lists pass markdownlint's MD032 (VS Code flagged downloads); checked with sphinx 9.1.0, furo
  2025.12.19, myst-parser 5.1.0 (`-W` clean, classes applied).
  - **META is always an admonition (decided 2026-10-25):** a META block without items gets `myst.EmptyBody`
    (`&nbsp;`) as its body, because docutils rejects an admonition without content, and the class `schedule-empty`.
    The shared stylesheet collapses such a box to its title bar (body hidden, no bottom padding). A class, not a
    `data-*` attribute: Sphinx's admonition takes only `:class:` and `:name:`, and CSS can't select a paragraph that
    holds only `&nbsp;`. Earlier a summary-only META became a
    plain paragraph, which looked inconsistent next to META blocks with items. Authors never type the body: requiring
    a body in the input was rejected (an invisible character, and only docutils needs it).
  - **No weekday tooltips (dropped 2026-10-25):** `{abbr}` roles (and `<abbr>` in the page's Sphinx view) made items
    hard to read, and expanding the fixed English abbreviations told readers almost nothing.
- `internal/sphinxkit.Kit`: deterministic zip (sorted, fixed timestamps) with README, `_ext/canned_schedules`
  (`__init__.py` loads myst_parser, appends its static dir to `html_static_path`, adds `colon_fence`, adds the CSS),
  the Furo stylesheet, all six Ubuntu fonts the page uses + UFL, `examples/<slug>.md`, VERSION (tool + config digest).
- Channels: `--myst-output-file`, `--sphinx-kit-output-file` (written in `writeOutputs` like the previews, only
  without errors); page: **Download MyST** (`myst` in the evaluate result, like the SVG) and
  `cannedSchedules.sphinxKit(markdown, args)`, which returns a `Uint8Array` or an error string and is built on click.
- **MyST is build output (decided 2026-10-25):** users edit and validate the GFM schedule; docs builds regenerate the
  MyST from it and never edit it by hand. The "From schedule to docs page" recipe (`docs/sphinx.md`) shows the CI loop, the
  choice between `.gitignore` and a `git diff --exit-code` drift check, and toctree pages.
- Verified end to end with sphinx 9.1.0, furo 2025.12.19, myst-parser 5.1.0 (the docs build since passes with sphinx
  9.2.0 and myst-parser 5.2.0, same page text): `sphinx-build -W` clean, screenshots in
  light and dark match the page.

## Watch subcommand (decided and built 2026-12-12)

- **`canned-schedules watch [flags] schedule.md`** (`cli.ParseWatch`, `cmd/canned-schedules/watch.go`): the ASCII
  week, drawn again whenever the file's content changes, until Ctrl+C or SIGTERM (exit 0). In the binary rather than
  a catalog task, so `mise use github:iilei/canned-schedules` is all a demo or a newcomer needs.
- **Polling, standard library only (decided with the user):** the file is read every `--poll-interval-ms` (1–1000,
  default 150; watch's own flag, not in the check's flag set or the generated flag table) and a frame is drawn when
  the content (or the reason it can't be read) differs from the frame shown and held still for one interval, so a
  save caught halfway doesn't flash errors. `fsnotify` was considered and left out: a dependency, editors' atomic
  saves need a directory watch and debouncing, and network drives, Docker mounts and WSL need polling anyway. It
  can come later behind the same loop, with polling as the fallback.
- **Flicker-free:** each frame is built in memory and written in one go: on a terminal `ESC[H`, every line ending in
  `ESC[K`, then `ESC[J`, on the alternate screen with the cursor hidden (`ESC[?1049h`, given back on exit); not on a
  terminal, frames follow each other plainly. Evaluation runs in process; the config is checked once at start.
- **A frame:** the week (plus any warnings as a txt report) or the diagnostics, then a status line `file · HH:MM:SS
  · valid | N errors[, outputs from HH:MM:SS kept][, N warnings]`, dimmed with colour. Wording and layout aren't
  contract. A missing file shows its reason and is waited for.
- **The check's flags, read once:** a catalog passes `canned-schedules.args` unchanged. Output file flags write on
  every valid save and leave earlier files alone while there are errors (the CLI's rule; the binary doesn't know
  which files git tracks, so it never deletes). Refused (`invalid-flag`): `--output`, `--verbose`, the error report
  flags. Colour and drawing in place follow the same terminal check as `--output ascii` (see "ASCII preview"); no
  environment variables beyond `NO_COLOR` and `TERM=dumb` (decided with the user: flags are explicit). Git Bash
  (mintty) is a pipe, so plain frames: the docs point to `winpty`.
- **`--highlight-changes` (decided 2026-12-12, for the short):** cells whose bucket state differs from the last valid
  week drawn, and the title line when the name or summary changed (the user's request), show in reverse video
  (`render.Changed`, `render.Marks`, `render.ASCIIMarked`, `cli.ASCIIChanges`; cells compared per bucket, not per
  character, since the colour codes would flag whole rows) for **one poll interval** (the user's choice, like
  `watch -d`, which holds a highlight for its own interval), then the same frame plain, unless a new frame came
  first. Frames with errors don't count: the next valid week is compared with the last valid one. Only when drawing
  in place (frames printed one after another can't take a highlight back). No separate duration: a longer flash is
  `--poll-interval-ms 500`. Watch's own flags can't go into `canned-schedules.args` (a check refuses them), so the
  example's `schedule:watch` takes `--highlight-changes` and `--poll-interval-ms` as task flags, and the script
  passes everything before the file through after the args file's arguments.
- **Tests:** `TestWatch` (missing file, valid, unchanged content draws nothing, broken keeps the JSON, stop),
  `TestWatchTerminal` (the escape sequences), `TestWatchErrors`, `TestWatchHighlight` (exactly the changed cells, plain
  frame equal but for the codes, errors in between, a new title alone) and `TestWatchHighlightTurnsPlain` (highlighted, then plain, then
  nothing), and `example:test` through the task.

## Example schedules (decided 2026-12-13, not built)

- **Goal:** newcomers start from examples that pass their catalog's check. The issue templates show the built-in
  states, so a catalog with its own states, `--sample-interval` or a required BASE shows examples its CI rejects.
- **`canned-schedules example --seed N [--count 3] [check flags]`** and a library function (a compatible addition):
  canonical Markdown that fits the effective config, the states, the sample interval, a required BASE and the alert
  pattern. The flags parse like a check's, so a catalog passes `canned-schedules.args` unchanged.
- **Fixed patterns, no template language:** office hours, a night shift crossing midnight, two states where the later
  range wins (the three issue templates' lessons), filled with the config's states (picked by the seed), times on the
  sample grid and a 15-minute grid, never an `HH:59` end or `24:00`, and names from a fixed word list ("Quiet
  Tuesday"), so nothing embarrassing comes out. A template language would be a third grammar; only if teams ask for
  their own patterns.
- **Deterministic:** the same seed, flags and version give the same bytes (the companion's comment stamp and drift
  checks depend on it).
- **Checked afterwards:** every example runs through the normal check, and one with errors or warnings isn't
  returned. Tests run each pattern over the presets' configs and a range of seeds, and require that no line starts
  with `/` (GitLab would run it as a quick action when the example is submitted as an issue).
- **Users:** the companion turns examples into new-issue links (its CLAUDE.md, "Example issue links"); the playground
  could show them as presets; a catalog's docs list them.

## Editor kit (decided and built 2026-12-06)

- **`canned-schedules editor-kit --output-dir <dir> [flags]`, the first subcommand** (`cli.ParseEditorKit`,
  `runEditorKit` in `main.go`; `fmt` and `toml-to-md` were already planned as subcommands). It writes a nano syntax
  file, a VS Code extension (`canned-schedules.vsix` and unpacked under `vscode/`, for diffs), a TextMate bundle
  (`textmate/`, full grammar) and a README, plus `VERSION`. Every file names the tool version and the config's
  digest (`config.Config.Digest`, shared with the Sphinx kit); same version and config give the same bytes.
- **The config comes from the same flags as a check** (no config file: the CLI takes no config file paths). The
  subcommand parses the check's flag set, so a catalog passes `canned-schedules.args` unchanged; `--set-config-*` and `--ascii-symbols` shape the kit, the other evaluation flags are accepted without
  effect, output flags of a check are `invalid-flag`, a file argument is `invalid-args`.
- **Nothing hand-maintained:** directives from `document.Namespaces` and the kinds, weekdays from `expr.Weekdays`,
  META keys from `meta.schema.json`, states and colours from the effective config (`internal/editorkit`). A
  configured state gets `constant.language.state.state-<N>` (index as in the CSS classes); any other BASE or STATE
  title is `invalid.illegal.unknown-state` (a highlight, not a check; nano shows it red). `24:00` is
  `invalid.illegal.time`. Scopes end in `.canned-schedule`.
- **Broken range items are marked (decided 2026-12-07), still a highlight, not a check:** an item shaped like a range
  but broken gets its broken part marked (`invalid.illegal.missing-backticks` for a bare time, `invalid.illegal.separator`
  for anything but ` to ` and for a missing space before the weekdays, `invalid.illegal.time` for a malformed time);
  any other item in a STATE block is `invalid.illegal.range-item`. nano paints a list item that starts with a time red,
  then a well-formed range back to normal, with the range colours on top; it can't tell blocks apart, so a prose list
  item starting with a time turns red too.
- **Hovers in VS Code (decided 2026-12-07), explaining the marks, not checking:** the extension's hover provider
  explains each part the grammar marks (`internal/editorkit/hover.go`: the texts, and the grammar's own item patterns
  as JavaScript, so hover and highlight can't disagree), with the footer that `canned-schedules` checks and a docs
  link. The real checker in VS Code (the WebAssembly, real diagnostics) was considered and left for later: about 10 MB
  in a committed kit, the catalog's flags needed at runtime, and the kit would become a checker.
- **VS Code: an injection into Markdown, not a language of its own:** files stay Markdown with preview and outline.
  The extension's script paints each state's light/dark colour (with alpha, as in the config) behind its blocks' `>`
  and its name, like nano's bars; META gets a grey bar.
  **Generated per catalog, installed locally** (`code --install-extension … --force`), never published: one id
  (`canned-schedules.editor-kit`) for every catalog, so one kit per profile. No `.vscode/extensions.json`
  recommendation: VS Code would look for the unpublished id in the marketplace. It declares
  `capabilities.untrustedWorkspaces.supported` and `virtualWorkspaces` (2026-12-07): Restricted Mode disables an
  undeclared extension, grammar included, so a fresh clone showed no colours; the script only reads the open document.
- **nano** reproduces the hand-written nanorc of the Friday Maintenance story (bars from the dark colours blended
  over the dark background, black or white text by contrast), with `icolor` for case-insensitive parts.
- **JetBrains:** the `textmate/` bundle (language `canned-schedule` for `*.canned-schedule.md`, the full grammar
  including `text.html.markdown`). **Unverified in a JetBrains IDE**; `docs/editors.md` says so.
- **Tests:** `internal/editorkit` (determinism, stamps, the vsix holding `vscode/`, states from the config, nano
  colours, META keys from the schema), `TestEditorKit*` in `main_test.go`, and `mise run editor:test` (in
  `check.yml`): `vscode-textmate` and `vscode-oniguruma` (devDependencies of `editor/`) tokenize schedules with both
  grammars on VS Code's own Markdown grammar (`editor/test/markdown.tmLanguage.json`, MIT, vendored for the test),
  and the extension script runs against a stand-in for the vscode API. Real nano accepted both generated files and
  VS Code installed the vsix (checked by hand, 2026-12-06).
- **CI/CD stays in the companion** (this repo calls no forge API, and `templates/` is taken). Here: the consumer example's `schedule:editor-kit` (writes
  `.editor-support` with the args file; commit it) and `editor` (nano with the kit's colours), checked by
  `example:test`. A drift check in a catalog is the companion's (render the kit, `git diff --exit-code`).
- **The playground's editor has the same bars** (2026-12-06): `editor/src/bars.js` (the VS Code script's rule as a
  pure function) feeds a CodeMirror `StateField` (`setBars(ids, marker)` on the adapter, a no-op for the plain
  textarea). The evaluate result carries `editor-css` (`editorkit.PageCSS`: `.cm-editor .cs-bar.state-N` with the
  light colour, the dark one under `:root[data-theme="dark"]` and for `system` on a dark OS) and `editor-marker`
  (`editorkit.MarkerJS`, shared with the VS Code extension), also for documents with errors, so palettes, the States
  panel, link and site flags and the theme toggle recolour the editor like the week. `#editor-styles` holds the CSS;
  META's grey bar and the bold name are in `style.css`. Tests: `TestEvaluateEditorBars`, `TestPageCSS…`,
  `editor/test/bars.test.mjs` (in `editor:test`); checked in headless Chrome in light, dark and with Okabe–Ito.
- **Not built:** MyST highlighting (MyST input is deferred anyway), a published extension, a
  JetBrains plugin.

## Licence and releases (decided 2026-10-25)

- **Licence: FSL-1.1-ALv2** (`LICENSE.md`, the fsl.software template, unchanged except the copyright line): any use,
  internal company use included, except a competing commercial product or service; each release becomes Apache-2.0
  two years after publication. Chosen for adoption while keeping room to earn from the concept. The name and logo
  aren't licensed (the licence's Trademarks clause). No CLA for now. Third-party licences ship as
  `THIRD_PARTY_LICENSES.md` in every archive (`mise run licenses`: Go modules in the binary, the Go standard library,
  the embedded fonts).
- **goreleaser** (pinned in `mise.toml`, no goreleaser-action): `.goreleaser.yml` builds linux amd64/arm64/armv7, a
  darwin universal binary and windows amd64/arm64 into `dist/release` (so `--clean` spares `dist/site`), reproducibly
  (`-trimpath`, commit timestamps). It writes an SPDX SBOM per archive (`<archive>.sbom.json`, syft pinned in
  `mise.toml`; listed in `checksums.txt`, so the signature and the attestation cover them; not byte-reproducible,
  because syft puts a random UUID into the document namespace), GPG-signs every archive and `checksums.txt`, attaches
  `release-key.asc`, and creates the release as a **draft**. **The preflight page ships as
  `canned-schedules-site_<version>.zip` (decided and built 2026-11-21):** a goreleaser hook runs `mise run site:zip
  <version>` (`web:build`, then `internal/tools/sitezip`: deterministic, sorted entries, fixed times, `index.html` at
  the root) into `dist/site-zip`, and the zip is in `checksums.txt` (signature, attestation) and among the release
  assets, like the schemas. A team hosts exactly the page of the version it pins, adding its own `site.json`. `mise run release:snapshot` builds locally without
  signing or publishing. The changelog skips `chore(…)` commits, so Dependabot's don't show.
- **`.github/workflows/release.yml`** on `v*` tags: build (goreleaser, key from `crazy-max/ghaction-import-gpg`, then
  `actions/attest-build-provenance` with `subject-checksums: checksums.txt`, so every listed file gets a provenance
  attestation), smoke (`release:smoke` per archive on its runner: ubuntu x86_64 and arm64, macOS, windows amd64 and
  arm64, and armv7 under qemu user-mode emulation via `qemu-user-binfmt` on ubuntu x86_64), publish (`gh attestation verify` for every
  archive, a `.sha256` sidecar per archive, then the draft is published; tags with `-` stay pre-releases, never
  "latest"). mise's `github:` backend verifies the attestations on install. Secrets: `GPG_PRIVATE_KEY`, `GPG_PASSPHRASE`, in the
  `release` environment (deployments limited to `v*` tags; the `build` job uses it), so branch workflows can't read
  the key. Release key: a dedicated ed25519 key, `B645234C9CB8175ECA5D78A5C8447A2252E9E7B6` (README and release
  notes print it). Tags: semver, **no build metadata** (`+…`): Go modules reject it and semver ignores it for
  ordering.
  - **Release by pushing a signed tag** (`git tag -s vX.Y.Z -m vX.Y.Z && git push origin vX.Y.Z`), **never on the
    Releases page** (decided 2026-11-08): the page tags and publishes in one step, so the release is public before
    the smoke tests run. That happened to `v0.2.1` (published as "latest" before its armv7 smoke test, without the
    `.sha256` sidecars, which were added by hand). The build job now stops first when the tag's release is already
    published (the tags endpoint finds published releases only, a draft gives 404).
- **Immutable releases are on (decided 2026-11-18),** here and in the companion: from the next release on, a published
  release's assets and tag are locked, and its version number can't be reused, so a bad release is fixed by the next
  patch. Drafts stay editable, so a run that fails before publishing can still be deleted and tagged again. Releases
  published before that date aren't locked.
- **Runner labels are pinned** to the newest explicit images (decided 2026-11-08): `ubuntu-26.04`,
  `ubuntu-26.04-arm`, `macos-26`, `windows-2025`, `windows-11-arm`, in every workflow and the consumer example.
  `ubuntu-latest` moved from 24.04 to 26.04 gradually, run by run, and 26.04 has `qemu-user-static` only as a
  virtual package, which broke `v0.2.1`'s armv7 smoke test. Bump the labels by hand, like the mise tools, when a
  newer image is stable.
- **Versions (decided 2026-10-25):** `v0.0.1-pre.1` … `pre.6` were pre-releases (never "latest", skipped by
  `go install …@latest` and mise's `latest`). From `v0.1.0` on, regular releases. Until 1.0, a **breaking change**
  (new `schema-version` date) raises the **minor** (`0.1.x` → `0.2.0`), a compatible change the **patch** (`0.1.0` →
  `0.1.1`), as Cargo and npm read 0.x semver, so `^0.1` never picks up a break. The date and the tool version move
  together; neither replaces the other. Pre-release tags (`-rc.1`) stay available for trying a release.
- **`--version`** (`cmd/canned-schedules/version.go`): goreleaser's `-ldflags -X` values pass through verbatim. Without
  them (`go install`, `go build`), the module version from `debug.ReadBuildInfo` is used when it matches the official
  semver.org regex after its `v` (`(devel)` stays `dev`), and `vcs.revision`/`vcs.time` fill in commit and date.
- **Dependabot** (`.github/dependabot.yml`): `github-actions` (the repo and `examples/consumer`), `gomod` and `npm`
  (`editor/`), weekly, one grouped PR per ecosystem, `cooldown: default-days: 14` (the two-week rule), commit prefix
  `chore(deps)`. The tools in `mise.toml` aren't covered (Dependabot doesn't read mise): bump those by hand.
  - **Auto-merge (decided 2026-11-18):** on pull requests opened by Dependabot, `check.yml` adds the `binaries` job
    (`release:snapshot`, every release archive) and the `automerge` job, which needs `check`, `test` and `binaries`
    and then runs `gh pr merge --auto --rebase` with the job's `GITHUB_TOKEN`. `needs` is the gate, so `binaries`
    isn't a required check in the ruleset. Merges made with that token start no `push` workflows, so `pages` and the
    master run of `check` wait for the next regular push.
  - **mise itself is pinned in every `jdx/mise-action` step** (`version:`, decided 2026-11-08), also bumped by hand
    under the two-week rule. Without it the action looks up the newest release on every run; on 2026-11-08 that
    request hung for 8 minutes during a GitHub outage, although all tools came from the cache in 4 seconds. With a
    pinned version the cached binary is used (the version is part of the cache key, so a bump costs one full
    download). No `sha256` input: one checksum can't cover all runner platforms, and the action checks mise's
    signed checksums anyway.
- **Coverage (Codecov):** the `check` job runs `mise run coverage` and uploads `coverage/coverage.out` with
  `codecov/codecov-action` (secret `CODECOV_TOKEN`, a repo secret so pull requests get it; forks upload tokenless).
  `codecov.yml` makes the statuses informational and turns PR comments off: Codecov serves the README badge, it
  doesn't gate merges. Pull requests opened by Dependabot skip both steps: their runs get no Actions secrets, and
  Codecov refuses a tokenless upload ("Token required because branch is protected").
- **CI matrix:** `check.yml` also builds and tests on ubuntu, macos and windows (Go only). `.gitattributes` forces LF
  so Windows checkouts don't break the golden fixtures; `assets/fonts` stays byte-identical. Tests avoid OS
  specifics: drive letters for absolute paths, no permission bits on Windows, diagnostic codes instead of OS error
  texts.

## Open

In priority order (agreed 2026-10-25, reordered 2026-11-08: companion tooling first, the AWS test last; 2026-11-18:
GitLab right after the composite action). Items 2–3 are also the **criteria for 1.0** (item 4 since 2026-12-13).

1. **Companion tooling, step 1 of #38** (see "Companion tooling"): release `v0.2.1` with the library (a compatible
   addition, so a patch; bump the example's pin in the same PR), so the companion can pin it and `api:diff` gets a
   base with the library; then the companion repo (a Go binary on the library: run it, `actions/upload-artifact`,
   run it again to post the comment with the links, since a binary can't upload workflow artifacts itself), its
   composite action, the GitLab component, the switch of `examples/consumer` to the action, and the public demo repo
   `canned-schedules-demo` for the recording last. It is the vehicle for item 2. Next (decided 2026-11-21): in the
   companion the trigger, label and digest of "Issue trigger and label", then the templates and example here; then
   the self-hosted playground ("Self-hosted playground and proposals"), GitLab first.
2. **A real catalog in use:** a catalog repo has run the full path (issue → catalog → publish → Terraform) for a few
   weeks, and what it needed has been folded back in.
3. **A quiet contract:** no breaking change (no new `schema-version` date) for about a month. Then freeze the date
   with 1.0; after that, breaking changes mean 2.0.
4. **The AWS recipes (`docs/aws.md`) count as verified by the emulator (decided 2026-12-13):** `mise run
   example:aws` applies them end to end (Terraform plans, CLI calls, stored crons replayed against `week`), and the
   docs say so in a note instead of the earlier "Unverified against AWS" warning. A live test of the EC2 and ECS
   recipes is no longer a 1.0 criterion. The on-call recipe passed a live run against a real account on 2026-12-13
   (`mise run aws:live`, see "Live on-call test"), which the note mentions; a live run of the scaling recipes would
   follow the same pattern (capacities at 0 so nothing costs money, `describe-scheduled-actions` asserting names,
   recurrences and time zone).

## Future ideas (not scheduled — don't build unasked)

- **Sphinx build artifacts** (the styling part is done, see "Sphinx kit"): the same docs build emits the canned
  schedules as artifacts; a cron expression as a tooltip; other themes than Furo. Open: where the docs live, in this
  repo or in a consumer repo.
- **Admonition-style SVG** (asked 2026-10-24, deferred): a second SVG showing the schedule as the page's Sphinx view
  does: a META card ("Schedule: summary"), the BASE card (`myst.BaseText`), one state-coloured card per STATE with one row
  per range, weekday `<title>` tooltips. Same pattern as the week SVG: a model with all coordinates in
  `internal/render`, a gomplate-compatible `templates/schedule-cards-svg.tmpl`, plain per-state fills with
  `prefers-color-scheme` and `--svg-theme` (no CSS variables), title and body tints pre-blended with `blend`. Content
  walk as in `internal/myst.Render`. No text wrapping needed (all lines are short and validated); monospace items,
  fixed card width; system fonts (embedding Ubuntu ≈ +60 KB). Channels when built: a CLI flag (only without errors)
  and a page download button. Estimated at about half a day.
- **MyST input** (asked 2026-10-25, deferred; keep the input tight until a real need appears): only worth it when
  MyST is the source of truth, e.g. schedules maintained inside a Sphinx handbook. Otherwise GFM stays the only
  input. Issue templates don't render MyST, a second grammar would double the parser, positions and fixtures, and
  `--myst-output-file` already covers docs from the GFM source. If built:
  - **Explicit flag** `--input-format gfm|myst` (default `gfm`), never auto-detected.
  - **A front end only:** a MyST reader that produces the same syntax as `internal/document`, so evaluation and
    output stay shared.
  - **Accepts only the shape `internal/myst` emits** (round trip). Test it by converting every golden input to MyST
    and back.
  - **Same output:** the same schedule in both flavours gives the same `base` and `week`.
- **First day of the week in previews** (asked 2026-10-25, deferred; worth it once users in regions with Sunday- or
  Saturday-first weeks appear). The setting is `representation.week-start` with `MON` (default, ISO 8601), `SUN` or
  `SAT`, plus a `--preview-week-start <day>` shorthand. The shorthand is applied after `--set-config-at`, like
  `--ascii-symbols`. On the page it is a dropdown plus `?weekstart=`.
  - **Changes only the order of the day rows** in the SVG, ASCII and page previews.
  - **The canonical JSON, the weekday syntax and `want.json` stay unchanged**, so the same schedule
    never comes out differently depending on who renders it.
  - **The SVG transition table keeps its canonical order**, so it matches the JSON.
  - A range that crosses midnight at the week boundary wraps from the last row to the first; SUN → MON already does
    that today.
  - With `SUN`, the weekend lands in the first and last rows, so `MON` stays the default.
  - About 1–2 h of work, including new `want.preview` fixtures via `gen.py`.
- **MyST generated during the Sphinx build** (asked 2026-10-25, deferred). The kit's extension would run the CLI
  when the build starts (`builder-inited`), for `canned_schedules_sources = "schedules/*.canned-schedule.md"` in `conf.py`,
  and write the MyST pages before Sphinx reads them. The Go tool still parses and validates, and an invalid schedule
  fails the build, so nothing drifts. That is the difference from the rejected Python transform that would have
  rendered GFM inside Sphinx without validating it.
  - Cost: the binary must be available where the docs are built.
  - The extension compares the tool version with the kit's `VERSION` and warns when they differ.
  - Until then, the "From schedule to docs page" recipe in `docs/sphinx.md` (a CI loop before `sphinx-build`) covers this.
- **Antora output** (asked 2026-11-09, deferred until a team using Antora asks; about half a day to a day). The
  same role as the Sphinx kit, for AsciiDoc sites:
  - **An AsciiDoc writer** (`internal/asciidoc`, `--asciidoc-output-file`, a page download), walking the document
    like `internal/myst.Render`. AsciiDoc has only the five built-in admonition types, so schedule blocks become
    blocks with roles (`[.schedule.schedule-state.state-2]` on an example block, the state's display name as the
    title), and the look comes from CSS only. Text through `diag.Sanitize`, as in MyST.
  - **Styling:** a third target of `templates/sphinx-schedule.css.tmpl` next to `Page` and `Furo`, for the Antora
    default UI's selectors and its dark mode, shipped through the playbook's `ui.supplemental_files`.
  - **A kit** like `internal/sphinxkit.Kit`: a deterministic zip with the CSS, the fonts (UFL), an example page and a
    README with the playbook snippet.
  - **Verified with a real Antora build** in both themes, as the Sphinx kit was.
  - Until then, the SVG (as an image) and the text form (as a literal block) embed in any AsciiDoc page.
- **Offline page (service worker)** (asked 2026-10-25, deferred): after loading, the page already works offline in its
  tab, and repeat visits reuse the HTTP cache (Pages: 10 minutes fresh, then a cheap revalidation). Offline use is
  the CLI's job; the footer points to it. If ever built, avoid stale results, because syntax changes break documents:
  network-first for `index.html`, `app.js` and `presets/index.json`; `app.wasm` cached under its build version so
  an old checker never meets new page code; the status line says "offline copy from <date>" when the cache serves.
  About half a day including offline and update testing.
- **Schedule catalog and distribution** (from the removed `UTILIZATION.md`): the repo (or a consumer repo) as the
  catalog of approved schedules as `*.canned-schedule.md` files with their generated outputs (see "Schedule files and
  generated outputs"). CI validates and renders every schedule and publishes the bundle as a versioned artifact (release assets
  or an internal registry such as Artifactory); a docs handbook (see the Sphinx idea) embeds the presets list,
  summaries and previews, linking to the versioned artifacts.
- **TOML companion as a converter** (asked 2026-10-25, deferred; worth it for a catalog or tool-generated schedules,
  not for the issue template). A `toml-to-md` helper, **not a second input format**: Markdown stays the only contract,
  so the parser, positions and fixtures stay single.
  - **Shape:** top-level `schema-version`, `name`, `summary`, `base`; `[x]` for `x-*` keys; states as an ordered
    `[[state]]` array (`id`, `ranges`), because TOML tables are unordered and painting depends on source order. Each
    range is a **triplet** `["14:00", "22:00", "MON-FRI"]` (start, end, weekday expression): the array separates the
    parts, so the `to`/whitespace rules (`invalid-range`) don't apply, and every part has its own position. Times and
    weekday expressions keep their grammar and error codes (`internal/expr`); weekdays stay one expression string,
    not a list. Inline tables (`{from, to, days}`) rejected: verbose, one line only in TOML 1.0, misspellable keys.
    Times always quoted; reject TOML local times. Unknown keys are errors. YAML rejected: YAML 1.1 reads `06:00` as
    base-60 `360`.
  - **JSON Schema for the TOML** (`schema/toml-request.schema.json`, draft 2020-12): one file for the Go converter
    (decode, then validate with `santhosh-tekuri/jsonschema`) and for editors via Tombi (completion, hover, errors).
    Shape only: `additionalProperties: false`, triplets as `prefixItems` + `minItems: 3` + `items: false`, `x-*`
    rules as in the META schema, plus a simple time pattern for feedback while typing. Weekday expressions,
    `--sample-interval`, state existence and duplicates stay in Go (no second grammar source).
  - **Tombi as a dev tool** (pinned in `mise.toml`, like rumdl for Markdown; never at runtime). Key order through
    `x-tombi-table-keys-order: "schema"` (scalars, `[x]`, `[[state]]`) is cosmetic: `tombi format` only, never a CI
    error, since the converter's output doesn't depend on key order. **Arrays are never sorted** (`[[state]]` and
    `ranges` order is painting order): no `x-tombi-array-values-order`, and the schema's `description` says why.
    Verify extension names, schema association (`#:schema` or `tombi.toml`) and whether `tombi lint` reports key
    order against Tombi's current docs before relying on them.
  - **Exposed as a subcommand** `canned-schedules toml-to-md <file.toml>` (stdout or `--md-output-file`, atomic). The
    converter checks only the TOML shape (schema above), writes canonical Markdown (fixed block order, `HH:MM`, items
    as `` `14:00` to `22:00` MON-FRI ``), runs the normal pipeline on it and maps diagnostics back to TOML positions
    via a table from Markdown item parts to TOML array elements.
  - Optional `md-to-toml` from the `document` syntax (prose and comments are lost; document that). Test: every golden
    input MD → TOML → MD gives the same `want.json`.
  - Pick the Go TOML library by its position info: line numbers for keys and for **array elements**; without element
    positions, errors fall back to the line of the `ranges` key. About half a day.
- **Compact form** (designed 2026-11-21, not scheduled): a line-based syntax with its own lexer, as a fenced block in
  Markdown or as a file of its own. Worth it if authors find alerts plus backticks too fiddly, or for long rosters
  (the 30-person preset: about 40 lines instead of about 120). The cost is a second input grammar (positions, errors,
  fixtures), and on GitHub/GitLab the schedule renders as code, not as prose, which cuts against "readability for
  humans first". So the alert syntax stays the default; decide after the catalog (item 2 under "Open") shows a need.

  ````markdown
  ```canned-schedule
  !name     Support Desk
  !summary  Channels customers can reach
  x-team:   customer-care

  !base     Closed

  Email     MON-FRI  07:00 to 21:00
            SAT      09:00 to 17:00
  Phone     MON-FRI  09:00 to 12:00
            MON-THU  13:00 to 17:00
  ```
  ````

  - **Self-contained:** the name is inside (`!name`), so the fence content is the whole schedule. Everything outside
    the fence is prose, the H1 included. A file `<name>.canned-schedule` holds the same bytes as the fence, so
    an issue's schedule and a proposal (issue or playground → catalog file) are copy and paste; outputs keep their names
    (`office-hours.canned-schedule.json`, …). Positions in Markdown add the fence's opening line.
  - **Directives start with `!`** and only the spec defines them: `!name`, `!summary`, `!base` (later
    `!schema-version`, `!description`). The sigil means state names need no reserved words (a state may be called
    `Base`), and new directives stay compatible. Echoes `[!SCHEDULE-…]`. Rejected: `@` (mentions when copied out of
    the fence), `:key:`, and a shared sigil for `x-*` keys, which would mix user data with the spec's namespace.
  - **User data is `x-<name>: value`**, the META item without backticks, recognised by the colon right after the first
    word (so even a state named `x-team` stays unambiguous). Keys follow the META schema, no spaces. Whitespace
    around the colon is allowed.
  - **Values run to the end of the line** (`!summary`, `!name`, `x-*`), trimmed with `document.IsSpace`; `#`, `:`,
    `\` and quotes are literal after the first colon. Limits apply to the joined value.
  - **Ranges:** `<State> <days> <start> to <end>`, weekday before time; times and weekday expressions keep their
    grammar and codes (`internal/expr`). **An indented line is another range of the state above;** a state name may
    appear again later, which only means "paint it again here". Painting order is line order. Blank lines mean
    nothing.
  - **Continuation: a leading `\`** (first non-space character of a line) continues the line above, joined with one
    space; everything after the marker is literal, so no escaping. Ranges can't be continued (`invalid-range`, as a
    range split over two lines is today). A trailing `\` followed by a continuation-looking line warns
    (`trailing-backslash`, "a continuation goes at the start of the next line"), since shell habit puts it there.
  - **The fence:** exactly one, info string exactly `canned-schedule` (lowercase, nothing after it; the version goes
    into `!schema-version` so it survives copying), backtick or tilde, any length. A second fence is
    `duplicate-block`; no fence (and no alert directives) is an error (`missing-schedule`), which catches typos in
    the info string. Alert directives and a fence in one document is an error.
  - **Errors** (codes are illustrative): `unknown-directive` (`!sumary`; `!x-owner` points to `x-owner:`),
    `meta-schema` (`owner:`, `x-Owner:`), `invalid-range` (an indented range with no state above, a continued range).
  - **Open:** `--input-format markdown|compact` (explicit, never from the file name, as decided for MyST; tasks may
    pick it by suffix); the suffix `.canned-schedule`; comments in the file (start without: the "why" lives in the
    issue, MR or commit; `!note` is possible later, compatibly); whether the canonical writer emits compact form for
    catalog files.
  - **In a catalog:** `<slug>.canned-schedule` next to `<slug>.canned-schedule.md`, never both for one slug (same
    outputs); see "Self-hosted playground and proposals" for proposals, the slug match and `catalog.form`. The
    gitignore patterns for outputs stay as they are; the source glob gains `*.canned-schedule`.
  - **In the Sphinx kit** (asked 2026-11-21): a directive `canned-schedule` that renders the compact form in the
    same style as the admonitions `internal/myst` writes, or as highlighted code. Used as
    ````` ```{canned-schedule} ````` in MyST (`.. canned-schedule::` in reST), with `:admonitions: true|false`:

    ````markdown
    ```{canned-schedule}
    :admonitions: true

    !name     Night Shift
    !base     Minimum
    Medium    SUN-THU 22:00 to 06:00
    ```
    ````

    - **A subclass of `sphinx.directives.code.CodeBlock`,** registered by the kit's `_ext/canned_schedules`
      (`app.add_directive`), with `option_spec` extended by `admonitions` (`true` or `false` via
      `directives.choice`, default `true`) and the language fixed to `canned-schedule`; `CodeBlock`'s own options
      (`caption`, `linenos`, `emphasize-lines`, …) keep working for the code view. `false` returns `super().run()`.
    - **`true` delegates to the binary, never to Python:** the directive passes the content to `canned-schedules
      --input-format compact --myst-output-file …` (plus the kit's flags, see below) and nested-parses the MyST it
      returns, so the admonitions are exactly `internal/myst`'s, with the `state-N` classes from the config order.
      A Python parser of the compact form is rejected for the same reason as the Python transform for GFM (see
      "MyST generated during the Sphinx build"): a second grammar that doesn't validate. Cost as there: the binary
      must be available where the docs are built; the extension compares its version with the kit's `VERSION`.
    - **Errors fail the build:** diagnostics become Sphinx warnings at the directive's source line plus the
      diagnostic's line inside the content (an error under `-W`), with the CLI's message; nothing is rendered for an
      invalid schedule, so docs never show a schedule CI would reject.
    - **Same flags as everywhere:** `conf.py` names the args file (`canned_schedules_args =
      "canned-schedules.args"`), so a schedule in the docs is checked like one in CI.
    - **The code view needs no binary:** a Pygments lexer for `canned-schedule` (directives, `x-` keys, states,
      weekdays, times, `to`, continuation `\`) registered by the extension, which also highlights a plain
      ```` ```canned-schedule ```` fence. It mirrors the grammar only for colours and never decides validity.
    - **Verified as the kit is:** `sphinx-build -W` with furo and myst-parser, both views in light and dark, an
      invalid schedule failing the build at the right line.
  - **Architecture:** a front end producing the same `document` syntax, like the TOML and MyST ideas, so evaluation,
    output and fixtures stay shared. Test: every golden input converted to compact form and back gives the same
    `want.json`.
  - **A switch on the page** (asked 2026-11-21): Markdown / Compact above the editor, converting the editor content
    both ways through the canonical writer (`web.Evaluate` returns both forms). "Markdown" rather than "CommonMark":
    the alert syntax is GFM. Lossy on purpose, like the canonical form: Markdown → compact drops prose, other alerts
    and links, so the page asks first when there is any (the same check as unsaved edits), and switching back doesn't
    bring them back. Enabled only while the document has no errors, since conversion needs a parsed schedule; the
    page's undo restores the previous text. The form shows in the permalink (`?form=compact`) and selects
    `--input-format` for the checker and the Equivalent CLI flags box. Presets stay Markdown and are converted on
    load when the switch says compact.
  - **The compact form in the canonical JSON** (asked 2026-11-21, later): a field with the schedule in normalised
    compact form, so the output carries its own source. `week` and `transitions` are painted results; the ranges in
    painting order, which regenerate everything, are only in the source today. Uses: review from the
    JSON alone, a readable diff in a catalog, a round trip check (evaluate the field, get the same `base` and `week`).
    No new exposure: `name`, `summary` and `annotations` already carry everything the text adds apart from ranges.
    - **Shape:** `source: {"format": "compact", "text": "…"}` rather than a bare string, so a later format or version
      is a new `format`, not a changed meaning. Optional in the schema (a compatible addition, no new
      `schema-version`).
    - **The spelling becomes contract surface,** the reason `digests` and the transitions' `sha` were removed: a
      change to the canonical writer would change the field. So define it as "evaluates to this output", never as
      exact bytes; golden fixtures pin the text anyway, and consumers must not hash or compare it byte for byte (the
      README says so, as for key order).
    - **Needs the compact form first.** Until then the canonical Markdown could fill the same slot
      (`"format": "markdown"`), but that is better decided together with the compact form.
- **Week-scoped variants for one-off changes** (discussed 2026-12-18; the user's choice: one-off swaps stay out of the
  ranges). The week model stays: a one-off change ("Brynja takes Tuesday's shift on 5 January") is a whole schedule
  scoped to an ISO week or a year by a spec key in META, for example `` valid-for: `2027-W01` ``. No `can-` or other
  prefix: keys without `x-` are already reserved for the spec, as `schema-version` is.
  - **Values:** an ISO 8601 week (`2027-W01`; `2026-W53` exists), a year (`2027`, a yearly rota), perhaps an
    interval (`2027-W01/2027-W03`).
  - **Still no time zones** ("No time zones", 2026-10-24): the week starts on Monday 00:00 wall clock; the zone stays
    downstream.
  - **Output:** `valid-for` as written plus plain dates without a zone (`"from": "2027-01-04"`, `"until":
    "2027-01-11"`, exclusive), so targets need no ISO week arithmetic. EventBridge Scheduler's `start_date` and
    `end_date` and ASG scheduled actions' start and end times take them: a variant deploys beside the regular schedule
    and expires on its own.
  - **A whole week, not a patch:** the variant replaces the regular schedule for its week, so it reads on its own and
    the week SVG previews it unchanged. Painting a swap (a Grafana input channel, among others) is then a copy of the
    current week with one change, proposed as that week's full text.
  - **Which schedule it replaces:** a second key (`replaces: night-shift`), so the catalog rule "file name from the H1"
    stays; a file naming rule (`night-shift.2027-W01.canned-schedule.md`) is the alternative.
  - **Precedence:** a week beats a year, a year beats the unscoped schedule; two variants for the same week of the same
    schedule are an error in the catalog's review.
  - **Compatibility:** older binaries reject unknown META keys, so a file with `valid-for` fails there (correct, but it
    likely means a new `schema-version`; the docs say so). It is a spec key that scopes the week without changing its
    ranges, so the rule that `x-` keys never affect the domain model stands.
- **Loose schedules in issues** (designed 2026-12-13, not scheduled): an author files an issue in whatever Markdown
  they like (headings, lists, tables, `Regular: Mon-Fri 6:00-22:00`), and the issue bot answers with the schedule as
  the strict syntax would write it, for the author to paste back. **An addition to the issue intake only:** the strict
  syntax stays the one contract everywhere else (catalog files, the playground, merge request reviews, the CLI's
  check), and nothing accepts loose text as a schedule. The bot's side (when it reads an issue, what it posts) is in
  the companion's CLAUDE.md.
  - **A converter, not an input mode:** loose Markdown in, strict Markdown out, plus warnings for every
    interpretation; the strict checker then runs on the result, unchanged. A subcommand like the planned
    `toml-to-md` and a library function (names open, e.g. `canned-schedules loose-to-md`, `ReadLoose`). Forge-free,
    so it lives here; the companion only posts.
  - **Rewritten in place:** only the recognised blocks become `[!SCHEDULE-…]` blocks where they stood; prose stays
    byte for byte, so the issue's "why" survives and the strict parser reads it as prose. A text that already holds a
    `[!SCHEDULE-` marker is strict and is refused: no half-converted documents with two readings.
  - **Detection by Markdown block, anchored on state ids, no guessing:**
    - Code blocks, HTML, link definitions and other alerts are always prose. The H1 is the name. Another heading counts
      only when its text is exactly a configured state id or `Base: <state>`.
    - List items and table rows are candidates. A paragraph counts only when **every** line has a schedule shape
      (`<state>: <ranges>`, `Base: <state>`), all or nothing.
    - A candidate counts only when it belongs to a configured state: under a state heading, starting with `<state>:`
      or `**<state>**`, or a table row with a state column. "We met on Monday at 10:00" has no state and stays prose.
    - **Near-misses warn, nothing is dropped silently:** a line with a time-like and a day-like token that wasn't
      taken gets a warning ("looks like a range but was read as prose: no state"), at its position. Silently dropped
      prose was a bug of the admonition design.
  - **Exact matching through alias tables, no edit distance (decided 2026-12-13):** after normalising case, trailing
    dots and the diacritics a pack allows, a token either is in a table or isn't. Every reading has a reason that can
    be quoted and pinned in a fixture; Levenshtein would need thresholds, make short states (`Off`/`On`) one typo
    apart, and multiply collisions between languages. A typo (`Wendesday`, `Regluar`) is an error the author fixes.
  - **Did-you-mean only in diagnostics:** edit distance may suggest (`unknown-state: "Regluar"; did you mean
    Regular?`), never decide. Messages aren't contract, so this helps the strict checker as well; the page could
    offer the fix as a click, made by the author.
  - **Language packs, data not code:** embedded JSON with a schema (`en.json`, `de.json`, …), so a language is a data
    PR with tests. English is always on (the canonical tokens are English anyway); others are opt-in through a
    repeatable flag (`--loose-language de`), set like any rule in `canned-schedules.args` or `site.json`. **The text
    never declares its language** (hidden state, as with the rejected custom prefix). Output is always canonical
    English. A pack declares:
    - weekdays (full, abbreviated, dotted: `Mo.`), day groups (`weekdays`, `werktags`, `Wochenende`, `daily`,
      `täglich`), keywords (`to`, `till`, `bis`; `except`, `außer`), time words (`noon`, `Mitternacht`);
    - **how times are written:** 12-hour markers (`en`: `am`/`pm`; `de`: none), suffixes (`de`: `Uhr`, `h`) and
      whether one at the end of a range covers both times (`9 bis 17 Uhr`; `en`: `9-5pm` read as 09:00 to 17:00, with
      an "interpreted as" warning), separators (`de`: `.` too, but only with a suffix);
    - **date shapes to leave as prose** (`de`: `1.12.`, `1.12.2026`), so `Mo 1.12.` never reads as 01:12; schedules
      have no dates;
    - **day-period words, refused (decided 2026-12-13):** `6 Uhr abends`, `6 in the evening` are not converted,
      deliberately. `morgens`, `früh`, `vormittags`, `mittags` (after a time), `nachmittags`, `abends`, `nachts`;
      `in the morning`, `in the evening`, `at night`, `o'clock`. A time followed by one is an error (code e.g.
      `ambiguous-time`, "write 18:00"), because reading `6 Uhr` and ignoring `abends` would be silently wrong.
      `halb neun` and the like stay prose.
  - **Collisions are checked when packs are combined:** `Do` is Thursday in German and Sunday in Spanish, `Ma`
    Tuesday in French and Monday in Danish. A set of enabled packs with a conflicting token is `invalid-flag`, naming
    the token and the languages; a test enables every pair and requires each conflict to be declared or resolved (a
    token marked "exact, day position only", as `So` and `Do` are next to English words).
  - **The default detection pattern comes from the packs:** the companion's `--loose-schedule-pattern` (see its
    CLAUDE.md) defaults to "a time and a day word, in either order", generated from the enabled packs' tables (a
    library function), so language stays opt-in in one place. RE2 has no lookahead, so the AND is both orders; for
    `en` roughly `(?is)TIME.*DAY|DAY.*TIME` with `TIME = \b(?:[01]?\d|2[0-3])(?::[0-5]\d|\s?[ap]\.?m\b)` and whole
    weekday words (`month`, `friend`, `wedding` don't match). `de` adds `Uhr`/`h` times, the shared suffix
    (`9 bis 17 Uhr`) and `Mo Di Mi Do Fr Sa So`.
  - **Tests:** every golden valid input written loosely in a few styles converts to a document with the same
    `want.json`; fixtures pin the "interpreted as", near-miss and refusal warnings.

## Working conventions

- **Go boilerplate (`40d6d86`):** module `github.com/iilei/canned-schedules`, `go 1.26.0` in `go.mod` (the oldest
  supported Go release; raised from 1.25 on 2026-11-08, when 1.25 left security support). `mise.toml` pins
  `golangci-lint`, `go`, `node` (`test:wasm`, the editor bundle), `goreleaser`, `syft` (SBOMs), `rumdl` and `apidiff` (`api:diff`). Tasks:
  `fmt`, `fmt:check`, `vet`, `lint`, `lint:md`, `fmt:md`, `test` (with `-race`), `coverage`, `build`, `tidy`,
  `check` (runs all non-mutating checks), `licenses`, `docs`, `golden:check`, `api:diff`, `example:test`, `example:aws`, `test:wasm`,
  `web:build`, `web:serve`, `fonts:braille`, `release:snapshot`, `release:smoke`, `release:verify`. `.golangci.yml`
  is strict (`mnd`, `nonamedreturns`, `godot`, `testpackage` outside tests, …). `.goreleaser.yml` handles releases.
  - **The old pipeline's tools (cue, jq, yq, gomplate, markdown-tool, jsonschema) are gone** from mise; rumdl came
    back for Markdown style only (see "Linting").
- **Boilerplate is adapted:** main package `./cmd/canned-schedules`, anchored `.gitignore` binary rule
  (`/canned-schedules`), golangci import prefix `github.com/iilei/canned-schedules`, release texts renamed. Test files
  have relaxed lint rules (`mnd`, `perfsprint`, complexity linters, `fieldalignment`, `rangeValCopy`/`hugeParam`).
- **Go layout** (skeleton since 2026-10-24):
  - `.` (package `cannedschedules`): the library facade (see "Companion tooling").
  - `cmd/canned-schedules`: the CLI entry point (`--version`): input reading, report output and exit codes (see
    "Error reporting").
  - `internal/report`: the error report (txt, JSON, built-in Markdown template).
  - `internal/render`: preview downsampling, the SVG and ASCII render models and rendering.
  - `internal/files`: display paths (home as `~`), path-free OS errors, atomic writes; shared by report and SVG.
  - `internal/htmlpreview`, `internal/web`, `cmd/canned-schedules-wasm`, `web/`: the browser preflight page (see
    "Preflight page").
  - `internal/myst`, `internal/sphinxkit`, `assets/`: MyST output and the Sphinx kit (see "Sphinx kit").
  - `internal/canonical`: the canonical form and the text form (see "Schedule files and generated outputs").
  - `internal/editorkit`: the editor kit (see "Editor kit").
  - `cmd/canned-schedules/watch.go`, `internal/cli/watch.go`: the watch subcommand (see "Watch subcommand").
  - `examples/consumer/`, `examples/test-consumer.sh`: the setup for repos that use the tool (same section).
  - `examples/aws/`, `examples/test-aws.sh`: the AWS recipes as working files, tested against an emulator.
  - `templates/`: the repo-baked templates (`markdown-gfm.tmpl`, `schedule-svg.tmpl`, `schedule-ascii.tmpl`,
    `sphinx-schedule.css.tmpl`), embedded.
  - `schema/`: a Go package that embeds `config.json`, `config.schema.json`, `meta.schema.json` and
    `output.schema.json` (`go:embed`), plus `Compile`. Its test validates every golden `want.json` against the output
    schema.
  - `internal/diag`: diagnostics, error codes, `Golden()` (fixture format) and `Format()` (for humans).
  - `internal/config`: implemented. Embedded config, `--set-config-at`/`--set-config-value` overrides (replace only,
    index must exist, unknown key is an error), JSON Schema validation (`santhosh-tekuri/jsonschema/v6`), Go-only
    checks (duplicate state ids/symbols are errors, fewer styles than states is a warning).
  - `internal/cli`: flag parsing with the stdlib `flag` package (no CLI dependency, to keep WASM small) and `Run`.
  - `internal/document`: implemented. goldmark-based parser producing the syntax (name, META/BASE/STATE directives,
    list items as code/text tokens) with positions. Handles name/summary rules, marker errors, misplaced directives
    (code spans are masked, so docs that show the syntax in backticks are fine), duplicate blocks, empty states,
    missing titles, and non-list content (`invalid-range` in STATE, `meta-schema` in META, `unexpected-content` in BASE).
  - `internal/expr`: implemented. Parses one STATE item into a `Range` (start/end minutes, weekday list with wrap-around
    expanded). Item shape must be code, ` to `, code, whitespace plus weekdays (`invalid-range` otherwise). Times
    `H:MM`/`HH:MM` (`invalid-time`), multiples of `--sample-interval` (`sample-interval`), weekdays per the decided rules
    (`invalid-weekday` at the offending word, `-` or `,`).
  - `internal/schedule`: META validation against the embedded schema (schema errors mapped to the key or value
    position), state and base resolution, range parsing via `expr`, and painting (`paint.go`: every minute of the week
    starts as base, ranges are painted in source order, then split into per-day runs), transitions with cron
    (`transitions.go`) and the self-check against the output schema (`output.go`; a failure is reported as
    `output-schema`, an internal error). `Evaluate` returns the canonical output or diagnostics.
  - `internal/cli/golden_test.go` runs every fixture (101 at the time of the ASCII preview), including `want.preview`
    (the bucketed day rows of the ASCII preview). There is no skip logic any more; a failing fixture fails the build.
- **Issue templates (decided 2026-11-18): three short variants that teach by example,** `canned_schedule_request.md`
  (office hours: a base and one range), `canned_schedule_night_shift.md` (crossing midnight) and
  `canned_schedule_friday_peak.md` (two states, the later range wins), in `.github/ISSUE_TEMPLATE/` (with frontmatter),
  `.gitlab/issue_templates/` and the consumer example. No explanatory text: the rules live in the docs' Syntax page
  section, linked from each template.
  - **The states are a hidden HTML comment,** not an `x-states` META key: `x-*` values reach every schedule's JSON output,
    aren't checked and hold 48 characters at most. The config stays the contract, and an unknown state already fails
    with the configured list.
  - **Every template ends in a Ready box (decided 2026-12-13):** `<!-- Tick Ready when the schedule is done: that
    seals it for review. -->` and `- [ ] Ready`. The companion's issue preview waits for the tick before it shows the
    next step and seals the schedule then (its "Ready seal"). The copies that are the template verbatim (the
    office-hours preset, the consumer's and the AWS example's schedules) carry the box too: it is prose there, and
    one rule (verbatim) beats a stripped variant in three places.
  - **No `Schedule` label in the templates (since 2026-11-21):** CI sets it once the schedule is valid (see "Issue
    trigger and label"); GitHub's frontmatter keeps `triage`. The GitLab templates ended in `/label ~Schedule` until
    then. `TestIssueTemplates` (`internal/cli/templates_test.go`) requires each GitLab template to be exactly the
    GitHub body, no diagnostics, the built-in states in the comment and the link. `.rumdl.toml` ignores MD028/MD032
    (and MD025 on GitHub) for them, and excludes golden inputs from linting (`mise run lint:md`).
  - **Quote frontmatter values (fixed 2026-11-21):** GitHub silently ignores a template whose frontmatter isn't valid
    YAML; the chooser jumps to a blank issue and no labels are set. `name: Schedule request: office hours` (an
    unquoted `: `) did that to all three, here and in the demo repo, from `eed9610` on. `TestIssueTemplates` now
    checks the flat `key: value` shape (`checkFrontmatter`), since the repo has no YAML parser.
- **JSON key order is part of the output:** `Output` and `Transition` fields are in the documented key order (the
  `Transition` order needs a `fieldalignment` exemption), and the golden runner compares the exact text.
- **Golden fixtures** live in `testdata/golden/` (format in its README), generated by `testdata/golden/gen.py`: `valid/`, `warn/` and `error/` cases, each with
  `input.md`, optional `args` (one arg per line), and `want.json` and/or `want.diag` (`<severity> <line>:<col> <code>`).
  They are the spec. Don't regenerate them from the implementation.
- Generated files (`coverage`, `*coverage.txt`, the binary) are gitignored. Never commit them.
- **Help and generated reference (decided 2026-10-25):** the flag set's usage strings (`newFlagSet` in
  `internal/cli`) and `diag.Codes` are the single source for `--help` (`cli.Help`) and for the docs' flag tables
  (`docs/usage.md`) and diagnostic-code table (`docs/error-reports.md`), which sit between `<!-- generated: … -->`
  markers. `TestDocsReference` fails when they are stale; `mise run docs` regenerates them. `flagGroups` orders the flags and names their placeholders and
  defaults; tests require every registered flag there once and every `Code` constant in `diag.Codes` once. `-h`,
  `--help` (also with other arguments) print the help to stdout and exit 0; `--version` is a regular flag. revive's
  `exported` rule is on. `Example` tests exist only for the library at the root (everything else is `internal/`);
  skipped on purpose: the docs site (see "Documentation site") covers the library in `docs/library.md`.
- **Examples in messages and docs:** times sit on a 15-minute grid (`6:15`, `21:45`). Never use `23:59`: it reads
  like a recommended end of day, but the end of a range is exclusive and "until midnight" is written `00:00`. The
  `24:00` error says exactly that.
- Commits follow conventional style (`feat:`, `feat!:` for breaking changes, `docs:`, `chore:`).
- An earlier AI-assisted authoring skill was removed on purpose (`8f556d4`). Don't reintroduce it unasked.
