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
# with status 1 when a report has a measured regression. Both commands exit
# with status 2 for incomplete results, empty selections and tool errors.

set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo=$(cd "$here/../../.." && pwd)

usage() {
	sed -n '2,30p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
	exit 2
}

# case_key returns the report name of a game folder.
case_key() {
	printf '%s\n' "$1" | tr '[:upper:]' '[:lower:]' | sed -E 's/^mapper-/m/; s/[^a-z0-9]+/-/g; s/-+$//'
}

# run_case measures one case line of the case list.
run_case() (
	local line=$1
	local frames=${line%%$'\t'*}
	local dir=${line#*$'\t'}
	local name key rom sample log work
	name=$(basename "$dir")
	key=$(case_key "$dir")
	rom="$ROMS/$dir/$name.nes"
	sample="$SAMPLES/$key-$frames.json.gz"
	log="$OUT/log/$key.log"
	work="$OUT/tmp/$key"
	mkdir "$work"
	cd "$work" || exit 2
	local cap=(systemd-run --user --scope --quiet -p "MemoryMax=$MEMORY" -p MemorySwapMax=0
		env GOMAXPROCS=4 GOMEMLIMIT=2GiB "TMPDIR=$work")

	if [ ! -f "$rom" ]; then
		printf 'missing\t0\t0\t%s\n' "$key" >>"$OUT/results.tsv"
		return
	fi
	if [ ! -e "$sample" ]; then
		if ! "${cap[@]}" timeout "$TIMEOUT" "$BINARY" sample -frames "$frames" "$rom" "$sample.$$" \
			>"$OUT/log/$key.sample.log" 2>&1 || [ ! -s "$sample.$$" ]; then
			rm -f "$sample.$$"
			printf 'sample-failed\t0\t0\t%s\n' "$key" >>"$OUT/results.tsv"
			return
		fi
		mv -n "$sample.$$" "$sample"
		rm -f "$sample.$$"
	fi

	local code=0
	/usr/bin/time -f "%e %M" -o "$OUT/log/$key.time" \
		"${cap[@]}" timeout "$TIMEOUT" "$BINARY" measure -frames "$frames" "$sample" "$OUT/report/$key.json.gz" -- \
		-q -a ca65 -verify -debug -o "$OUT/asm/$key.asm" "$rom" >"$log" 2>&1 || code=$?
	local seconds=0 rss=0 result=ok
	if [ -s "$OUT/log/$key.time" ]; then
		read -r seconds rss < <(tail -n 1 "$OUT/log/$key.time")
	fi
	case $code in
	0)
		if [ ! -s "$OUT/report/$key.json.gz" ] || ! cmp "$rom" debug.asm >>"$log" 2>&1; then
			result=failed
		fi
		;;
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
)

# Check case names before workers write to the same output files.
select_cases() {
	local cases=$1 filter=$2 frames dir key
	local -A seen=()
	grep -vE '^(#|$)' "$cases" | grep -E -- "$filter" | LC_ALL=C sort |
	while IFS=$'\t' read -r frames dir; do
		key=$(case_key "$dir")
		if [[ ! "$frames" =~ ^[1-9][0-9]*$ || -z "$key" || -n "${seen[$key]:-}" ]]; then
			echo "invalid or duplicate case: $dir" >&2
			return 2
		fi
		seen[$key]=1
		printf '%s\t%s\n' "$frames" "$dir"
	done
}

# Require one successful row and one report for each selected case.
check_results() {
	local out=$1 selection=$2 _frames dir key result _seconds _rss
	local -A results=()
	while IFS=$'\t' read -r result _seconds _rss key; do
		[[ -n "$key" && -z "${results[$key]:-}" ]] || return 2
		results[$key]=$result
	done <"$out/results.tsv"
	while IFS=$'\t' read -r _frames dir; do
		key=$(case_key "$dir")
		if [[ "${results[$key]:-}" != ok || ! -s "$out/report/$key.json.gz" ]]; then
			echo "incomplete result for $key in $out" >&2
			return 2
		fi
	done <<<"$selection"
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

	local selection
	selection=$(select_cases "$cases" "$filter") || usage
	mkdir -p "$out"
	mkdir "$out/report" "$out/log" "$out/asm" "$out/tmp" || exit 2
	printf '%s\n' "$selection" >"$out/cases.txt"
	out=$(realpath "$out")
	samples=${samples:-$(dirname "$out")/samples}
	mkdir -p "$samples"
	samples=$(realpath "$samples")
	roms=$(realpath "$roms")

	if [ -z "$binary" ]; then
		binary="$out/qualityprobe"
		(cd "$repo" && GOWORK=off CGO_ENABLED=0 go build -o "$binary" ./internal/cmd/qualityprobe) || exit 2
	fi
	git -C "$repo" rev-parse HEAD >"$out/source.txt"
	git -C "$repo" status --short >>"$out/source.txt"
	export OUT=$out SAMPLES=$samples ROMS=$roms BINARY=$binary TIMEOUT=$timeout_seconds MEMORY=$memory KEEP=$keep
	export -f run_case case_key
	# shellcheck disable=SC2016
	xargs -r -d '\n' -P "$jobs" -n 1 bash -ec 'run_case "$1"' _ <"$out/cases.txt" || exit 2
	sort -k4 -o "$out/results.tsv" "$out/results.tsv"
	rm -rf "$out/tmp"
	rmdir "$out/asm" 2>/dev/null || true
	awk -F'\t' '{count[$1]++} END {for (r in count) printf "%s %d\n", r, count[r]}' "$out/results.tsv"
	check_results "$out" "$selection"
}

compare_corpus() {
	[ $# -ge 2 ] || usage
	local before=$1 after=$2 filter=${3:-.}
	after=$(realpath "$after")
	local binary="$after/qualityprobe" first second
	first=$(select_cases "$before/cases.txt" "$filter") || usage
	second=$(select_cases "$after/cases.txt" "$filter") || usage
	if [[ "$first" != "$second" ]]; then
		echo "different case selections" >&2
		exit 2
	fi
	check_results "$before" "$first"
	check_results "$after" "$second"
	if [ ! -x "$binary" ]; then
		(cd "$repo" && GOWORK=off CGO_ENABLED=0 go build -o "$binary" ./internal/cmd/qualityprobe) || exit 2
	fi

	local regressed=0 compared=0 errors=0 key summary frames dir code
	summary="$after/compare-$(basename "$before").txt"
	: >"$summary"
	while IFS=$'\t' read -r frames dir; do
		key=$(case_key "$dir")
		code=0
		"$binary" compare -frames "$frames" -details 10 "$before/report/$key.json.gz" \
			"$after/report/$key.json.gz" >>"$summary" 2>&1 || code=$?
		case $code in
		0) ;;
		1) regressed=$((regressed + 1)) ;;
		*) errors=$((errors + 1)); continue ;;
		esac
		compared=$((compared + 1))
	done <<<"$first"
	grep -E '^[^ ].*regressed=|^qualityprobe:' "$summary" || true
	printf 'compared %d, regressed %d, errors %d; details in %s\n' "$compared" "$regressed" "$errors" "$summary"
	[[ $errors == 0 && $compared != 0 ]] || exit 2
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
