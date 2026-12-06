// The playground editor's state bars (editor/src/bars.js) with the checker's directive pattern, which MARKER holds:
// the same pattern the editor kit's VS Code extension uses (editorkit.MarkerJS).
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { bars } from "../src/bars.js";

const marker = JSON.parse(
  /const KIT = (\{[\s\S]*?\n\});/.exec(readFileSync(join(process.env.KIT_DEFAULT, "vscode/extension.js"), "utf8"))[1],
).marker;

const show = (lines, ids) => bars(lines, ids, marker).map((b) => `${b.line + 1}:${b.from}-${b.to} ${b.cls}`);

test("bars follow the config's states, like the VS Code extension", () => {
  const lines = [
    "# Office Hours",
    "",
    "> [!SCHEDULE-META] Weekdays only",
    "> - x-owner: `team`",
    "",
    "> [!schedule-base] off  ",
    "",
    "> [!SCHEDULE-STATE] Medium",
    "> - `06:00` to `22:00` MON-FRI",
    "",
    "> [!SCHEDULE-STATE] Turbo",
    "> - `06:00` to `07:00` MON",
    "",
    "~~~",
    "> [!SCHEDULE-STATE] Medium",
    "~~~",
    "",
    "> [!NOTE]",
    "> text",
  ];
  assert.deepEqual(show(lines, ["Off", "Minimum", "Medium", "Maximum"]), [
    "3:0-1 cs-bar cs-bar-meta",
    "4:0-1 cs-bar cs-bar-meta",
    "6:0-1 cs-bar state-0",
    "6:19-22 cs-bar cs-bar-name state-0",
    "8:0-1 cs-bar state-2",
    "8:20-26 cs-bar cs-bar-name state-2",
    "9:0-1 cs-bar state-2",
  ]);
  // Custom states: Medium is no state any more, Team-EU is the second one.
  assert.deepEqual(show(["> [!SCHEDULE-STATE] Team-EU", "> - x", "", "> [!SCHEDULE-STATE] Medium"], ["Nobody", "Team-EU"]), [
    "1:0-1 cs-bar state-1",
    "1:20-27 cs-bar cs-bar-name state-1",
    "2:0-1 cs-bar state-1",
  ]);
  assert.deepEqual(bars(["> [!SCHEDULE-STATE] Medium"], ["Medium"], ""), []);
});
