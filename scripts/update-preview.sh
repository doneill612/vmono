#!/bin/sh
# Previews `vmono update` and auto-update on macOS or Linux against a mock
# releases page, so their output can be checked by eye without publishing a
# release or replacing your vmono.
#
#   scripts/update-preview.sh [--rate RATE] [scenario...]
#
# With no scenario it runs happy. RATE is the mock download speed in bytes per
# second, with an optional K or M suffix (default: 1M).
#
# Scenarios:
#   happy      a slow update to the latest release; press Ctrl-C during it to
#              check that the terminal is left clean
#   downgrade  the same, back to a release named as an argument
#   check      --check, when there is an update
#   current    an update when there is none
#   mismatch   an archive that fails its checksum (the update must fail)
#   missing    a release without its files (the update must fail)
#   nocolor    NO_COLOR is set
#   ascii      a locale that is not UTF-8
#   plain      stderr is not a terminal, as in CI
#   real       an update to the latest release on GitHub; needs the network
#   auto       auto_update on: vmono updates, restarts and opens the TUI;
#              press q to quit it
#   auto-fail  the same with a release that fails its checksum: the TUI opens
#              on the old version and says why
#   auto-offline
#              the same with no releases page to reach: the TUI just opens
#   all        every scenario that neither opens the TUI nor needs the network
#
# It builds vmono from this working tree twice, as releases 0.0.1 and 9.9.9, and
# runs a copy in a temporary folder that is removed on exit, with its own
# config, state and packages folders. The mock releases page is served by
# scripts/mockreleases on a local port while the script runs.

set -eu

# usage prints the comment block at the top of this file.
usage() {
	awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$1"
}

# die prints an error and exits.
die() {
	printf 'update-preview: %s\n' "$*" >&2
	exit 1
}

# bytes_of prints the number of bytes in a size such as 500, 300K or 3M.
bytes_of() {
	case "$1" in
	*[Kk]) n="${1%?}" unit=1024 ;;
	*[Mm]) n="${1%?}" unit=1048576 ;;
	*) n="$1" unit=1 ;;
	esac
	case "$n" in
	'' | *[!0-9]*) die "bad rate $1" ;;
	esac
	[ "$n" -gt 0 ] || die "bad rate $1"
	echo $((n * unit))
}

# build_vmono builds vmono as the release with version $1 into $mock/build/$1.
build_vmono() {
	go build -trimpath -ldflags "-s -w \
		-X github.com/doneill612/vmono/internal/buildinfo.version=$1 \
		-X github.com/doneill612/vmono/internal/buildinfo.channel=release" \
		-o "$mock/build/$1/vmono" ./cmd/vmono
}

# build_mock builds both versions of vmono and lays out three releases pages
# under $mock/pages: rel, which updates cleanly, rel-bad, whose archive does not
# match its checksum, and empty, which names a release but has no files.
build_mock() {
	printf 'building a mock release...\n' >&2
	archive="vmono_$(go env GOOS)_$(go env GOARCH).tar.gz"
	latest="$mock/pages/rel/download/v9.9.9"
	mkdir -p "$latest" "$mock/pages/rel/download/v0.1.0" \
		"$mock/pages/rel-bad/download/v9.9.9" "$mock/pages/empty" "$mock/bin"
	build_vmono 0.0.1
	build_vmono 9.9.9
	tar -czf "$latest/$archive" -C "$mock/build/9.9.9" vmono
	if command -v sha256sum >/dev/null 2>&1; then
		(cd "$latest" && sha256sum "$archive" >checksums.txt)
	else
		(cd "$latest" && shasum -a 256 "$archive" >checksums.txt)
	fi
	cp "$latest/$archive" "$latest/checksums.txt" "$mock/pages/rel/download/v0.1.0/"
	cp "$latest/$archive" "$latest/checksums.txt" "$mock/pages/rel-bad/download/v9.9.9/"
	echo corrupt >>"$mock/pages/rel-bad/download/v9.9.9/$archive"
	go build -o "$mock/build/mockreleases" ./scripts/mockreleases
}

# start_server serves the mock pages in the background and sets server to its
# address.
start_server() {
	"$mock/build/mockreleases" -dir "$mock/pages" -latest v9.9.9 >"$mock/address" &
	server_pid=$!
	tries=0
	while [ ! -s "$mock/address" ]; do
		kill -0 "$server_pid" 2>/dev/null || die "the mock releases server stopped"
		tries=$((tries + 1))
		[ "$tries" -lt 100 ] || die "the mock releases server did not start"
		sleep 0.1 2>/dev/null || sleep 1
	done
	server="$(cat "$mock/address")"
}

# cleanup stops the server and removes the temporary folder.
cleanup() {
	[ -z "$server_pid" ] || kill "$server_pid" 2>/dev/null || true
	rm -rf "$mock"
}

