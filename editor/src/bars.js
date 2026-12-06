// bars finds what the playground editor paints, like the VS Code extension of the editor kit: the state's colour
// behind the quote markers of a BASE or STATE block and behind the state's name, and a grey bar for a META block.
// ids are the config's state ids in order (state-N is the N-th), marker the directive line's regex from the checker
// (editor-marker: group 1 the kind, group 2 the title). Returns [{line, from, to, cls}] with 0-based lines and
// columns, in document order. Colours only, never a check: a state the config doesn't have gets no bar.
const QUOTE = /^ {0,3}>/;
const FENCE = /^ {0,3}(`{3,}|~{3,})/;

export function bars(lines, ids, markerSource) {
  if (!markerSource) return [];
  const marker = new RegExp(markerSource, "i");
  const upper = ids.map((id) => id.toUpperCase());
  const out = [];
  let current = null; // the block being painted: "cs-bar-meta", "state-N" or null
  let fence = null;
  lines.forEach((text, line) => {
    const f = FENCE.exec(text);
    if (fence) {
      if (f && f[1][0] === fence[0] && f[1].length >= fence.length) fence = null;
      return;
    }
    if (f) {
      fence = f[1];
      current = null;
      return;
    }
    const m = marker.exec(text);
    let name = null;
    if (m) {
      if (m[1].toUpperCase() === "META") {
        current = "cs-bar-meta";
      } else {
        const n = upper.indexOf(m[2].trim().toUpperCase());
        current = n >= 0 ? "state-" + n : null;
        if (current) {
          const at = text.length - m[2].length; // the title runs to the end of the line
          name = { line, from: at, to: at + m[2].trimEnd().length, cls: "cs-bar cs-bar-name " + current };
        }
      }
    } else if (!QUOTE.test(text)) {
      current = null;
      return;
    }
    if (!current) return;
    const q = text.indexOf(">");
    out.push({ line, from: q, to: q + 1, cls: "cs-bar " + current });
    if (name) out.push(name);
  });
  return out;
}
