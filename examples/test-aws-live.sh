#!/bin/sh
# Test the on-call recipe against real AWS, billed to the account: mise run aws:live.
#
# A throwaway rota, rendered by this checkout, hands over three times a few minutes from now. Each shift start must
# update the SSM parameter and call a REST API (a recording stand-in) with the new person's number. Everything is named
# and tagged with the run's id and destroyed at the end; a sweep by name removes what an earlier run left and checks
# that nothing of this one remains.
#
# Opt in with ALLOW_CANNED_SCHEDULES_AWS_TEST=true, name the profile in AWS_PROFILE and the account it must reach in
# CANNED_SCHEDULES_AWS_TEST_ACCOUNT. The profile needs examples/aws/live/policy.json (with the account id filled in).
set -eu
cd "$(dirname "$0")/.."

fail() {
	echo "FAIL: $*" >&2
	exit 1
}
[ "${ALLOW_CANNED_SCHEDULES_AWS_TEST:-}" = true ] || fail "this test creates billable resources; set ALLOW_CANNED_SCHEDULES_AWS_TEST=true"
[ -n "${AWS_PROFILE:-}" ] || fail "set AWS_PROFILE to a sandbox profile"
[ -n "${CANNED_SCHEDULES_AWS_TEST_ACCOUNT:-}" ] || fail "set CANNED_SCHEDULES_AWS_TEST_ACCOUNT to the sandbox account's id"
# The profile decides, never keys or another region from the environment.
unset AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_DEFAULT_REGION AWS_ENDPOINT_URL
export AWS_REGION=eu-central-1 TF_VAR_region=eu-central-1 TF_IN_AUTOMATION=1
# Weekday names in English, whatever the caller's locale.
export LC_ALL=C

account=$(aws sts get-caller-identity --query Account --output text) || fail "the profile's credentials don't work"
[ "$account" = "$CANNED_SCHEDULES_AWS_TEST_ACCOUNT" ] || fail "the profile reaches another account than CANNED_SCHEDULES_AWS_TEST_ACCOUNT"

live=examples/aws/live
echo "removing what earlier runs left behind …"
sh "$live/sweep.sh" cs-live- delete

# Three shift starts on today's weekday (UTC), the first a few minutes out, so the deployment is ready before it.
lead=${CANNED_SCHEDULES_AWS_TEST_LEAD:-7} gap=3
now=$(date -u +%s)
first=$(((now / 60 + lead) * 60))
day=$(date -u -d "@$first" +%a | tr '[:lower:]' '[:upper:]')
[ "$(date -u -d "@$((first + 2 * gap * 60))" +%a | tr '[:lower:]' '[:upper:]')" = "$day" ] ||
	fail "too close to midnight UTC; try again after 00:00"
hm() { date -u -d "@$1" +%H:%M; }
t1=$first t2=$((first + gap * 60)) t3=$((first + 2 * gap * 60))

id="cs-live-$(date -u +%m%d%H%M)-$(od -An -N2 -tx2 /dev/urandom | tr -d ' ')"
work=$(mktemp -d)
tf="$work/tf"
mkdir "$tf"
export TF_VAR_test_id="$id" TF_VAR_schedule_group="$id" TF_VAR_parameter_name="/cs-live/${id#cs-live-}/on-call"
TF_VAR_redirect_api_key=$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')
export TF_VAR_redirect_api_key

teardown() {
	rc=$?
	trap - EXIT INT TERM
	echo "tearing down $id …"
	terraform -chdir="$tf" destroy -auto-approve -no-color >"$work/destroy.log" 2>&1 ||
		{ echo "terraform destroy failed; sweeping by name: $(tail -n 8 "$work/destroy.log")" >&2; rc=1; }
	sh "$live/sweep.sh" "$id" delete >/dev/null 2>&1 || true
	if sh "$live/sweep.sh" "$id" check; then echo "ok: nothing of $id remains"; else
		echo "FAIL: resources of $id remain (listed above)" >&2
		rc=1
	fi
	rm -rf "$work"
	exit "$rc"
}
trap teardown EXIT
trap 'exit 130' INT TERM

go build -o "$work/canned-schedules" ./cmd/canned-schedules
cat >"$work/rota.canned-schedule.md" <<MD
# Live on-call test

> [!SCHEDULE-BASE] Corwin

> [!SCHEDULE-STATE] Aldric
> - \`$(hm "$t1")\` to \`$(hm "$t2")\` $day

> [!SCHEDULE-STATE] Brynja
> - \`$(hm "$t2")\` to \`$(hm "$t3")\` $day
MD
"$work/canned-schedules" --set-config-at states --set-config-value \
	'[{"id":"Aldric","display-name":"Aldric"},{"id":"Brynja","display-name":"Brynja"},{"id":"Corwin","display-name":"Corwin"}]' \
	--json-output-file "$tf/on-call.canned-schedule.json" "$work/rota.canned-schedule.md" >/dev/null

cp examples/aws/on-call/main.tf "$live/redirect.tf" "$live/recorder.tf" "$live/live.tf" "$live/provider_override.tf" \
	"$live/contacts.json" "$tf/"

echo "deploying $id: shift starts at $(hm "$t1"), $(hm "$t2") and $(hm "$t3") UTC on $day …"
start_ms=$(($(date -u +%s) * 1000))
terraform -chdir="$tf" init -no-color >"$work/init.log" 2>&1 || fail "terraform init: $(tail -n 8 "$work/init.log")"
terraform -chdir="$tf" apply -auto-approve -no-color >"$work/apply.log" 2>&1 || fail "terraform apply: $(tail -n 20 "$work/apply.log")"
[ "$(date -u +%s)" -lt "$t1" ] || fail "the deployment took until after the first shift start; raise CANNED_SCHEDULES_AWS_TEST_LEAD"
echo "ok: deployed $(grep -c '^aws_.*: Creation complete' "$work/apply.log") resources"

rc=0
terraform -chdir="$tf" plan -detailed-exitcode -no-color >"$work/plan.log" 2>&1 || rc=$?
[ "$rc" -eq 0 ] || fail "a second plan isn't clean: $(tail -n 20 "$work/plan.log")"
echo "ok: a second plan shows no changes"

python3 -I "$live/verify.py" --parameter "$TF_VAR_parameter_name" \
	--queue "$(terraform -chdir="$tf" output -raw recorder_queue)" \
	--url "$(terraform -chdir="$tf" output -raw recorder_url)" --contacts "$live/contacts.json" --start-ms "$start_ms" \
	--initial Corwin "$t1=Aldric" "$t2=Brynja" "$t3=Corwin"
echo "aws:live: all checks passed"
