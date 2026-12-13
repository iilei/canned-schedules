#!/bin/sh
# sweep.sh <prefix> delete|check: find what a run left behind, by name, since not every resource takes tags. delete
# removes it; check lists it and fails. Names start with cs-live-, so nothing else in the account is touched.
set -eu
prefix=$1 mode=$2
case $prefix in cs-live-*) ;; *) echo "sweep: the prefix must start with cs-live-" >&2; exit 2 ;; esac
aws() { command aws --no-cli-pager --output text "$@"; }
found=0
hit() {
	found=1
	echo "leftover: $1"
}

for group in $(aws scheduler list-schedule-groups --name-prefix "$prefix" --query 'ScheduleGroups[].Name'); do
	hit "schedule group $group"
	[ "$mode" = check ] || aws scheduler delete-schedule-group --name "$group"
done
for bus in $(aws events list-event-buses --name-prefix "$prefix" --query 'EventBuses[].Name'); do
	hit "event bus $bus"
	[ "$mode" = check ] && continue
	for rule in $(aws events list-rules --event-bus-name "$bus" --query 'Rules[].Name'); do
		ids=$(aws events list-targets-by-rule --rule "$rule" --event-bus-name "$bus" --query 'Targets[].Id')
		# shellcheck disable=SC2086 # one argument per target id
		[ -z "$ids" ] || aws events remove-targets --rule "$rule" --event-bus-name "$bus" --ids $ids >/dev/null
		aws events delete-rule --name "$rule" --event-bus-name "$bus"
	done
	aws events delete-event-bus --name "$bus"
done
for destination in $(aws events list-api-destinations --name-prefix "$prefix" --query 'ApiDestinations[].Name'); do
	hit "API destination $destination"
	[ "$mode" = check ] || aws events delete-api-destination --name "$destination"
done
for connection in $(aws events list-connections --name-prefix "$prefix" --query 'Connections[].Name'); do
	hit "connection $connection"
	[ "$mode" = check ] || aws events delete-connection --name "$connection" >/dev/null
done
for api in $(aws apigateway get-rest-apis --query "items[?starts_with(name, '$prefix')].id"); do
	hit "REST API $api"
	[ "$mode" = check ] || aws apigateway delete-rest-api --rest-api-id "$api"
done
for plan in $(aws apigateway get-usage-plans --query "items[?starts_with(name, '$prefix')].id"); do
	hit "usage plan $plan"
	[ "$mode" = check ] || aws apigateway delete-usage-plan --usage-plan-id "$plan"
done
for key in $(aws apigateway get-api-keys --name-query "$prefix" --query 'items[].id'); do
	hit "API key $key"
	[ "$mode" = check ] || aws apigateway delete-api-key --api-key "$key"
done
# shellcheck disable=SC2016 # a JMESPath literal, not a shell expansion
for queue in $(aws sqs list-queues --queue-name-prefix "$prefix" --query 'QueueUrls || `[]`'); do
	hit "queue $queue"
	[ "$mode" = check ] || aws sqs delete-queue --queue-url "$queue"
done
for parameter in $(aws ssm describe-parameters --parameter-filters "Key=Name,Option=BeginsWith,Values=/cs-live/${prefix#cs-live-}" --query 'Parameters[].Name'); do
	hit "parameter $parameter"
	[ "$mode" = check ] || aws ssm delete-parameter --name "$parameter"
done
for role in $(aws iam list-roles --query "Roles[?starts_with(RoleName, '$prefix')].RoleName"); do
	hit "role $role"
	[ "$mode" = check ] && continue
	for policy in $(aws iam list-role-policies --role-name "$role" --query 'PolicyNames'); do
		aws iam delete-role-policy --role-name "$role" --policy-name "$policy"
	done
	aws iam delete-role --role-name "$role"
done

if [ "$found" = 1 ] && [ "$mode" = check ]; then exit 1; fi
exit 0
