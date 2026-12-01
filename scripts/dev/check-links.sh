#!/usr/bin/env bash
# Fails on a broken link in the docs. check.sh runs it as its step `links`.
#
#   ./scripts/dev/check-links.sh
#
# Checks, in the Markdown files Git tracks or would add (outside plugin/.config/ and node_modules):
#   - every relative link [text](path) and <img src="path">: the file or folder exists;
#   - its #anchor, when it points at a Markdown file (or the same page): a heading of that file has that GitHub anchor.
# And in every tracked text file: each absolute link into this repository's main branch
# (https://github.com/azxmod/grafana-health-models/blob|tree/main/<path>, and raw.githubusercontent.com/.../main/<path>)
# names a file or folder that exists, and its #anchor resolves the same way.
# Links inside fenced code blocks and inline code are left out. Run from anywhere; paths are from the repository root.
set -euo pipefail
cd "$(dirname "$0")/../.."

repo='azxmod/grafana-health-models'
files=scripts/release/export-public/files

# Every link as <file>\t<line>\t<kind>\t<target>; kind is rel (relative to the file) or abs (from the repository root).
links() {
  git ls-files -z --cached --others --exclude-standard -- '*.md' ':!:plugin/.config/**' ':!:**/node_modules/**' |
    xargs -0 perl -ne '
      BEGIN { $fence = 0 }
      if (/^\s*(```|~~~)/) { $fence = !$fence; next }
      next if $fence;
      (my $l = $_) =~ s/`[^`]*`//g;
      while ($l =~ /\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)/g) { print "$ARGV\t$.\trel\t$1\n" }
      while ($l =~ /<img\b[^>]*\bsrc="([^"]+)"/g) { print "$ARGV\t$.\trel\t$1\n" }
    } continue { close ARGV if eof' 2>/dev/null || true
  git grep -I -n -o -E "https://(github\.com/$repo/(blob|tree)/main|raw\.githubusercontent\.com/$repo/main)/[^) \"'\`<>]+" \
    -- ':!:plugin/.config/**' ':!:CHANGELOG.md' |
    perl -ne 'if (/^([^:]+):(\d+):https:\/\/[^\/]+\/[^\/]+\/[^\/]+\/(?:(?:blob|tree)\/)?main\/(.*)$/) { print "$1\t$2\tabs\t$3\n" }'
}

# GitHub's anchors of a Markdown file's headings, one per line.
anchors() {
  perl -ne '
    BEGIN { $fence = 0 }
    if (/^\s*(```|~~~)/) { $fence = !$fence; next }
    next if $fence;
    next unless /^#{1,6}\s+(.*?)\s*#*\s*$/;
    my $h = lc $1;
    $h =~ s/<[^>]+>//g;
    $h =~ s/\[([^\]]*)\]\([^)]*\)/$1/g;
    $h =~ s/[^\w\- ]//g;
    $h =~ s/ /-/g;
    my $a = $seen{$h}++ ? "$h-" . ($seen{$h} - 1) : $h;
    print "$a\n";
  ' "$1"
}

bad=0
while IFS=$'\t' read -r file line kind target; do
  case "$target" in
    http://* | https://* | mailto:* | data:* | *…*) continue ;;
  esac
  # The export's replacement files (export-public/files/<path>) link from <path>: to the export's tree or to each other
  base=$file
  [[ "$file" == "$files"/* ]] && base=${file#"$files"/}
  path=${target%%#*}
  anchor=""
  [[ "$target" == *"#"* ]] && anchor=${target#*#}
  path=${path%%\?*}
  if [ "$kind" = abs ]; then
    resolved=$path
  elif [ -z "$path" ]; then
    resolved=$base
  else
    resolved=$(dirname "$base")/$path
  fi
  # Normalize a/b/../c without needing the path to exist
  resolved=$(perl -e '@p=(); for (split m{/}, shift) { next if $_ eq "" || $_ eq "."; if ($_ eq "..") { pop @p } else { push @p, $_ } } print join("/", @p)' "$resolved")
  if [ -e "$files/$resolved" ] && { [ "$base" != "$file" ] || [ ! -e "$resolved" ]; }; then resolved=$files/$resolved; fi
  if [ ! -e "$resolved" ]; then
    echo "$file:$line: $target: no such file ($resolved)"
    bad=1
    continue
  fi
  if [ -n "$anchor" ] && [[ "$resolved" == *.md ]]; then
    heads=$'\n'"$(anchors "$resolved")"$'\n'
    if [[ "$heads" != *$'\n'"$anchor"$'\n'* ]]; then
      echo "$file:$line: $target: no heading #$anchor in $resolved"
      bad=1
    fi
  fi
done < <(links)

if [ $bad = 1 ]; then
  echo "broken links (above): fix the path or the anchor" >&2
  exit 1
fi
echo "links: all resolve"
