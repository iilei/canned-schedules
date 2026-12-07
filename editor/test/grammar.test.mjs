// Tokenizes schedules with the generated TextMate grammars, as VS Code does (vscode-textmate and vscode-oniguruma),
// on top of VS Code's Markdown grammar. Run by `mise run editor:test`, which generates the two kits first:
//   KIT_DEFAULT  the kit of the built-in config
//   KIT_CUSTOM   the kit of an on-call config (states Nobody, Team-EU, Team-US)
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";
import { test } from "node:test";
import oniguruma from "vscode-oniguruma";
import textmate from "vscode-textmate";

const require = createRequire(import.meta.url);
const here = new URL(".", import.meta.url).pathname;

await oniguruma.loadWASM(readFileSync(require.resolve("vscode-oniguruma/release/onig.wasm")).buffer);

const onigLib = Promise.resolve({
  createOnigScanner: (p) => new oniguruma.OnigScanner(p),
  createOnigString: (s) => new oniguruma.OnigString(s),
});

const markdown = join(here, "markdown.tmLanguage.json");
const injection = (kit) => join(kit, "vscode/syntaxes/canned-schedule.injection.tmLanguage.json");
const full = (kit) => join(kit, "textmate/syntaxes/canned-schedule.tmLanguage.json");

function registry(kit) {
  const paths = {
    "text.html.markdown": markdown,
    "markdown.canned-schedule.injection": injection(kit),
    "text.html.markdown.canned-schedule": full(kit),
  };
  return new textmate.Registry({
    onigLib,
    loadGrammar: async (scope) =>
      paths[scope] ? textmate.parseRawGrammar(readFileSync(paths[scope], "utf8"), paths[scope]) : null,
    getInjections: (scope) => (scope === "text.html.markdown" ? ["markdown.canned-schedule.injection"] : undefined),
  });
}

// tokens returns, per line, [text, scopes joined by spaces] for every token.
async function tokens(kit, root, src) {
  const grammar = await registry(kit).loadGrammar(root);
  let stack = textmate.INITIAL;
  return src.split("\n").map((line) => {
    const r = grammar.tokenizeLine(line, stack);
    stack = r.ruleStack;
    return r.tokens.map((t) => [line.slice(t.startIndex, t.endIndex), t.scopes.join(" ")]);
  });
}

// scopeOf finds the last token with the text on line n (0-based), so "-" in MON-FRI isn't the list's dash.
const scopeOf = (lines, n, text) => {
  const t = lines[n].findLast(([s]) => s === text);
  assert.ok(t, `line ${n + 1}: no token ${JSON.stringify(text)} in ${JSON.stringify(lines[n].map(([s]) => s))}`);
  return t[1];
};

const has = (lines, n, text, scope) => assert.match(scopeOf(lines, n, text), new RegExp(`(^| )${scope.replaceAll(".", "\\.")}( |$)`));
const lacks = (lines, n, scope) => {
  for (const [s, sc] of lines[n]) {
    // the full grammar's root scope names the grammar; only the scopes under it count
    assert.ok(!sc.split(" ").slice(1).join(" ").includes(scope), `line ${n + 1}: ${JSON.stringify(s)} has ${scope}: ${sc}`);
  }
};

const office = `# Office Hours

> [!SCHEDULE-META] Weekdays only
> - schema-version: \`2026-11-18\`
> - x-owner: \`team-xyz\`

> [!schedule-base] off

> [!SCHEDULE-STATE] Medium
> - \`8:00\` to \`18:00\` MON-FRI
> - \`22:00\` to \`24:00\` SAT, SUN

> [!SCHEDULE-STATE] Turbo
> - \`06:00\` to \`07:00\` MON

> [!NOTE]
> [!SCHEDUEL-STATE] Medium is prose

> [!SCHEDUEL-STATE] Medium

\`\`\`markdown
> [!SCHEDULE-STATE] Medium
\`\`\`

## Why
Text with MON and \`06:00\`.`;

