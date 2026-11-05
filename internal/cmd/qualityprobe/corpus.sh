#!/usr/bin/env bash
# corpus.sh measures the static output of the quality corpus against saved
# execution samples, and compares two corpus runs.
#
# Usage:
#   corpus.sh run [options] output-dir [filter]
#   corpus.sh compare before-dir after-dir [filter]
#
# Options of run:
#   -b binary   qualityprobe binary (default: build it from this repository
#               into output-dir)
#   -s dir      folder of the saved samples (default: samples next to
#               output-dir)
#   -r dir      ROM folder (default: internal/testroms/nes of this repository)
#   -c file     case list (default: cases.txt next to this script)
#   -j jobs     number of games that run at the same time (default: 2)
#   -t seconds  timeout of each game (default: 600)
#   -m memory   memory cap of each game (default: 3G)
#   -k          keep the assembly output
#
# filter is an extended regular expression for the case lines, for example
# 'mapper-232|Kirby'.
#
# The run command records a missing sample with the frame count of its case.
# Do not replace a saved sample: reports are comparable only with the same
# sample. The run writes report/<key>.json.gz, log/<key>.log, and results.tsv
# into output-dir. Temporary files of the assembler check also go into
# output-dir. The compare command compares reports with the same key. It exits
# with status 1 when a report has a measured regression.

set -u

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo=$(cd "$here/../../.." && pwd)

usage() {
	sed -n '2,29p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
	exit 2
}

# case_key returns the report name of a game folder.
case_key() {
	printf '%s\n' "$1" | tr '[:upper:]' '[:lower:]' | sed -E 's/^mapper-/m/; s/[^a-z0-9]+/-/g; s/-+$//'
}

# run_case measures one case line of the case list.
run_case() {
	local line=$1
	local frames=${line%%$'\t'*}
	local dir=${line#*$'\t'}
	local name key rom sample log
	name=$(basename "$dir")
	key=$(case_key "$dir")
	rom="$ROMS/$dir/$name.nes"
	sample="$SAMPLES/$key-$frames.json.gz"
	log="$OUT/log/$key.log"
	local cap=(systemd-run --user --scope --quiet -p "MemoryMax=$MEMORY" -p MemorySwapMax=0
		env GOMAXPROCS=4 GOMEMLIMIT=2GiB "TMPDIR=$OUT/tmp")

	if [ ! -f "$rom" ]; then
		printf 'missing\t0\t0\t%s\n' "$key" >>"$OUT/results.tsv"
		return
	fi
	if [ ! -s "$sample" ]; then
		if ! "${cap[@]}" timeout "$TIMEOUT" "$BINARY" sample -frames "$frames" "$rom" "$sample.$$" \
			>"$OUT/log/$key.sample.log" 2>&1; then
			rm -f "$sample.$$"
			printf 'sample-failed\t0\t0\t%s\n' "$key" >>"$OUT/results.tsv"
			return
		fi
		mv -n "$sample.$$" "$sample"
		rm -f "$sample.$$"
	fi

	/usr/bin/time -f "%e %M" -o "$OUT/log/$key.time" \
		"${cap[@]}" timeout "$TIMEOUT" "$BINARY" measure "$sample" "$OUT/report/$key.json.gz" -- \
		-q -a ca65 -verify -o "$OUT/asm/$key.asm" "$rom" >"$log" 2>&1
	local code=$?
	local seconds=0 rss=0 result=ok
	if [ -s "$OUT/log/$key.time" ]; then
		read -r seconds rss < <(tail -n 1 "$OUT/log/$key.time")
	fi
	case $code in
	0) ;;
	124) result=timeout ;;
	*) result=failed ;;
	esac
	if [ "$result" != ok ]; then
		rm -f "$OUT/report/$key.json.gz"
	fi
	if [ -z "$KEEP" ]; then
		rm -f "$OUT/asm/$key.asm"
	fi
	printf '%s\t%s\t%s\t%s\n' "$result" "$seconds" "$((rss / 1024))" "$key" >>"$OUT/results.tsv"
	printf '%s %s %ss %sMB\n' "$result" "$key" "$seconds" "$((rss / 1024))"
}

