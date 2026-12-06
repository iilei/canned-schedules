// Runs the generated VS Code extension (vscode/extension.js of a kit) against a stand-in for the vscode API and
// checks which ranges get each state's colour. KIT_DEFAULT and KIT_CUSTOM as in grammar.test.mjs.
import assert from "node:assert/strict";
import Module, { createRequire } from "node:module";
import { join } from "node:path";
import { test } from "node:test";

const require = createRequire(import.meta.url);

function fakeVSCode(lines) {
  const types = [];
  const applied = new Map();
  const editor = {
    document: { languageId: "markdown", lineCount: lines.length, lineAt: (i) => ({ text: lines[i] }) },
    setDecorations: (type, ranges) => applied.set(type, ranges),
  };
  const api = {
    Range: class {
      constructor(l1, c1, l2, c2) {
        Object.assign(this, { l1, c1, l2, c2 });
      }
    },
    window: {
      visibleTextEditors: [editor],
      createTextEditorDecorationType: (opts) => {
        const t = { opts };
        types.push(t);
        return t;
      },
      onDidChangeVisibleTextEditors: () => ({ dispose() {} }),
    },
    workspace: { onDidChangeTextDocument: () => ({ dispose() {} }) },
  };
  return { api, types, applied };
}

// painted runs the kit's extension on the lines and returns, per decoration type, "line:start-end text" strings.
function painted(kit, lines) {
  const fake = fakeVSCode(lines);
  const load = Module._load;
  Module._load = function (request, ...rest) {
    return request === "vscode" ? fake.api : load.call(this, request, ...rest);
  };
  try {
    const path = join(kit, "vscode/extension.js");
    delete require.cache[path];
    require(path).activate({ subscriptions: [] });
  } finally {
    Module._load = load;
  }
  return fake.types.map((t) => ({
    colors: t.opts,
    ranges: (fake.applied.get(t) || []).map((r) => `${r.l1 + 1}:${r.c1}-${r.c2} ${lines[r.l1].slice(r.c1, r.c2)}`),
  }));
}

const doc = [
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
  "```",
  "> [!SCHEDULE-STATE] Medium",
  "```",
  "",
  "> [!NOTE]",
  "> text",
];

test("each state's colour goes behind its blocks' quote markers and its name", () => {
  const [off, minimum, medium, maximum, meta] = painted(process.env.KIT_DEFAULT, doc);
  assert.deepEqual(off.colors.dark, { backgroundColor: "#B9A5FF40" });
  assert.deepEqual(off.ranges, ["6:19-22 off", "6:0-1 >"]);
  assert.deepEqual(minimum.ranges, []);
  assert.deepEqual(medium.ranges, ["8:20-26 Medium", "8:0-1 >", "9:0-1 >"]);
  assert.deepEqual(maximum.ranges, []);
  assert.deepEqual(meta.ranges, ["3:0-1 >", "4:0-1 >"]);
});

test("the states come from the config", () => {
  const types = painted(process.env.KIT_CUSTOM, [
    "> [!SCHEDULE-BASE] Nobody",
    "",
    "> [!SCHEDULE-STATE] Team-EU",
    "> - `06:00` to `14:00` MON-FRI",
    "",
    "> [!SCHEDULE-STATE] Medium",
    "> - `14:00` to `22:00` MON-FRI",
  ]);
  assert.equal(types.length, 4);
  assert.deepEqual(types[0].ranges, ["1:19-25 Nobody", "1:0-1 >"]);
  assert.deepEqual(types[1].ranges, ["3:20-27 Team-EU", "3:0-1 >", "4:0-1 >"]);
  assert.deepEqual(types[2].ranges, []);
});
