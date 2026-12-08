#!/usr/bin/env bash
#
# design-gate.sh — mechanical design-baseline checks for one page.
#
# Usage:
#   bash design-gate.sh <page.html> [outdir]
#
# Output (default: <page dir>/artifacts/design/<page>/):
#   1440.png 768.png 390.png  design-check.md
#
# Screenshots go through assets/screenshot.mjs (CDP) when Node is available so
# that the 390 px viewport is real; see the note in section 3.
#
# Exit code: 0 when the gate passes, 1 when at least one hard rule fails,
# 2 on usage errors.
set -uo pipefail

PAGE="${1:-}"
if [ -z "$PAGE" ] || [ ! -f "$PAGE" ]; then
  echo "usage: bash design-gate.sh <page.html> [outdir]" >&2
  exit 2
fi

ASSETS_DIR="$(cd "$(dirname "$0")" && pwd)"
PAGE_DIR="$(cd "$(dirname "$PAGE")" && pwd)"
PAGE_NAME="$(basename "$PAGE" .html)"
OUT_DIR="${2:-$PAGE_DIR/artifacts/design/$PAGE_NAME}"
mkdir -p "$OUT_DIR"

VIOLATIONS=""
add_violation() { VIOLATIONS="${VIOLATIONS}- $1"$'\n'; }

# --- 1) stylelint (preferred, on the page's <style> blocks) -----------------
CSS_TMP="$OUT_DIR/page.css"
awk '/<style[^>]*>/{flag=1;next}/<\/style>/{flag=0}flag' "$PAGE" > "$CSS_TMP"

STYLELINT_OK=0
if command -v node >/dev/null 2>&1 && [ -s "$CSS_TMP" ] && [ -f "$ASSETS_DIR/stylelint.config.mjs" ]; then
  LINT_OUT="$(cd "$OUT_DIR" && npx --yes --package stylelint@16 stylelint \
      --config "$ASSETS_DIR/stylelint.config.mjs" page.css 2>&1)"
  LINT_RC=$?
  if [ $LINT_RC -eq 0 ]; then
    STYLELINT_OK=1
  elif [ $LINT_RC -eq 1 ]; then
    STYLELINT_OK=1
    while IFS= read -r line; do add_violation "stylelint: ${line}"; done <<< "$LINT_OUT"
  else
    echo "note: stylelint unavailable (rc=$LINT_RC); falling back to built-in checks" >&2
  fi
fi

# --- 2) built-in fallback checks --------------------------------------------
if [ $STYLELINT_OK -eq 0 ]; then
  TARGET="$CSS_TMP"
  [ -s "$TARGET" ] || TARGET="$PAGE"
  HEX_HITS="$(grep -nE '#[0-9a-fA-F]{3,8}\b' "$TARGET" | grep -v 'var(--' || true)"
  [ -n "$HEX_HITS" ] && while IFS= read -r line; do add_violation "raw color: ${line}"; done <<< "$HEX_HITS"

  IMPORTANT_HITS="$(grep -n '!important' "$TARGET" || true)"
  [ -n "$IMPORTANT_HITS" ] && while IFS= read -r line; do add_violation "!important: ${line}"; done <<< "$IMPORTANT_HITS"

  SPACING_HITS="$(grep -nE '(margin|padding|gap|row-gap|column-gap|inset)(-[a-z]+)?[[:space:]]*:' "$TARGET" \
    | grep -E '[0-9]+px' \
    | grep -vE '\b(0|4|8|12|16|24|32|48|64)px\b' \
    | grep -v 'var(--space' || true)"
  [ -n "$SPACING_HITS" ] && while IFS= read -r line; do add_violation "off-scale spacing: ${line}"; done <<< "$SPACING_HITS"

  TYPE_HITS="$(grep -nE 'font-size[[:space:]]*:' "$TARGET" \
    | grep -E '[0-9]+px' \
    | grep -vE '\b(12|14|16|20|28|40)px\b' \
    | grep -v 'var(--' || true)"
  [ -n "$TYPE_HITS" ] && while IFS= read -r line; do add_violation "off-scale type: ${line}"; done <<< "$TYPE_HITS"
fi

HEX_COUNT="$(printf '%s' "$VIOLATIONS" | grep -c '^- raw color:' || true)"
IMPORTANT_COUNT="$(printf '%s' "$VIOLATIONS" | grep -c '^- !important:' || true)"
SPACING_COUNT="$(printf '%s' "$VIOLATIONS" | grep -c '^- off-scale spacing:' || true)"
TYPE_COUNT="$(printf '%s' "$VIOLATIONS" | grep -c '^- off-scale type:' || true)"
STYLELINT_COUNT="$(printf '%s' "$VIOLATIONS" | grep -c '^- stylelint:' || true)"
mark() { if [ "$1" -gt 0 ]; then echo "- [ ]"; else echo "- [x]"; fi; }

