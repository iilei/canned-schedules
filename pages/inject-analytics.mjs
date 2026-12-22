// Adds pages/analytics.js (and the frame it opens) to every HTML page of the assembled Pages site (pages:build, when GA_MEASUREMENT_ID is set).
// Works on dist/pages only, so dist/site and the release zip teams host stay free of it.
// Usage: GA_MEASUREMENT_ID=G-... node pages/inject-analytics.mjs <pages-dir>
import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";

const out = process.argv[2];
const id = process.env.GA_MEASUREMENT_ID ?? "";
if (!out) throw new Error("usage: node pages/inject-analytics.mjs <pages-dir>");
if (!/^G-[A-Z0-9]+$/.test(id)) throw new Error(`GA_MEASUREMENT_ID: want G-..., got ${JSON.stringify(id)}`);

const source = fs.readFileSync(new URL("analytics.js", import.meta.url));
const hash = createHash("sha256").update(source).digest("hex").slice(0, 12);
fs.writeFileSync(path.join(out, "analytics.js"), source);

const pages = fs.readdirSync(out, { recursive: true }).filter((f) => f.endsWith(".html"));
for (const required of ["index.html", "privacy.html", path.join("playground", "index.html")]) {
  if (!pages.includes(required)) throw new Error(`${out} has no ${required}`);
}
for (const page of pages) {
  const file = path.join(out, page);
  const html = fs.readFileSync(file, "utf8");
  const at = html.indexOf("</head>");
  if (at < 0) throw new Error(`${page}: no </head>`);
  const src = "../".repeat(page.split(path.sep).length - 1) + `analytics.js?v=${hash}`;
  fs.writeFileSync(file, `${html.slice(0, at)}<script defer src="${src}" data-measurement-id="${id}"></script>\n${html.slice(at)}`);
}
// After the loop: the frame runs Google's tag and must not get the banner.
fs.copyFileSync(new URL("analytics-frame.html", import.meta.url), path.join(out, "analytics-frame.html"));
console.log(`added analytics to ${pages.length} pages`);
