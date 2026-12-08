#!/bin/sh
# Runs the conformance suite of the window, with no port by default: the lab
# app opens its window once on each binding, its page runs the checks, and
# the app writes each result to storage/logs/lab.log. The script fails when a
# check fails, or when the suite does not end in time.
#
# Usage: [LAB_PORT=1] testdata/lab/run.sh [binary]
# With no binary, it builds the lab for this computer. It needs a display.
set -eu

lab=$(cd "$(dirname "$0")" && pwd)
# Each platform runs the bindings it can use. WebKitGTK stalls an open stream
# after a large write, so Linux uses the message binding only.
case $(uname -s) in
Linux) platform=linux bindings=${LAB_BINDINGS:-message} ;;
Darwin) platform=macos bindings=${LAB_BINDINGS:-stream message} ;;
*) echo "run.sh: runs on Linux and macOS" >&2; exit 2 ;;
esac

# A data directory of its own, with an app key, so the run leaves nothing in
# the keychain or in the user's config folder. The desktop entry, with its
# deep link scheme, goes there too, not to the user's data folder.
data=$(mktemp -d)
trap 'rm -rf "$data"' EXIT
export XDG_DATA_HOME="$data/share"

bin=${1:-}
# LAB_PORT=1 builds the lab in port mode: the window loads the app over HTTP
# on 127.0.0.1. A copy of the lab next to it, so its replace path still
# works, sets "port": true.
if [ -z "$bin" ] && [ "${LAB_PORT:-}" = 1 ]; then
	copy=$(mktemp -d "$lab/../.lab-port.XXXXXX")
	trap 'rm -rf "$data" "$copy"' EXIT
	cp -R "$lab/." "$copy"
	rm -rf "$copy/dist"
	sed 's/"port": false/"port": true/' "$lab/laravel-pack.json" >"$copy/laravel-pack.json"
	grep -q '"port": true' "$copy/laravel-pack.json"
	lab=$copy
fi
if [ -z "$bin" ]; then
	(cd "$lab/../.." && go build -o "$data/laravel-pack" ./cmd/laravel-pack)
	(cd "$lab" && "$data/laravel-pack" build --platform "$platform" >/dev/null)
	bin=$(ls -d "$lab"/dist/laravel-pack-lab-*-"$platform"-* | head -n 1)
	# The binary target is a folder that holds the binary and the assets
	# folder, unless the binary embeds the assets.
	if [ -d "$bin" ]; then
		bin=$bin/laravel-pack-lab
	fi
fi
printf 'APP_KEY=base64:%s\n' "$(head -c 32 /dev/urandom | base64)" >"$data/.env"
log="$data/storage/logs/lab.log"

# Two starts at least, so the second can check the session of the first.
set -- $bindings
if [ "$#" -eq 1 ]; then
	bindings="$1 $1"
fi

status=0
for binding in $bindings; do
	rm -f "$log"
	APP_BASE_PATH="$data" LARAVEL_PACK_BINDING=$binding "$bin" &
	pid=$!
	waited=0
	until grep -q '"name":"suite done"' "$log" 2>/dev/null; do
		waited=$((waited + 1))
		if [ "$waited" -gt 180 ]; then
			echo "run.sh: the $binding suite did not end in 180 seconds" >&2
			status=1
			break
		fi
		sleep 1
	done
	kill -TERM "$pid" 2>/dev/null || true
	wait "$pid" || true

	echo "== $binding binding"
	cat "$log" 2>/dev/null || true
	if grep -q '"pass":false' "$log" 2>/dev/null; then
		status=1
	fi
done

# The second start has the session of the first: the jar saved the session
# cookie, sealed, and opened it again.
if ! grep -q '"name":"remember across starts".*an earlier start' "$log" 2>/dev/null; then
	echo "run.sh: the second start lost the session of the first" >&2
	status=1
fi
# A deep link that starts the app opens the window on its path. A deep link to
# the open app goes from the later copy to the first one, which loads it.
rm -f "$log"
APP_BASE_PATH="$data" "$bin" "laravel-pack-lab://lab/linked?from=start" &
pid=$!
waited=0
until grep -q '"deep link","from":"start"' "$log" 2>/dev/null; do
	waited=$((waited + 1))
	if [ "$waited" -gt 60 ]; then break; fi
	sleep 1
done
# The later copy runs in the background: when it can't reach the first one,
# it opens a window of its own and does not end.
APP_BASE_PATH="$data" "$bin" "laravel-pack-lab://lab/linked?from=later" &
later=$!
waited=0
until grep -q '"deep link","from":"later"' "$log" 2>/dev/null; do
	waited=$((waited + 1))
	if [ "$waited" -gt 30 ]; then break; fi
	sleep 1
done
kill -TERM "$later" 2>/dev/null || true
wait "$later" || true
kill -TERM "$pid" 2>/dev/null || true
wait "$pid" || true
echo "== deep links"
cat "$log" 2>/dev/null || true
for from in start later; do
	if ! grep -q "\"deep link\",\"from\":\"$from\"" "$log" 2>/dev/null; then
		echo "run.sh: the deep link from the $from did not load in the window" >&2
		status=1
	fi
done
exit "$status"
