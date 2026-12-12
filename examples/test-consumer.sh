#!/bin/sh
# Tests examples/consumer: its mise tasks in a throwaway git repo, with the binary built from this checkout instead of
# the release named in its mise.toml. Run through mise run example:test.
set -eu

root=$(pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

go build -o "$work/canned-schedules" ./cmd/canned-schedules
cp -R examples/consumer "$work/repo"
cd "$work/repo"

export CANNED_SCHEDULES="$work/canned-schedules"
export MISE_TRUSTED_CONFIG_PATHS="$work/repo"
export MISE_DISABLE_TOOLS=github:iilei/canned-schedules
export NO_COLOR=1

git init -q
git config user.email test@example.com
git config user.name test
git config commit.gpgsign false
git add -A
git commit -qm "the example as copied"

fail() {
	echo "FAIL: $*" >&2
	exit 1
}
run() { mise run -q "$@"; }
schedules=schedules/office-hours.canned-schedule

cmp -s "$root/.gitlab/issue_templates/canned_schedule_request.md" "$schedules.md" ||
	fail "the example schedule must be the GitLab issue template"
for template in "$root"/.github/ISSUE_TEMPLATE/canned_schedule_*.md; do
	cmp -s ".github/ISSUE_TEMPLATE/${template##*/}" "$template" ||
		fail "the example's issue template ${template##*/} must be the repo's"
done

# render: three outputs, gitignored, and the text form on stdout.
run schedule:render >"$work/stdout"
for ext in json svg txt; do [ -f "$schedules.$ext" ] || fail "render wrote no .$ext"; done
grep -q '^~~~text$' "$work/stdout" || fail "render must print the text form"
cmp -s "$work/stdout" "$schedules.txt" || fail "printed and written text forms differ"
grep -q '<metadata>' "$schedules.svg" || fail "the SVG must embed the source"
[ -z "$(git status --porcelain -- schedules/*.json schedules/*.svg schedules/*.txt)" ] ||
	fail ".gitignore must cover the outputs"

# A source that fails loses its outputs; outputs without a source go; a tracked output is never deleted.
sed 's/^# Office Hours/# Bad Name!/' "$schedules.md" >schedules/broken.canned-schedule.md
cp "$schedules.json" schedules/broken.canned-schedule.json
if run schedule:render 2>"$work/stderr" >/dev/null; then fail "render must fail for a broken source"; fi
grep -q 'invalid-name' "$work/stderr" || fail "render must report the error"
[ ! -f schedules/broken.canned-schedule.json ] || fail "the failed source's output must go"
rm schedules/broken.canned-schedule.md
touch schedules/gone.canned-schedule.svg schedules/kept.canned-schedule.svg
git add -f schedules/kept.canned-schedule.svg
run schedule:render >/dev/null 2>&1
[ ! -f schedules/gone.canned-schedule.svg ] || fail "an output without a source must go"
[ -f schedules/kept.canned-schedule.svg ] || fail "a tracked output must stay"
git rm -q --cached schedules/kept.canned-schedule.svg
rm schedules/kept.canned-schedule.svg

# check: a valid request (an issue body with CRLF line endings) and one with a namespace typo.
sed 's/$/\r/' "$schedules.md" >"$work/body.md"
run schedule:check "$work/body.md" "$work/ok" || fail "check must pass the issue template"
head -n 1 "$work/ok/comment.md" | grep -q '^<!-- canned-schedules:issue-preview -->$' ||
	fail "the comment must start with its marker"
grep -q '^~~~~~~~~text$' "$work/ok/comment.md" || fail "the comment must carry the fenced text form"
for f in report.json schedule.json schedule.txt schedule.svg; do
	[ -f "$work/ok/$f" ] || fail "check must write $f for a valid request"
done
{
	cat "$schedules.md"
	printf '\n> [!SCHEDUEL-STATE] Medium\n'
} >"$work/typo.md"
if run schedule:check "$work/typo.md" "$work/bad" 2>/dev/null; then fail "check must fail a namespace typo"; fi
grep -q 'disallowed-alert' "$work/bad/comment.md" || fail "the args file must make alerts strict"
[ ! -f "$work/bad/schedule.txt" ] && [ ! -f "$work/bad/schedule.svg" ] || fail "an invalid request has no previews"
[ -f "$work/bad/report.json" ] || fail "an invalid request still gets its report"

# pre-commit: the staged content counts, not the working tree; paths with spaces keep their repo path.
mkdir -p "schedules/team a"
sed 's/^# Office Hours/# Bad Name!/' "$schedules.md" >"schedules/team a/on call.canned-schedule.md"
git add -A
cp "$schedules.md" "schedules/team a/on call.canned-schedule.md"
if run schedule:pre-commit 2>"$work/stderr"; then fail "pre-commit must check the staged content"; fi
grep -q '^schedules/team a/on call.canned-schedule.md:1:3: error\[invalid-name\]' "$work/stderr" ||
	fail "pre-commit must name the repo path: $(cat "$work/stderr")"
git add -A
run schedule:pre-commit || fail "pre-commit must pass once the fix is staged"
# watch: redraws on every save, writes the outputs while the file is valid and keeps them while it is broken.
waitfor() { # waitfor <what> <condition...>: up to 10 seconds
	what=$1
	shift
	i=0
	until "$@"; do
		i=$((i + 1))
		[ "$i" -lt 50 ] || fail "watch: $what"
		sleep 0.2
	done
}
rm -f "$schedules.json" "$schedules.svg" "$schedules.txt"
cp "$schedules.md" "$work/schedule.md"
run schedule:watch "$schedules.md" >"$work/watch" 2>&1 &
watcher=$!
waitfor "no outputs for a valid file" test -f "$schedules.json" -a -f "$schedules.svg" -a -f "$schedules.txt"
grep -q '^MON ' "$work/watch" || fail "watch must print the week"
sed 's/MON-FRI/MON-FRI,SAAT/' "$work/schedule.md" >"$schedules.md"
waitfor "no diagnostics for the broken file" grep -q 'invalid-weekday' "$work/watch"
grep -q 'outputs from .* kept' "$work/watch" || fail "watch must say the outputs are the last valid ones"
test -f "$schedules.json" || fail "watch must keep the last valid outputs while the file is broken"
rm "$schedules.json"
cp "$work/schedule.md" "$schedules.md"
waitfor "no outputs after the fix" test -f "$schedules.json"
# Ctrl+C reaches the whole process group in a terminal; here, end the tree from the bottom up.
pids=
killtree() {
	for child in $(pgrep -P "$1"); do killtree "$child"; done
	pids="$pids $1"
	kill "$1" 2>/dev/null || :
}
gone() {
	for pid in $pids; do if kill -0 "$pid" 2>/dev/null; then return 1; fi; done
}
killtree "$watcher"
pids=${pids% "$watcher"} # this shell reaps that one itself, with wait
waitfor "still running after the task ended" gone
wait "$watcher" 2>/dev/null || :
cmp -s "$work/schedule.md" "$schedules.md" || fail "watch must leave the source as it was"

mise generate git-pre-commit --write --task schedule:pre-commit >/dev/null
git commit -qm "valid" || fail "the hook must let a valid commit through"

# editor-kit: the kit for the catalog's config, built with the args file like every check.
printf '%s\n' --set-config-at states --set-config-value '[{"id":"Nobody","display-name":"Nobody"},{"id":"Team-EU","display-name":"Team EU"}]' >>canned-schedules.args
run schedule:editor-kit >/dev/null || fail "schedule:editor-kit failed"
for f in README.md VERSION canned-schedules.vsix nano/canned-schedule.nanorc vscode/extension.js \
	textmate/syntaxes/canned-schedule.tmLanguage.json; do
	[ -s ".editor-support/$f" ] || fail "the editor kit lacks $f"
done
grep -q 'Team-EU' .editor-support/nano/canned-schedule.nanorc || fail "the kit must use the args file's states"
if grep -q 'Medium' .editor-support/nano/canned-schedule.nanorc; then fail "the args file's states replace the built-in ones"; fi
git checkout -q canned-schedules.args

echo "examples/consumer: all checks passed"
