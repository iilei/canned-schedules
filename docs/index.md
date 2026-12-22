# Canned Schedules

Weekly schedules that humans and machines agree on.

**[Open the playground](https://iilei.github.io/canned-schedules/playground/)** to write a schedule and see its week
right away; your schedule never leaves your browser.

**[Get the source on GitHub](https://github.com/iilei/canned-schedules)**, with the
[releases](https://github.com/iilei/canned-schedules/releases) and the
[issues](https://github.com/iilei/canned-schedules/issues). It is free to use inside your company; see
[License](license.md).

Teams propose a schedule in a GitHub or GitLab issue, written in plain Markdown. `canned-schedules` checks it, points
at mistakes by line and column, and turns it into canonical JSON: the state in effect at every minute of the week, plus
the moments the state changes, with ready-made cron expressions.

:::{note}
Version 0.x: the CLI, the input syntax, error reports and previews work end to end, and
[releases](https://github.com/iilei/canned-schedules/releases) are signed. The contract may still change before 1.0;
see [Stability](stability.md) for how changes are announced.
:::

## Example

```markdown
# Office Hours

> [!SCHEDULE-META] Weekdays only
> - x-owner: `team-xyz`

> [!SCHEDULE-BASE] Off

> [!SCHEDULE-STATE] Medium
> - `08:00` to `18:00` MON-FRI
```

:::{image} _generated/office-hours-light.svg
:alt: Preview of the Office Hours schedule
:class: only-light
:::

:::{image} _generated/office-hours-dark.svg
:alt: Preview of the Office Hours schedule
:class: only-dark
:::

Read it as: the base state is `Off`, and `Medium` applies on weekdays from 08:00 to 18:00.

Propose a schedule with one of three short issue templates, each showing one idea:

| Template     | Shows                                  | GitHub                                                                                                                  | GitLab                                                                                                                   |
| ------------ | -------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| Office hours | A base state and one range             | [template](https://github.com/iilei/canned-schedules/blob/master/.github/ISSUE_TEMPLATE/canned_schedule_request.md)     | [template](https://github.com/iilei/canned-schedules/blob/master/.gitlab/issue_templates/canned_schedule_request.md)     |
| Night shift  | A range that crosses midnight          | [template](https://github.com/iilei/canned-schedules/blob/master/.github/ISSUE_TEMPLATE/canned_schedule_night_shift.md) | [template](https://github.com/iilei/canned-schedules/blob/master/.gitlab/issue_templates/canned_schedule_night_shift.md) |
| Friday peak  | Two states, where the later range wins | [template](https://github.com/iilei/canned-schedules/blob/master/.github/ISSUE_TEMPLATE/canned_schedule_friday_peak.md) | [template](https://github.com/iilei/canned-schedules/blob/master/.gitlab/issue_templates/canned_schedule_friday_peak.md) |

The bot labels an issue with a valid schedule `Schedule` and takes the label off when the schedule breaks; GitLab creates
the label when it is missing.

## How it fits together

A schedule goes from a sentence in the playground to scheduled actions in the cloud. Every step checks it with the
same flags, and the bot (the [companion](https://github.com/iilei/canned-schedules-companion), running as CI jobs)
does the routine work:

:::{image} diagrams/fits-together-light.svg
:alt: From an optional issue to the playground, the author's own merge request that closes the issue, the merge, publishing and Terraform
:class: only-light
:::

:::{image} diagrams/fits-together-dark.svg
:alt: From an optional issue to the playground, the author's own merge request that closes the issue, the merge, publishing and Terraform
:class: only-dark
:::

1. **Write:** the requester writes the schedule in the catalog's [playground](playground.md), which shows the week
   while they type. The checker runs in the browser, so the schedule never leaves it.
2. **Propose:** **Propose** opens the forge's new-file page with `schedules/<name>.canned-schedule.md` filled in, and
   they open a merge request from their own account, so the forge records who proposed it. The bot reviews it,
   names it after the schedule and records the file's digest. People who start on the forge open an issue instead
   (or use an issue template): the bot answers with the report, the week, and a link into the playground to propose
   from there. The review links the merge request to that issue, which the merge closes.
3. **Approve and merge:** whoever may merge approves in the merge request. The catalog's history is its git history.
4. **Publish:** on the default branch, the bot renders the merged file again and uploads it with its outputs,
   provenance and checksums to Artifactory, S3 or another Git repository. A file that changed after its review is still published, marked
   as not reviewed.
5. **Consume:** a consumer repo fetches the newest publish and checks its digest. The JSON's transitions come with
   ready-made cron expressions, and the state ids map to capacities that stay with the infrastructure (the AWS
   recipes are under [Output](output.md)).
6. **Apply:** Terraform turns each transition into a scheduled action, for example of an Auto Scaling group.

[Self-hosted catalog](self-hosted-catalog.md) sets all of this up step by step; [`examples/consumer`](https://github.com/iilei/canned-schedules/tree/master/examples/consumer)
is a smaller setup without the bot. Docs use the SVG previews or the [Sphinx kit](sphinx.md).

:::{toctree}
:caption: Write and check
:hidden:

playground
syntax
usage
editors
previews
error-reports
examples
:::

:::{toctree}
:caption: Use the output
:hidden:

output
aws
configuration
catalog
sphinx
rendering
library
:::

:::{toctree}
:caption: Run a catalog
:hidden:

self-hosted-catalog
playground-links
stories/shift-swap/README
stories/classroom-capacity/README
stories/nighthawks/README
stories/friday-maintenance/README
:::

:::{toctree}
:caption: Project
:hidden:

stability
license
development
privacy
:::
