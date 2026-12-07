// Runs the generated VS Code extension (vscode/extension.js of a kit) against a stand-in for the vscode API and
// checks which ranges get each state's colour. KIT_DEFAULT and KIT_CUSTOM as in grammar.test.mjs.
import assert from "node:assert/strict";
import Module, { createRequire } from "node:module";
import { join } from "node:path";
import { test } from "node:test";

const require = createRequire(import.meta.url);

function fakeVSCode(lines) {
  const types = [];
  const hovers = [];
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
    languages: {
      registerHoverProvider: (lang, provider) => {
        hovers.push({ lang, provider });
        return { dispose() {} };
      },
    },
    MarkdownString: class {
      constructor(value) {
        this.value = value;
      }
    },
    Hover: class {
      constructor(contents, range) {
        Object.assign(this, { contents, range });
      }
    },
  };
  return { api, types, applied, hovers, document: editor.document };
}

// activated loads the kit's extension against the stand-in and activates it.
function activated(kit, lines) {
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
  return fake;
}

// painted runs the kit's extension on the lines and returns, per decoration type, "line:start-end text" strings.
function painted(kit, lines) {
  const fake = activated(kit, lines);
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

// hoverAt returns the hover's text and the text it covers at line n (0-based), column c, or null.
function hoverAt(fake, lines, n, c) {
  const h = fake.hovers[0].provider.provideHover(fake.document, { line: n, character: c });
  return h && [h.contents.value.split("\n\n")[0], lines[n].slice(h.range.c1, h.range.c2)];
}

test("a hover explains each part the grammar marks, and nothing else", () => {
  const lines = [
    "# Broken",
    "",
    "> [!SCHEDULE-STATE] Medium",
    "> - 06:00 to `22:00` MON",
    "> - `06:00` until `22:00` TUE",
    "> - `6:0` to `24:00` WED",
    "> - `06:00` to `22:00`THU",
    "> - every day",
    "> - `06:00` to `22:00` MON-FRI",
    "",
    "> [!SCHEDULE-STATE] Turbo",
    "",
    "> [!SCHEDULE-META]",
    "> - x-opens: `6:0`",
    "",
    "- 06:00 standup",
  ];
  const fake = activated(process.env.KIT_DEFAULT, lines);
  assert.equal(fake.hovers.length, 1);
  assert.equal(fake.hovers[0].lang, "markdown");
  const at = (n, text) => hoverAt(fake, lines, n, lines[n].indexOf(text));
  assert.deepEqual(at(3, "06:00"), ["Times are code spans: write `` `06:00` ``.", "06:00"]);
  assert.match(at(4, "until")[0], /^Only `to` goes between/);
  assert.equal(at(4, "until")[1], "until");
  assert.match(at(5, "6:0")[0], /^A time is/);
  assert.equal(at(5, "6:0")[1], "`6:0`");
  assert.match(at(5, "24:00")[0], /^There is no 24:00/);
  assert.match(at(6, "THU")[0], /^Put a space/);
  assert.deepEqual(at(7, "every"), ["A STATE block holds only ranges: `` `6:15` to `21:45` MON-FRI ``.", "every day"]);
  assert.match(at(10, "Turbo")[0], /^Not a state of this catalog's config. The states are: Off, Minimum, Medium, Maximum\./);
  // valid parts, META values, prose and the marker itself get no hover
  for (const [n, text] of [[3, "22:00"], [4, "06:00"], [5, "to"], [8, "06:00"], [8, "MON"], [2, "Medium"], [13, "6:0"], [15, "06:00"], [10, "SCHEDULE"]]) {
    assert.equal(at(n, text), null, `line ${n + 1}: ${text}`);
  }
  // the footer and a link to the docs
  const h = fake.hovers[0].provider.provideHover(fake.document, { line: 5, character: lines[5].indexOf("24:00") });
  assert.match(h.contents.value, /canned-schedules` checks the schedule\. \[Syntax\]\(https:\/\/iilei\.github\.io\/canned-schedules\/syntax\.html#midnight\)$/);
});