# --- 3) breakpoint screenshots ----------------------------------------------
# Preferred: CDP via screenshot.mjs, because headless Chromium on Windows clamps
# the window to ~520 CSS px wide, so `--window-size=390,844` would render at
# ~490 px and crop to 390 px (false overflow findings).
find_browser() {
  for candidate in \
    "${MSEDGE:-}" \
    "/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe" \
    "/c/Program Files/Microsoft/Edge/Application/msedge.exe" \
    "/c/Program Files/Google/Chrome/Application/chrome.exe" \
    "/c/Program Files (x86)/Google/Chrome/Application/chrome.exe"; do
    [ -n "$candidate" ] && [ -x "$candidate" ] && { printf '%s' "$candidate"; return 0; }
  done
  command -v msedge 2>/dev/null || command -v chrome 2>/dev/null || command -v google-chrome 2>/dev/null
}

BROWSER="$(find_browser || true)"
SHOTS=""
SHOT_MISSING=0
PAGE_ABS="$PAGE_DIR/$(basename "$PAGE")"
if [ -n "$BROWSER" ]; then
  if command -v cygpath >/dev/null 2>&1; then
    PAGE_URL="file:///$(cygpath -m "$PAGE_ABS")"
    SHOT_PATH_WIN=1
  else
    PAGE_URL="file://$PAGE_ABS"
    SHOT_PATH_WIN=0
  fi
  SIZES="1440x900,768x900,390x844"
  CDP_OK=0
  if command -v node >/dev/null 2>&1 && [ -f "$ASSETS_DIR/screenshot.mjs" ] && [ "$SHOT_PATH_WIN" -eq 1 ]; then
    if node "$ASSETS_DIR/screenshot.mjs" \
        --url "$PAGE_URL" \
        --out "$(cygpath -m "$OUT_DIR")" \
        --sizes "$SIZES" \
        --browser "$(cygpath -m "$BROWSER")" >/dev/null 2>&1; then
      CDP_OK=1
    fi
  fi
  if [ $CDP_OK -eq 1 ]; then
    for width in 1440 768 390; do
      shot="$OUT_DIR/$width.png"
      if [ -s "$shot" ]; then
        SHOTS="${SHOTS}- $width: $shot"$'\n'
      else
        SHOT_MISSING=1
      fi
    done
  else
    # Fallback for machines without Node: width < ~520 is clamped by the browser.
    for size in 1440,900 768,900 390,844; do
      width="${size%%,*}"
      shot="$OUT_DIR/$width.png"
      if [ "$SHOT_PATH_WIN" -eq 1 ]; then
        shot_arg="$(cygpath -m "$shot")"
      else
        shot_arg="$shot"
      fi
      if "$BROWSER" --headless=new --disable-gpu --hide-scrollbars --no-first-run \
          --no-default-browser-check --screenshot="$shot_arg" --window-size="$size" \
          "$PAGE_URL" >/dev/null 2>&1 && [ -s "$shot" ]; then
        SHOTS="${SHOTS}- $width: $shot"$'\n'
      else
        SHOT_MISSING=1
      fi
    done
    add_violation "screenshots used browser fallback; narrow widths may be clamped"
  fi
else
  SHOT_MISSING=1
  add_violation "no Edge/Chrome found; screenshots skipped (set MSEDGE to a browser path)"
fi

# --- 4) report ---------------------------------------------------------------
if [ -n "$VIOLATIONS" ]; then RESULT="不通过 / FAIL"; FAILED=1; else RESULT="通过 / PASS"; FAILED=0; fi
[ $SHOT_MISSING -eq 1 ] && { RESULT="待补截图 / NEEDS SCREENSHOTS"; FAILED=1; }

{
  echo "# Design Check · $PAGE_NAME"
  echo
  echo "- Page: \`$PAGE\`"
  echo "- Time: $(date -Iseconds)"
  echo "- Result: **$RESULT**"
  echo
  echo "## Automated checks"
  echo
  echo "$(mark $((HEX_COUNT + STYLELINT_COUNT))) Tokens only (no raw hex) — $((HEX_COUNT + STYLELINT_COUNT)) hit(s)"
  echo "$(mark $IMPORTANT_COUNT) No \`!important\` — $IMPORTANT_COUNT hit(s)"
  echo "$(mark $SPACING_COUNT) 8pt spacing scale — $SPACING_COUNT hit(s)"
  echo "$(mark $TYPE_COUNT) Five-step type scale (12/14/16/20/28/40) — $TYPE_COUNT hit(s)"
  echo
  echo "## Manual review"
  echo
  echo "- [ ] Single accent color, semantic colors only for status"
  echo "- [ ] Component states: hover/focus-visible/disabled/loading"
  echo "- [ ] No decoration (gradient hero, glass cards, decorative 01/02/03)"
  echo "- [ ] Readability: contrast >= 4.5:1, line length <= 78ch"
  echo "- [ ] Responsive: 1440/768/390 reviewed in the screenshots above"
  echo
  echo "## Screenshots"
  echo
  if [ -n "$SHOTS" ]; then printf '%s' "$SHOTS"; else echo "- none"; fi
  echo
  echo "## Violations"
  echo
  if [ -n "$VIOLATIONS" ]; then printf '%s' "$VIOLATIONS"; else echo "- none"; fi
} > "$OUT_DIR/design-check.md"

echo "gate: $RESULT"
echo "report: $OUT_DIR/design-check.md"
[ -n "$VIOLATIONS" ] && printf '%s' "$VIOLATIONS"
exit $FAILED
