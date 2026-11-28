#!/bin/sh
# Renders docs/diagrams/<name>.puml to <name>-light.svg and <name>-dark.svg next to it (mise run docs:diagrams) with a
# local PlantUML (it needs Java and Graphviz; no server): dark with -DDARK=1, which the source reads with !ifdef. The
# first line of each records the source's digest, so a test notices a diagram that changed without being rendered
# again. Run it after editing a diagram and commit the SVGs: the docs build itself needs neither PlantUML nor network.
# The diagrams use Inter, the docs' text font, so it must be installed where they are rendered (PlantUML lays out
# with its metrics); the SVGs then name fallbacks of similar width for readers without it.
set -eu

command -v plantuml >/dev/null || { echo "docs:diagrams: plantuml isn't installed (it needs Java and Graphviz)" >&2; exit 2; }
fc-list Inter | grep -q . || { echo "docs:diagrams: the Inter font isn't installed" >&2; exit 2; }
dir=docs/diagrams
for src in "$dir"/*.puml; do
  name=$(basename "$src" .puml)
  digest=sha256:$(sha256sum "$src" | cut -d' ' -f1)
  version=$(plantuml -version | head -1 | cut -d' ' -f1-3)
  for theme in light dark; do
    define=
    [ "$theme" = dark ] && define=-DDARK=1
    out=$dir/$name-$theme.svg
    tmp=$(mktemp)
    # shellcheck disable=SC2086 # $define is empty or one word
    plantuml -tsvg -pipe $define < "$src" > "$tmp"
    {
      printf '<!-- %s.puml %s, rendered by mise run docs:diagrams (%s, %s) -->\n' "$name" "$digest" "$version" "$theme"
      sed 's/font-family="Inter"/font-family="Inter, Helvetica, Arial, sans-serif"/g' "$tmp"
    } > "$out"
    rm -f "$tmp"
  done
  printf 'rendered %s\n' "$name"
done
