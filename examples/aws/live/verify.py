"""Watch a live run: the parameter and the recorded REST calls at every shift start.

Standard library only; AWS is reached through the AWS CLI with the caller's profile.
"""

import argparse
import json
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

WAIT_AFTER = 180  # seconds after a shift start before it counts as missed


def aws(*args):
    out = subprocess.run(["aws", "--no-cli-pager", "--output", "json", *args], check=True, capture_output=True, text=True)
    return json.loads(out.stdout) if out.stdout.strip() else None


def current(parameter):
    value = aws("ssm", "get-parameter", "--name", parameter)["Parameter"]["Value"]
    return json.loads(value)["on_call_current"]["id"]


RECEIVED = []


def calls(queue, since_ms):
    """Every call recorded so far: the queue is drained into RECEIVED, so each message counts once."""
    while True:
        page = aws("sqs", "receive-message", "--queue-url", queue, "--max-number-of-messages", "10",
                   "--wait-time-seconds", "1", "--message-attribute-names", "All") or {}
        messages = page.get("Messages", [])
        if not messages:
            break
        for message in messages:
            attributes = message.get("MessageAttributes", {})
            RECEIVED.append({
                "method": attributes["method"]["StringValue"],
                "path": urllib.parse.unquote(attributes["path"]["StringValue"]),
                "received_ms": int(attributes["received_ms"]["StringValue"]),
                "body": json.loads(message["Body"]),
            })
            aws("sqs", "delete-message", "--queue-url", queue, "--receipt-handle", message["ReceiptHandle"])
    return sorted((call for call in RECEIVED if call["received_ms"] >= since_ms), key=lambda call: call["received_ms"])


def fail(message):
    print(f"FAIL: {message}", file=sys.stderr)
    sys.exit(1)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--parameter", required=True)
    parser.add_argument("--queue", required=True)
    parser.add_argument("--url", required=True)
    parser.add_argument("--contacts", required=True)
    parser.add_argument("--start-ms", type=int, required=True, help="when the run began; calls before it don't count")
    parser.add_argument("--initial", required=True, help="who is on call before the first shift start")
    parser.add_argument("shifts", nargs="+", help="<epoch seconds>=<state id>, in order")
    args = parser.parse_args()
    contacts = json.load(open(args.contacts, encoding="utf-8"))
    shifts = [(int(at), who) for at, who in (shift.split("=", 1) for shift in args.shifts)]

    request = urllib.request.Request(args.url, data=b"{}", method="PUT", headers={"content-type": "application/json"})
    try:
        urllib.request.urlopen(request, timeout=10)
        fail("the recorder accepted a call without the key")
    except urllib.error.HTTPError as error:
        if error.code != 403:
            fail(f"the recorder answered {error.code} to a call without the key, not 403")
    print("ok: the recorder refuses a call without the key")

    if current(args.parameter) != args.initial:
        fail(f"before the first shift the parameter names {current(args.parameter)}, not {args.initial}")
    if calls(args.queue, args.start_ms):
        fail("the recorder got calls before the first shift start")
    print(f"ok: before the first shift, {args.initial} is on call and no call has arrived")

    for number, (at, who) in enumerate(shifts):
        stamp = time.strftime("%H:%M", time.gmtime(at))
        print(f"waiting for {stamp} UTC, when {who} takes over …", flush=True)
        while time.time() < at:
            time.sleep(min(15, max(1, at - time.time())))
        while True:
            seen = current(args.parameter)
            arrived = [call for call in calls(args.queue, at * 1000 - 60_000) if call["body"]["on_call"] == who]
            if seen == who and arrived:
                break
            if time.time() > at + WAIT_AFTER:
                fail(f"{stamp}: after {WAIT_AFTER} s the parameter names {seen} and {len(arrived)} call(s) for {who} arrived")
            time.sleep(5)
        call = arrived[0]
        late = call["received_ms"] / 1000 - at
        if len(arrived) != 1:
            fail(f"{stamp}: {len(arrived)} calls for {who}, not one")
        if (call["method"], call["path"]) != ("PUT", "/redirect"):
            fail(f"{stamp}: the call was {call['method']} {call['path']}, not PUT /redirect")
        if call["body"]["number"] != contacts[who]:
            fail(f"{stamp}: the call asked for {call['body']['number']}, not {who}'s {contacts[who]}")
        if late < 0:
            fail(f"{stamp}: the call came {-late:.1f} s before the shift start")
        print(f"ok: {stamp} UTC: the parameter names {who}; PUT /redirect to {call['body']['number']} arrived "
              f"{late:.1f} s after the shift start")
        if number == len(shifts) - 1:
            break

    everything = calls(args.queue, args.start_ms)
    if len(everything) != len(shifts):
        fail(f"{len(everything)} calls arrived in all, not {len(shifts)}")
    print(f"ok: exactly {len(shifts)} calls arrived, one per shift start")


if __name__ == "__main__":
    main()
