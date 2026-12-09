#!/bin/sh
# Regenerates the embedded word lists from the system SCOWL lists.
#
#   sh build.sh [american-list] [british-list]
#
# Words shared by both variants go in en_common so the binary carries them
# once; each variant file holds only what is unique to it. Possessive "'s"
# forms are dropped when the stem is present because the checker derives
# them by rule.
set -eu
export LC_ALL=C
us=${1:-/usr/share/dict/american-english}
gb=${2:-/usr/share/dict/british-english}
dir=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

clean() {
	# Two passes over the same input: the first collects every word, the
	# second keeps a possessive only when its stem is absent.
	tr -d '\r' <"$1" | awk '
		NR == FNR { seen[$0] = 1; next }
		/^$/ { next }
		/\x27s$/ { if (substr($0, 1, length($0) - 2) in seen) next }
		{ print }
	' - "$1" | sort -u
}

clean "$us" >"$tmp/us"
clean "$gb" >"$tmp/gb"
comm -12 "$tmp/us" "$tmp/gb" | gzip -9n >"$dir/en_common.txt.gz"
comm -23 "$tmp/us" "$tmp/gb" | gzip -9n >"$dir/en_US.txt.gz"
comm -13 "$tmp/us" "$tmp/gb" | gzip -9n >"$dir/en_GB.txt.gz"
ls -l "$dir"/*.gz
