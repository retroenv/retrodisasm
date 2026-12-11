#!/usr/bin/env bash
# Exercise selection and error propagation without an emulator or ROM files.
set -eu
runner=$(dirname "$0")/corpus.sh
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
a=$root/a
b=$root/b
expect() {
	local expected=$1 code=0
	shift
	bash "$runner" "$@" || code=$?
	if [[ $code != "$expected" ]]; then
		echo "expected $expected, got $code for $*" >&2
		exit 1
	fi
}
expect 2 run -b /bin/false -r "$root" "$a" 'mapper-004'
expect 2 run -b /bin/false -r "$root" "$b" 'nothing-selected'
mkdir -p "$b/report"
cp "$a/cases.txt" "$b/cases.txt"
# shellcheck disable=SC2016
printf '#!/bin/sh\nexit "${RESULT:-0}"\n' >"$b/qualityprobe"
chmod +x "$b/qualityprobe"
key=$(cut -f4 "$a/results.tsv")
for dir in "$a" "$b"; do
	printf 'ok\t1\t1\t%s\n' "$key" >"$dir/results.tsv"
	echo fixture >"$dir/report/$key.json.gz"
done
expect 0 compare "$a" "$b" 'mapper-004|Kirby'
expect 2 compare "$a" "$b" 'nothing-selected'
RESULT=1 expect 1 compare "$a" "$b"
RESULT=2 expect 2 compare "$a" "$b"
rm "$a/report/$key.json.gz"
expect 2 compare "$a" "$b"
expect 2 compare "$b" "$a"

# Use a stub for the resource limit and the probe.
cat >"$root/systemd-run" <<'END'
#!/usr/bin/env bash
while [[ $1 != env ]]; do shift; done
exec "$@"
END
cat >"$root/probe" <<'END'
#!/usr/bin/env bash
case $1 in
sample) echo sample >"$5"; exit "${SAMPLE_EXIT:-0}" ;;
measure)
	echo report >"$5"
	cp "${!#}" debug.asm
	if [[ -n "${DAMAGE:-}" ]]; then echo extra >>debug.asm; fi
	;;
esac
END
chmod +x "$root/systemd-run" "$root/probe"
export PATH="$root:$PATH"
printf '2\tmapper-071/One\n' >"$root/cases"
mkdir -p "$root/mapper-071/One"
echo fixture >"$root/mapper-071/One/One.nes"
args=(run -b "$root/probe" -r "$root" -c "$root/cases")
SAMPLE_EXIT=2 expect 2 "${args[@]}" "$root/partial"
[[ -z "$(ls -A "$root/samples")" ]]
DAMAGE=1 expect 2 "${args[@]}" "$root/damaged"
[[ ! -f "$root/damaged/report/m071-one.json.gz" ]]
expect 0 "${args[@]}" "$root/good"
[[ ! -d "$root/good/tmp" ]]
cat "$root/cases" "$root/cases" >"$root/duplicates"
expect 2 "${args[@]}" -c "$root/duplicates" "$root/duplicate"
