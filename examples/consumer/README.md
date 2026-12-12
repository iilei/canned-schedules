# Canned schedules in your repo

A ready-to-copy setup for a schedule catalog: a repo that keeps approved schedules as `*.canned-schedule.md` files and
checks schedules proposed in issues. Everything runs through [mise](https://mise.jdx.dev) tasks, so CI and your machine use
the same commands. This folder is tested in the canned-schedules CI (`mise run example:test`).

| File                                          | What it does                                                         |
| --------------------------------------------- | -------------------------------------------------------------------- |
| `mise.toml`                                   | Pins the canned-schedules release and defines the `schedule:*` tasks |
| `scripts/canned-schedule`                     | The tasks themselves (POSIX `sh`); runs without mise too             |
| `canned-schedules.args`                       | Flags for every call, one per line                                   |
| `.gitignore`                                  | Keeps the generated files out of git                                 |
| `schedules/office-hours.canned-schedule.md`   | An example schedule (the office hours template's example)            |
| `.github/ISSUE_TEMPLATE/canned_schedule_*.md` | The three issue templates people propose schedules with              |
| `.github/workflows/schedule-request.yml`      | Checks proposal issues and keeps one comment with the result         |

## Set up

1. Copy the files into your repo (merge `mise.toml` and `.gitignore` if you have them already) and run `mise install`.
2. Install the pre-commit hook: `mise generate git-pre-commit --write --task schedule:pre-commit`.
3. Put schedules under `schedules/` as `<name>.canned-schedule.md`. The `.gitignore` patterns cover that folder only;
   adjust them if you keep schedules elsewhere.

## Tasks

- `mise run schedule:render [file...]`: renders every schedule git doesn't ignore (or the given files) into
  `.canned-schedule.json` (the canonical output), `.canned-schedule.svg` (the preview, with the schedule embedded) and
  `.canned-schedule.txt` (the text form: the canonical schedule with the ASCII preview). It prints the text form, in
  colour on a terminal, reports every broken file before it fails, and deletes outputs that would otherwise be stale:
  those of a file that failed, and those whose source is gone. Files git tracks are never deleted.
- `mise run schedule:watch <file>`: redraws the schedule's week, in colour, every time the file is saved, and writes
  the same three files next to it while the schedule is valid. When it breaks, the diagnostics show instead and the
  files of the last valid save stay; the status line says from when. It runs `canned-schedules watch` with the
  arguments from `canned-schedules.args` (restart it after changing them) until Ctrl+C, and goes well in a second
  terminal next to the editor. `--highlight-changes` before the file shows what each save changed (cells, the title)
  in reverse video, for one poll interval (`--poll-interval-ms 500` makes it a half-second flash).
- `mise run schedule:check <file> [out-dir]`: checks one proposal, for example an issue body, and writes
  `report.md`, `report.json`, `comment.md` and, for a valid schedule, `schedule.json`, `schedule.txt` and
  `schedule.svg` into `out-dir` (default `canned-schedule-report`, gitignored). `comment.md` is the comment the
  workflow posts, without the links to the uploaded files.
- `mise run schedule:pre-commit`: checks the staged content of every staged schedule, not the working tree, and names
  each problem by its path in the repo.
- `mise run schedule:editor-kit`: writes the editor kit for the catalog's config into `.editor-support`: colours for
  the schedule syntax in nano, VS Code and TextMate editors such as JetBrains IDEs, with the catalog's own states.
  It reads `canned-schedules.args` like every check, so commit the kit and run the task again when the states
  change. `.editor-support/README.md` says how to load it (needs canned-schedules 0.3.8 or later).
- `mise run editor <file>`: opens a schedule in nano with the kit's colours.

None of the tasks talks to GitHub or GitLab. The workflow posts the comment; the tasks only write files.

## The issue comment

The workflow runs the [canned-schedules-companion](https://github.com/iilei/canned-schedules-companion) action. It
keeps one comment per proposal issue, found by its first line `<!-- canned-schedules:issue-preview -->`
and its author (`github-actions[bot]`), and edits it on every change of the issue. It shows the report and, for a
valid schedule, the text form. GitHub doesn't show SVG in comments, so the SVG week goes into a workflow artifact the
comment links to, next to a zip with every file the check wrote. Downloading needs a GitHub login with read access;
the artifacts are kept for 30 days, and the next edit of the issue makes new ones. The workflow needs only
`contents: read` and `issues: write` and never writes to the repository.

## Settings

- **Flags:** `canned-schedules.args` lists arguments for every call, one per line (blank lines and lines starting
  with `#` are skipped). The example allows only GitHub's standard alerts next to the schedule directives, so a typo
  such as `[!SCHEDUEL-STATE]` fails instead of being read as prose. Your own states go here too:

  ```text
  --set-config-at
  states
  --set-config-value
  [{"id": "Nobody", "display-name": "Nobody"}, {"id": "Team-EU", "display-name": "Team EU"}]
  ```

- **Binary:** `CANNED_SCHEDULES` overrides the binary (default `canned-schedules` on `PATH`), and
  `CANNED_SCHEDULES_ARGS` another args file.
- **Version:** bump the release in `mise.toml` deliberately. A new version can reject what an old one accepted, and
  the issue template, the hook and CI should agree on one. The workflow pins the companion action separately, and each
  companion release names the canned-schedules version it contains.

## Committed previews

GitHub only shows an SVG that is committed. To show one, for example in a README, remove its pattern from
`.gitignore`, commit the file, and let CI run `mise run schedule:render` followed by `git diff --exit-code`, so the
committed preview can't drift from its source.
