# Story: a schedule from the terminal, in stills

This page tells the story of the screen recording "Friday Maintenance" with stills of its key moments, for readers
who can't or would rather not watch a video. Operations needs a schedule of its own: its service runs at `Medium`
around the clock, except a maintenance window from Friday 18:00 until Saturday noon. Nobody opens an issue or a
form. The schedule is a file in the catalog, written in a terminal, checked there and proposed with one push.

Everything shown ran on a local GitLab (Docker) with the companion's GitLab components (v0.3.11), a local Artifactory
and a consumer project that applies the newest published schedule with Terraform against an AWS emulator, as
described in [How to host your own schedule catalog](../../self-hosted-catalog.md). The terminal sits on the left of
the recording, the browser on the right.

![Operations files a schedule of its own, from a terminal](01-operations.png){width="100%"}

## 1. Written in nano

In a clone of the catalog, `mise run editor schedules/friday-maintenance.canned-schedule.md` opens nano with a syntax
file the catalog ships: each block's `>` markers sit on a bar in the state's colour, times, weekdays and `to` stand
out. Any editor will do; this one is the catalog's small extra.

```markdown
# Friday Maintenance

> [!SCHEDULE-META] Around the clock except a Friday night maintenance window
> - x-owner: `ops`

> [!SCHEDULE-BASE] Medium

> [!SCHEDULE-STATE] Off
> - `18:00` to `12:00` FRI
```

The range crosses midnight: it starts on Friday at 18:00 and runs into Saturday until noon, eighteen hours.

![The schedule in nano, with the catalog's colours](02-written-in-nano.png){width="100%"}

mise pins the catalog's tools (`canned-schedules` 0.3.7 among them) and ships its tasks. It is recommended, not
required: `canned-schedules` is a single binary, and the tasks' script, `scripts/canned-schedule`, runs without mise
as well.

## 2. Checked before the commit

`mise run schedule:render schedules/friday-maintenance.canned-schedule.md` checks the file with the catalog's own
flags (`canned-schedules.args`, the same file the pipelines read) and prints the text form: the week as text, then
the schedule in canonical form. No errors; Friday evening and Saturday morning are `Off`, everything else `Medium`.

![The check: the week as text](03-checked-before-the-commit.png){width="100%"}

The check also writes the JSON, the picture and the text form next to the file. The catalog's `.gitignore` leaves
them out, so `git status` shows one new file.

## 3. One push

Operations commits only the source, on a branch of its own, and pushes with two GitLab push options:

```sh
git push -o merge_request.create -o merge_request.merge_when_pipeline_succeeds origin friday-maintenance
```

The push opens a merge request and asks GitLab to merge it once the pipeline passes.

![Commit and push in the terminal](04-one-push.png){width="100%"}

## 4. Reviewed, then merged by GitLab

The merge request's pipeline runs the companion's review: it checks the file again, posts the week and records the
file's digest. The pipeline passes, and GitLab merges on its own.

![The merged merge request with the review note](05-the-review.png){width="100%"}

## 5. Published as reviewed

On the default branch, the publish job renders the merged file again and uploads it. Its log names the merge request
the file came from and says that the review vouches for it: "published as reviewed".

![The publish job's log](06-published-as-reviewed.png){width="100%"}

In Artifactory, where this catalog keeps its build artifacts, the schedule lies as Markdown, JSON, picture and text,
with its provenance file, in a folder named after the merge request and the file's digest.

![The canonical JSON in Artifactory](07-artifactory.png){width="100%"}

## 6. Read in the terminal

Any tool can read the published JSON. Back in the terminal, the JFrog CLI (pinned in the catalog's `mise.toml`, like
jq) fetches it, and jq shows its transitions, then the same transitions named and scheduled the way the consumer's
Terraform uses them:

```sh
json=$(mise exec -- jf rt curl -s /example-repo-local/schedule-catalog/friday-maintenance/27-7fdfd7e78084/friday-maintenance.canned-schedule.json)
echo "$json" | mise exec -- jq -c '.transitions[]'
echo "$json" | mise exec -- jq -r '.transitions[] | "\(.time | sub(":"; ""))-\(.days | join("_"))-\(.state)  cron(\(.cron.aws))"'
```

```text
1800-FRI-Off  cron(0 18 ? * FRI *)
1200-SAT-Medium  cron(0 12 ? * SAT *)
```

The JSON is a build artifact, and Artifactory is only this catalog's choice: the publish step hands its files to a
script of the team's, so the same JSON can go to S3, GitLab CI artifacts, a commit in another repository or a config
store.

![The JSON read with jf and jq](08-jf-and-jq.png){width="100%"}

## 7. Applied by Terraform

The consumer project fetches the newest publish, checks its digest, and Terraform replaces the scheduled actions of
the schedule before it (Office Hours) with this one's: `1800-FRI-Off` and `1200-SAT-Medium`, each with the cron
expression from the JSON as it stands. Nobody touched the infrastructure by hand.

![The consumer's plan: the two scheduled actions](09-terraform-plan.png){width="100%"}

## What happened

A file, a check, a push. No issue and no form, and every step checked the same file: the terminal, the review and
the publish job, with the same rules.

![A file, a check, a push](10-a-file-a-check-a-push.png){width="100%"}