# install_copy puts a fresh copy of vmono version $1 where the scenarios run it.
# The old file is removed first, since macOS can refuse to run a binary written
# over one it has run.
install_copy() {
	rm -f "$mock/bin/vmono"
	cp "$mock/build/$1/vmono" "$mock/bin/vmono"
}

# mock_update runs `vmono update` with the remaining arguments against the mock
# page $1, downloading at $speed bytes per second.
mock_update() {
	page="$1"
	shift
	VMONO_DOWNLOAD_BASE="$server/$speed/$page" "$mock/bin/vmono" update "$@"
}

# auto_update runs vmono with auto_update on against the releases page at $1,
# which opens the TUI. It is skipped without a terminal to open it in.
auto_update() {
	if [ ! -t 0 ] || [ ! -t 1 ]; then
		printf 'skipped: needs a terminal\n' >&2
		return 0
	fi
	# A remembered check or failure from an earlier scenario would decide this one.
	rm -rf "$VMONO_STATE_DIR" "$VMONO_CONFIG_DIR"
	mkdir -p "$VMONO_CONFIG_DIR"
	printf 'package_root = "%s"\nauto_update = true\n' "$mock/packages" >"$VMONO_CONFIG_DIR/config.toml"
	VMONO_DOWNLOAD_BASE="$1" "$mock/bin/vmono"
}

# run_scenario runs one scenario and records a failure when vmono's exit status
# is not the one the scenario expects.
run_scenario() {
	name="$1"
	printf '\n-- scenario: %s --\n' "$name" >&2
	speed="$rate"
	expect=0
	status=0
	install_copy 0.0.1
	case "$name" in
	happy) mock_update rel || status=$? ;;
	downgrade)
		install_copy 9.9.9
		mock_update rel v0.1.0 || status=$?
		;;
	check) mock_update rel --check || status=$? ;;
	current)
		install_copy 9.9.9
		mock_update rel || status=$?
		;;
	mismatch)
		expect=1 speed=0
		mock_update rel-bad || status=$?
		;;
	missing)
		expect=1 speed=0
		mock_update empty || status=$?
		;;
	nocolor)
		speed=0
		(
			export NO_COLOR=1
			mock_update rel
		) || status=$?
		;;
	ascii)
		(
			export LC_ALL=C LANG=C
			mock_update rel
		) || status=$?
		;;
	plain)
		speed=0
		{
			mock_update rel 2>&1 || echo $? >"$mock/status"
		} | cat
		if [ -f "$mock/status" ]; then
			status="$(cat "$mock/status")"
			rm "$mock/status"
		fi
		;;
	real) "$mock/bin/vmono" update || status=$? ;;
	auto) auto_update "$server/$speed/rel" || status=$? ;;
	auto-fail)
		speed=0
		auto_update "$server/$speed/rel-bad" || status=$?
		;;
	auto-offline) auto_update "http://127.0.0.1:1/releases" || status=$? ;;
	esac
	[ "$status" = 0 ] || status=1
	if [ "$status" != "$expect" ]; then
		printf 'update-preview: %s: expected exit status %s, got %s\n' "$name" "$expect" "$status" >&2
		failed=1
	fi
}

# main parses the arguments, builds the mock releases and runs the scenarios.
main() {
	self="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
	rate="$(bytes_of 1M)"
	scenarios=""
	while [ $# -gt 0 ]; do
		case "$1" in
		-h | --help)
			usage "$self"
			return 0
			;;
		--rate)
			[ $# -ge 2 ] || die "--rate needs a value"
			rate="$(bytes_of "$2")"
			shift
			;;
		happy | downgrade | check | current | mismatch | missing | nocolor | ascii | plain | real | auto | auto-fail | auto-offline)
			scenarios="$scenarios $1"
			;;
		all) scenarios="$scenarios happy downgrade check current mismatch missing nocolor ascii plain" ;;
		*) die "unknown argument $1; see --help" ;;
		esac
		shift
	done

	cd "$(dirname "$self")/.."
	# What a vmono session sets would point the preview at your own packages.
	unset VMONO_DOWNLOAD_BASE NO_COLOR VMONO_PACKAGE VMONO_ROOT VMONO_PACKAGE_ROOT VMONO_SOURCE_ROOTS \
		VMONO_LAUNCHER VMONO_AUTO_UPDATE VMONO_AUTO_UPDATED VMONO_CHECK_FOR_UPDATES
	mock="$(mktemp -d)"
	server_pid=""
	trap cleanup EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
	export VMONO_STATE_DIR="$mock/state" VMONO_CONFIG_DIR="$mock/config"
	build_mock
	start_server

	failed=0
	for scenario in ${scenarios:-happy}; do
		run_scenario "$scenario"
	done
	return "$failed"
}

main "$@"