for (const [name, root] of [
  ["injection into Markdown (VS Code)", "text.html.markdown"],
  ["full grammar (TextMate bundle)", "text.html.markdown.canned-schedule"],
]) {
  test(`${name}: directives, states, META and ranges`, async () => {
    const l = await tokens(process.env.KIT_DEFAULT, root, office);
    has(l, 0, "Office Hours", "entity.name.section.markdown");
    has(l, 2, "[!", "punctuation.definition.admonition.begin.canned-schedule");
    has(l, 2, "SCHEDULE", "entity.name.namespace.schedule.canned-schedule");
    has(l, 2, "META", "entity.name.type.directive.canned-schedule");
    has(l, 2, "Weekdays only", "string.unquoted.summary.canned-schedule");
    has(l, 3, "schema-version", "variable.other.attribute.canned-schedule");
    has(l, 4, "x-owner", "variable.other.attribute.canned-schedule");
    has(l, 4, "team-xyz", "markup.inline.raw.string.markdown");
    // directive markers and state names are case-insensitive
    has(l, 6, "base", "entity.name.type.directive.canned-schedule");
    has(l, 6, "off", "constant.language.state.state-0.canned-schedule");
    has(l, 8, "Medium", "constant.language.state.state-2.canned-schedule");
    has(l, 9, "8:00", "constant.other.time.canned-schedule");
    has(l, 9, "to", "keyword.operator.range.canned-schedule");
    has(l, 9, "MON", "constant.other.weekday.canned-schedule");
    has(l, 9, "FRI", "constant.other.weekday.canned-schedule");
    has(l, 9, "-", "punctuation.separator.weekday.canned-schedule");
    has(l, 9, "8:00", "meta.time-range.canned-schedule");
    has(l, 10, "24:00", "invalid.illegal.time.canned-schedule");
    has(l, 10, "SUN", "constant.other.weekday.canned-schedule");
    // a state the config doesn't have is not shown as one
    has(l, 12, "Turbo", "invalid.illegal.unknown-state.canned-schedule");
    lacks(l, 12, "constant.language.state");
  });

  test(`${name}: the broken part of a range item is marked`, async () => {
    const src = `# Broken

> [!SCHEDULE-STATE] Medium
> - 06:00 to \`22:00\` MON
> - \`06:00\` - \`22:00\` TUE
> - \`06:00\` until \`22:00\` WED
> - \`06:00\` TO \`22:00\` THU
> - \`06:00\`to\`22:00\` FRI
> - \`6:0\` to \`0600\` SAT
> - \`06:00\` to \`22:00\`SUN
> - every day
> - \`06:00\` to \`22:00\` MON-FRI

> [!SCHEDULE-META]
> - x-opens: \`6:0\`

- 06:00 standup`;
    const l = await tokens(process.env.KIT_DEFAULT, root, src);
    has(l, 3, "06:00", "invalid.illegal.missing-backticks.canned-schedule");
    has(l, 3, "to", "keyword.operator.range.canned-schedule");
    has(l, 3, "22:00", "constant.other.time.canned-schedule");
    has(l, 3, "MON", "constant.other.weekday.canned-schedule");
    has(l, 4, "-", "invalid.illegal.separator.canned-schedule");
    has(l, 5, "until", "invalid.illegal.separator.canned-schedule");
    has(l, 6, "TO", "invalid.illegal.separator.canned-schedule");
    has(l, 7, "to", "invalid.illegal.separator.canned-schedule");
    has(l, 8, "6:0", "invalid.illegal.time.canned-schedule");
    has(l, 8, "0600", "invalid.illegal.time.canned-schedule");
    has(l, 9, "SUN", "invalid.illegal.separator.canned-schedule");
    has(l, 10, "every day", "invalid.illegal.range-item.canned-schedule");
    lacks(l, 11, "invalid.illegal");
    // only STATE blocks hold ranges: META values and prose lists aren't marked
    lacks(l, 14, "invalid.illegal");
    lacks(l, 16, "canned-schedule");
  });

  test(`${name}: other alerts, near-misses, code and prose stay Markdown`, async () => {
    const l = await tokens(process.env.KIT_DEFAULT, root, office);
    for (const n of [15, 16, 18, 21, 24, 25]) {
      lacks(l, n, "canned-schedule");
    }
    has(l, 15, "!NOTE", "markup.quote.markdown");
    has(l, 24, "Why", "entity.name.section.markdown");
  });

  test(`${name}: states come from the config`, async () => {
    const src = "# On-Call\n\n> [!SCHEDULE-BASE] Nobody\n\n> [!SCHEDULE-STATE] Team-EU\n\n> [!SCHEDULE-STATE] Team\n\n> [!SCHEDULE-STATE] Medium";
    const l = await tokens(process.env.KIT_CUSTOM, root, src);
    has(l, 2, "Nobody", "constant.language.state.state-0.canned-schedule");
    has(l, 4, "Team-EU", "constant.language.state.state-1.canned-schedule");
    has(l, 6, "Team", "invalid.illegal.unknown-state.canned-schedule");
    has(l, 8, "Medium", "invalid.illegal.unknown-state.canned-schedule");
  });
}
