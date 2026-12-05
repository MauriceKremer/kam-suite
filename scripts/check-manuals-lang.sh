#!/bin/sh
# check-manuals-lang.sh — the mechanical integrity check for the translated
# manuals. Every language tree in docs/manuals/ ({nl,de,fr,es}/) is compared
# with the English pages at docs/manuals/*.html:
#
#   - same file set: a page the English tree does not have is an extra file
#   - same anchors: every id="..." in the English page is in the translation,
#     so deep links (#installation) survive a language switch
#   - working links: every relative href/src to a .html file exists, and the
#     English page links to it too — a translation does not invent navigation
#   - links stay home: a navigation link may only point outside its own tree at an
#     English page directly in docs/manuals/, and only with data-english-only="true";
#     a <link rel="alternate" hreflang> is the exception, because naming the other
#     languages of the same page is exactly what it is for (DOC-MAN-03)
#   - <html lang="xx"> names the directory the page lives in
#
# What it cannot check: whether the prose is any good, whether it says what the
# English says, tone, terms. That needs a reader of the language.
#
# The marker must sit on the same line as the <a href>, not on an enclosing
# <nav>: tracking open tags through HTML is more fragile than this check is
# worth, and one attribute per link is easy to remember.
#
# Decision MONO-12, plan docs/PLAN-Manuals-I18n.md slice 3.
#
#   ./scripts/check-manuals-lang.sh
#   MANUALS_ROOT=/tmp/manual-fixture ./scripts/check-manuals-lang.sh
set -u

cd "$(dirname "$0")/.." || exit 1

root="${MANUALS_ROOT:-docs/manuals}"
if [ ! -d "$root" ]; then
    echo "$root: manuals directory not found" >&2
    exit 1
fi

problems=0
trees=0
pages=0

problem() {
    printf '%s: %s\n' "$1" "$2"
    problems=$((problems + 1))
}

has_html() {
    for f in "$1"/*.html; do
        [ -f "$f" ] && return 0
    done
    return 1
}

# canon resolves "." and ".." in a path and keeps a leading "/".
canon() {
    printf '%s\n' "$1" | awk -F/ '{
        abs = ($1 == "")
        n = 0
        for (i = 1; i <= NF; i++) {
            if ($i == "" || $i == ".") continue
            if ($i == "..") { if (n > 0) n--; continue }
            part[++n] = $i
        }
        out = ""
        for (i = 1; i <= n; i++) out = out (i > 1 ? "/" : "") part[i]
        printf "%s%s\n", (abs ? "/" : ""), out
    }'
}

# ids prints every id="..." value in a page.
ids() {
    grep -oE 'id="[^"]*"' "$1" | sed -E 's/^id="//; s/"$//' | sort -u
}

# html_links prints the basename of every local .html file a page points at.
html_links() {
    grep -oE '(href|src)="[^"]*"' "$1" \
        | sed -E 's/^(href|src)="//; s/"$//' \
        | grep -v '://' \
        | sed -E 's/[#?].*$//; s|.*/||' \
        | grep '\.html$' \
        | sort -u
}

# The English basenames every language tree may contain.
english=$(for f in "$root"/*.html; do
    [ -f "$f" ] && basename "$f"
done)
root_canon=$(canon "$root")

for dir in "$root"/*/; do
    dir=${dir%/}
    has_html "$dir" || continue
    trees=$((trees + 1))
    lang=$(basename "$dir")
    dir_canon=$(canon "$dir")

    for file in "$dir"/*.html; do
        pages=$((pages + 1))
        base=$(basename "$file")

        got=$(grep -oE '<html[^>]*lang="[^"]*"' "$file" | sed -E 's/.*lang="([^"]*)".*/\1/' | head -1)
        if [ -z "$got" ]; then
            problem "$file" 'no <html lang="...">'
        elif [ "$got" != "$lang" ]; then
            problem "$file" "html lang is \"$got\", the directory is \"$lang\""
        fi

        if ! printf '%s\n' "$english" | grep -qxF "$base"; then
            problem "$file" "extra file: the English tree has no $base"
            continue
        fi
        english_page="$root/$base"
        english_links=$(html_links "$english_page")

        for id in $(ids "$english_page"); do
            grep -qF "id=\"$id\"" "$file" || problem "$file" "missing anchor #$id"
        done

        while IFS= read -r line; do
            targets=$(printf '%s\n' "$line" | grep -oE '(href|src)="[^"]*"' | sed -E 's/^(href|src)="//; s/"$//')
            for target in $targets; do
                case "$target" in
                *://* | /* | '#'* | mailto:* | javascript:*) continue ;;
                esac
                path=${target%%#*}
                path=${path%%\?*}
                case "$path" in
                *.html) ;;
                *) continue ;;
                esac

                resolved=$(canon "$dir/$path")
                if [ ! -f "$resolved" ]; then
                    problem "$file" "dead link: $target"
                    continue
                fi
                # rel="alternate" is metadata, not navigation: it is the one link that
                # must cross trees, because it names the other languages of this page
                # (DOC-MAN-03). It still has to exist, but it needs no marker.
                if printf '%s\n' "$line" | grep -qE '<link[^>]*rel="alternate"'; then
                    continue
                fi
                if ! printf '%s\n' "$english_links" | grep -qxF "$(basename "$path")"; then
                    problem "$file" "links to $target, which $base does not link to"
                fi
                case "$resolved" in
                "$dir_canon"/*) continue ;;
                esac
                if [ "$(dirname "$resolved")" != "$root_canon" ]; then
                    problem "$file" "link leaves the tree: $target"
                elif ! printf '%s\n' "$line" | grep -qF 'data-english-only="true"'; then
                    problem "$file" "link to $target needs data-english-only=\"true\""
                fi
            done
        done <"$file"
    done
done

if [ "$problems" -ne 0 ]; then
    echo "check-manuals-lang: $problems problem(s)"
    exit 1
fi
echo "check-manuals-lang: ok — $trees language tree(s), $pages page(s)"
