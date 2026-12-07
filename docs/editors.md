# Editors

Schedules are Markdown files, so any editor will do. For a closer look, `canned-schedules editor-kit` writes colours
for the schedule syntax in nano, VS Code and TextMate editors such as JetBrains IDEs:

```sh
canned-schedules editor-kit --output-dir .editor-support
```

The directives, weekdays and META keys come from the tool itself; the states and their colours come from the config.
Pass the same flags as for checks, a catalog's `canned-schedules.args` included, and the kit shows exactly the
catalog's states: a catalog with the states `Nobody`, `Team-EU` and `Team-US` gets those, each in its own colour, and
a BASE or STATE line naming any other state is marked as unknown. Nobody edits a grammar by hand.

:::{note}
Colours are not a check. A schedule that looks right in the editor can still have errors: `canned-schedules` (or
`mise run schedule:render` in a catalog) says whether it is valid.
:::

## What the kit holds

| File                                              | For                                                              |
| ------------------------------------------------- | ---------------------------------------------------------------- |
| `nano/canned-schedule.nanorc`                     | nano                                                             |
| `canned-schedules.vsix`                           | VS Code: the extension to install                                |
| `vscode/`                                         | The same extension unpacked, so a change shows in a diff         |
| `textmate/`                                       | A TextMate bundle with the full grammar, e.g. for JetBrains IDEs |
| `README.md`                                       | How to load each, and the states of this kit                     |
| `VERSION`                                         | The tool's version and the config's digest the kit was made from |

Every file says which tool version and which config made it. The files are written atomically and are the same for
the same version and config, so a kit can be committed and checked for drift: run the command again and
`git diff --exit-code .editor-support`.

## nano

```sh
nano --rcfile=.editor-support/nano/canned-schedule.nanorc schedules/office-hours.canned-schedule.md
```

Each BASE and STATE block gets a bar in its state's colour down its quote markers (the dark theme's colour, as the
ASCII preview shows it), the META block a grey one; directives, times, weekdays and META keys get colours of their
own. In a list item that starts with a time, what doesn't fit a range turns red: a time without backticks, a
separator other than `to`, a malformed time or `24:00`. `--rcfile` reads only this file; to keep your own settings,
add `include "<path>/canned-schedule.nanorc"` to `~/.nanorc` instead. The colours need a terminal with 256 colours.
nano matches line by line and doesn't know blocks, so a weekday name in prose gets the weekday colour too, and a list
item in prose that starts with a time can turn red.

## VS Code

```sh
code --install-extension .editor-support/canned-schedules.vsix --force
```

Schedules stay Markdown files, with preview, outline and every other Markdown feature: the extension adds scopes for
the schedule syntax to VS Code's Markdown grammar (an injection), and paints each state's colour from the config, the
light or the dark one with the theme, behind the quote markers of its blocks and behind its name. Other alerts such
as `[!NOTE]`, near-misses such as `[!SCHEDUEL-STATE]` and schedules shown in code blocks stay plain Markdown.
Hovering over a part marked as illegal (see the table below) explains it, with an example and a link to the syntax
page. It also works in Restricted Mode, so a freshly cloned catalog that VS Code doesn't trust yet shows the colours too:
its script only reads the open document and draws the bars.

The extension is generated per catalog and not published: install it from the kit. All kits share one extension id
(`canned-schedules.editor-kit`), so a VS Code profile holds one catalog's kit at a time; `--force` replaces it.

Themes colour the scopes the grammar assigns, for example:

| Part                                               | Scope                                                                                                |
| -------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| `[!` and `]`                                       | `punctuation.definition.admonition.begin` / `.end`                                                   |
| `SCHEDULE`                                         | `entity.name.namespace.schedule`                                                                     |
| `META`, `BASE`, `STATE`                            | `entity.name.type.directive`                                                                         |
| A configured state                                 | `constant.language.state`, and `constant.language.state.state-<N>` by its place in the config        |
| Another name                                       | `invalid.illegal.unknown-state`                                                                      |
| A META key                                         | `variable.other.attribute`                                                                           |
| A range                                            | `meta.time-range`, with `constant.other.time`, `keyword.operator.range` and `constant.other.weekday` |
| `24:00`, `6:0`, `0600`                             | `invalid.illegal.time`                                                                               |
| A time without backticks                           | `invalid.illegal.missing-backticks`                                                                  |
| A separator other than ` to ` (`-`, `until`, `TO`) | `invalid.illegal.separator`                                                                          |
| Any other item in a STATE block                    | `invalid.illegal.range-item`                                                                         |

Every scope ends in `.canned-schedule`.

## JetBrains IDEs

Settings → Editor → TextMate Bundles → `+`, then choose `.editor-support/textmate`. The bundle registers
`*.canned-schedule.md` as a file type of its own with the full grammar: Markdown from the IDE's bundled TextMate
grammars, the schedule syntax on top. JetBrains' Markdown plugin then no longer handles these files (no Markdown
preview for them).

:::{warning}
Unverified in a JetBrains IDE so far: the grammar is tested with VS Code's tokenizer, and the bundle follows the
format JetBrains documents for TextMate bundles.
:::

## In the playground

The playground's editor paints the same bars as the VS Code extension: each state's colour behind its blocks' quote
markers and its name, the META block grey. The colours come from the same config as the week, so a palette, the
States panel, a link's or the site's flags and the light/dark toggle change them on the next check; the checker also
hands the editor the directive pattern, so it finds blocks as the kit does.

## In a catalog

The [consumer example](catalog.md) has two tasks for this: `mise run schedule:editor-kit` writes the kit into
`.editor-support` with the catalog's `canned-schedules.args`, and `mise run editor <file>` opens a schedule in nano
with its colours. Commit the kit, so everyone gets the same colours without installing anything, and generate it
again when the states or the tool's version change.
