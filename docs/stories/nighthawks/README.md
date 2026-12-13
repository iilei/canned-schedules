# Story: from a sentence to running capacity, in stills

:::{note}
Recorded before companion v0.4.0, which replaced the approval label and the merge request the bot opened:
the author now opens the merge request from their own account, from the link in the issue's comment, and the
review links it to the issue, which the merge closes.
:::

This page tells the story of the screen recording "Nighthawks" with stills of its key moments, for readers who can't
or would rather not watch a video. One capacity schedule goes the whole way: written as text, proposed in an issue,
approved with a label, merged into the catalog, published to Artifactory and applied by Terraform. Four people take
part, each in a window of their own.

Everything shown ran on a local GitLab (Docker) with the companion's GitLab components (v0.3.10), its playground on
GitLab Pages, a local Artifactory and a consumer project that applies the schedule with Terraform against an AWS
emulator, as described in [How to host your own schedule catalog](../../self-hosted-catalog.md).

## The cast

- **Robin, the requester,** writes the schedule "Nighthawks" as Markdown and opens an issue.
- **Alex, the approver,** approves it with one label.
- **Mira, the maintainer,** merges the merge request the bot prepared.
- **Operations** gets the published files, and Terraform applies them.

![The cast: one schedule, four people](01-one-schedule-four-people.png){width="100%"}

## 1. Robin writes the schedule in the playground

Robin needs more capacity in the evenings. The catalog's playground shows the schedule as Markdown on the left and
the week it means on the right, live: `Medium` as the base, `Maximum` from `16:00` to `00:00` Monday to Thursday and
from `15:00` to `03:00` Friday to Sunday. The catalog's options are locked by the link, so only the Markdown is
Robin's, and the status line says "Valid: ready to propose".

![The Nighthawks schedule in the playground, with its week](02-playground.png){width="100%"}

Below the week, the same schedule in four more views: **Rendered** (a Sphinx page with custom admonitions, or the
schedule as a GitHub issue shows it), **Diagnostics** (every problem with its line, column and an example; here there
are none), **JSON** (the machine-readable result, with transitions and ready-made cron expressions) and **ASCII** (the
week as plain text, for terminals, chat and code review).

With the cursor on line 9 (`` `16:00` to `00:00` MON-THU ``), the playground marks what that line produces: its
stripes in the week, its row in the transition table, and in the JSON tab the transition at `16:00` on MON to THU
with both cron forms, `0 16 * * 1-4` (POSIX) and `0 16 ? * MON-THU *` (AWS).

![The JSON tab, with the transition that line 9 causes highlighted](03-json-tab.png){width="100%"}

## 2. Robin proposes it as an issue

The schedule is the text itself; there is nothing else to fill in. Robin copies it into a new issue, the way anyone
can propose a schedule. Any issue with a `[!SCHEDULE-…]` block is checked by the bot.

![The issue with the schedule as its description](04-the-issue.png){width="100%"}

A pipeline checks the text with the catalog's own rules and answers on the issue: no errors, no warnings, and the
week as text (and as a picture, in light and dark mode, among the files). It sets the `Schedule` label, which means
"holds a valid schedule".

![The bot's note on the issue, with the week as text](05-the-bots-note.png){width="100%"}

## 3. Alex approves with a label

Alex reads the preview and adds the label `Schedule approved`. Setting labels takes the Reporter role on GitLab, so
that right is the approval.

![Approve with a label](06-approve-with-a-label.png){width="100%"}

## 4. The bot opens a merge request, and Mira merges

The bot turns the approved issue into a merge request that adds `schedules/nighthawks.canned-schedule.md` to the
catalog and closes the issue on merge. Its review checks the file again, shows the week and records the file's
digest.

![The review note on the merge request, with the week](07-review-in-the-merge-request.png){width="100%"}

Mira merges. The review vouches for exactly this file.

![The merge request, ready to merge](08-ready-to-merge.png){width="100%"}

That is all the catalog needs: its `.gitlab-ci.yml` holds five includes of the companion, pinned by tag and hash.

![The catalog's pipeline file](09-the-catalogs-pipeline.png){width="100%"}

## 5. Operations: published, then applied

On the default branch, the publish job renders the merged file again and uploads it with its checksums and
provenance. Its log names the merge request the file came from and whether the review vouches for it.

![The publish job's log](10-publish-job.png){width="100%"}

In Artifactory, the schedule lies as Markdown, JSON, picture and text, with its provenance file, in a folder named
after the merge request and the file's digest. The JSON holds the transitions with ready-made cron expressions.

![The published files in Artifactory](11-artifactory.png){width="100%"}

The consumer project fetches the newest publish, checks its digest, and Terraform turns the transitions into
scheduled scaling actions.

![The consumer's apply job: Terraform creates the scheduled actions](12-terraform-apply.png){width="100%"}

## What happened

The line Robin wrote, `16:00` to `00:00` MON-THU in the `Maximum` block, became a transition in the JSON with the
cron expression `0 16 ? * MON-THU *`, and Terraform turned it into a scheduled scaling action (here 4 to 12 tasks).
At midnight a second action switches back to `Medium`. Nobody edited YAML, and every step checked the same file.

![From text to Terraform: Markdown, JSON, scheduled action](13-from-text-to-terraform.png){width="100%"}

## One more thing: a mistake

In a second issue, Robin writes midnight as `24:00`, as many would. The bot points at it with line and column and
explains: there is no `24:00`; a range that runs until midnight ends at `00:00`, since the end of a range is
exclusive. The note carries an example to copy.

![The bot's note on the 24:00 mistake](14-midnight-mistake.png){width="100%"}

Robin fixes the issue, and the same note comes back: no errors, and the week.

![The note after the fix: valid again](15-valid-again.png){width="100%"}

Plain text in, running capacity out.