run_corpus() {
	local binary="" samples="" roms="$repo/internal/testroms/nes" cases="$here/cases.txt"
	local jobs=2 timeout_seconds=600 memory=3G keep=""
	local opt
	OPTIND=1
	while getopts "b:s:r:c:j:t:m:k" opt; do
		case $opt in
		b) binary=$(realpath "$OPTARG") ;;
		s) samples=$OPTARG ;;
		r) roms=$OPTARG ;;
		c) cases=$OPTARG ;;
		j) jobs=$OPTARG ;;
		t) timeout_seconds=$OPTARG ;;
		m) memory=$OPTARG ;;
		k) keep=1 ;;
		*) usage ;;
		esac
	done
	shift $((OPTIND - 1))
	[ $# -ge 1 ] || usage
	local out=$1
	local filter=${2:-.}

	mkdir -p "$out/report" "$out/log" "$out/asm" "$out/tmp"
	out=$(realpath "$out")
	samples=${samples:-$(dirname "$out")/samples}
	mkdir -p "$samples"
	samples=$(realpath "$samples")
	roms=$(realpath "$roms")

	if [ -z "$binary" ]; then
		binary="$out/qualityprobe"
		(cd "$repo" && GOWORK=off CGO_ENABLED=0 go build -o "$binary" ./internal/cmd/qualityprobe) || exit 1
	fi
	git -C "$repo" rev-parse HEAD >"$out/source.txt"
	git -C "$repo" status --short >>"$out/source.txt"
	rm -f "$out/results.tsv"

	export OUT=$out SAMPLES=$samples ROMS=$roms BINARY=$binary TIMEOUT=$timeout_seconds MEMORY=$memory KEEP=$keep
	export -f run_case case_key
	# shellcheck disable=SC2016 # The child shell expands its own argument.
	grep -v '^#' "$cases" | grep -E -- "$filter" |
		xargs -d '\n' -P "$jobs" -n 1 bash -c 'run_case "$1"' _
	sort -k4 -o "$out/results.tsv" "$out/results.tsv"
	rmdir "$out/asm" "$out/tmp" 2>/dev/null
	awk -F'\t' '{count[$1]++} END {for (r in count) printf "%s %d\n", r, count[r]}' "$out/results.tsv"
}

compare_corpus() {
	[ $# -ge 2 ] || usage
	local before=$1 after=$2 filter=${3:-.}
	local binary="$after/qualityprobe"
	if [ ! -x "$binary" ]; then
		binary=$(mktemp -d "$after/bin.XXXXXX")/qualityprobe
		(cd "$repo" && GOWORK=off CGO_ENABLED=0 go build -o "$binary" ./internal/cmd/qualityprobe) || exit 1
	fi

	local regressed=0 compared=0 missing=0 report key summary
	summary="$after/compare-$(basename "$before").txt"
	: >"$summary"
	for report in "$before"/report/*.json.gz; do
		key=$(basename "$report" .json.gz)
		printf '%s\n' "$key" | grep -qE -- "$filter" || continue
		if [ ! -f "$after/report/$key.json.gz" ]; then
			printf '%s: no report in %s\n' "$key" "$after" | tee -a "$summary"
			missing=$((missing + 1))
			continue
		fi
		compared=$((compared + 1))
		if ! "$binary" compare -details 10 "$report" "$after/report/$key.json.gz" >>"$summary" 2>&1; then
			regressed=$((regressed + 1))
		fi
	done
	grep -E '^[^ ].*regressed=|no report' "$summary"
	printf 'compared %d, regressed %d, missing %d; details in %s\n' "$compared" "$regressed" "$missing" "$summary"
	[ "$regressed" -eq 0 ]
}

[ $# -ge 1 ] || usage
command=$1
shift
case $command in
run) run_corpus "$@" ;;
compare) compare_corpus "$@" ;;
*) usage ;;
esac
