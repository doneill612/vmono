#!/bin/sh
# Previews install.sh on macOS or Linux against a mock release, so its output
# can be checked by eye without publishing a release or installing anything.
#
#   scripts/install-preview.sh [--rate RATE] [scenario...]
#
# With no scenario it runs happy. RATE is the mock download speed in bytes per
# second, with an optional K or M suffix (default: 1M).
#
# Scenarios:
#   happy     a slow download of the latest release; press Ctrl-C during it to
#             check that the terminal is left clean
#   pinned    the same, for a version passed as an argument
#   mismatch  an archive that fails its checksum (the install must fail)
#   missing   a release that is not there (the install must fail)
#   nocolor   NO_COLOR is set
#   ascii     a locale that is not UTF-8
#   plain     stderr is not a terminal, as in CI
#   dash      happy, run by dash; skipped when dash is missing
#   real      the latest release from GitHub; needs the network
#   all       every scenario except real
#
# Everything is built and installed inside a temporary folder that is removed on
# exit. Slow downloads come from a stand-in for curl, put first on PATH, since
# curl does not limit the speed of file:// URLs. The real scenario uses the
# system's curl.

set -eu

# usage prints the comment block at the top of this file.
usage() {
	awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$1"
}

# die prints an error and exits.
die() {
	printf 'install-preview: %s\n' "$*" >&2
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

# write_curl_stand_in writes a curl replacement to $1 that copies file:// URLs a
# tenth of $PREVIEW_RATE bytes at a time, ten times a second. Like curl, it
# writes a Content-Length line to the -D file and exits 37 for a missing file.
write_curl_stand_in() {
	cat >"$1" <<'EOF'
#!/bin/sh
out="" headers="" url=""
while [ $# -gt 0 ]; do
	case "$1" in
	-o) out="$2" && shift ;;
	-D) headers="$2" && shift ;;
	--retry) shift ;;
	-*) ;;
	*) url="$1" ;;
	esac
	shift
done
src="${url#file://}"
if [ ! -f "$src" ]; then
	echo "curl: (37) Couldn't open file $src" >&2
	exit 37
fi
size=$(($(wc -c <"$src")))
[ -z "$headers" ] || printf 'Content-Length: %s\r\n' "$size" >"$headers"
chunk=$((PREVIEW_RATE / 10 + 1))
: >"$out"
i=0
while [ $((i * chunk)) -lt "$size" ]; do
	dd if="$src" bs="$chunk" skip="$i" count=1 2>/dev/null >>"$out"
	i=$((i + 1))
	sleep 0.1
done
EOF
	chmod +x "$1"
}

# build_mock builds vmono, versioned 9.9.9 as a release would be, and lays out
# two releases pages under $mock: rel, which installs cleanly, and rel-bad, whose
# archive does not match its checksum.
build_mock() {
	case "$(uname -s)" in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) die "unsupported OS $(uname -s)" ;;
	esac
	case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) die "unsupported architecture $(uname -m)" ;;
	esac
	archive="vmono_${os}_${arch}.tar.gz"

	printf 'building a mock release...\n' >&2
	mkdir -p "$mock/build" "$mock/shim" "$mock/empty" \
		"$mock/rel/latest/download" "$mock/rel/download/v9.9.9" "$mock/rel-bad/latest/download"
	go build -trimpath -ldflags "-X github.com/doneill612/vmono/internal/buildinfo.version=9.9.9" \
		-o "$mock/build/vmono" ./cmd/vmono
	latest="$mock/rel/latest/download"
	tar -czf "$latest/$archive" -C "$mock/build" vmono
	if command -v sha256sum >/dev/null 2>&1; then
		(cd "$latest" && sha256sum "$archive" >checksums.txt)
	else
		(cd "$latest" && shasum -a 256 "$archive" >checksums.txt)
	fi
	cp "$latest/$archive" "$latest/checksums.txt" "$mock/rel/download/v9.9.9/"
	cp "$latest/$archive" "$latest/checksums.txt" "$mock/rel-bad/latest/download/"
	echo corrupt >>"$mock/rel-bad/latest/download/$archive"
	write_curl_stand_in "$mock/shim/curl"
	# macOS delays the first run of a new executable, so that happens here
	# rather than in the first scenario's download.
	PREVIEW_RATE="$unlimited" "$mock/shim/curl" -o /dev/null "file://$latest/checksums.txt"
}

# mock_install runs install.sh with shell $1 against the releases page in
# $mock/$2, passing it the remaining arguments.
mock_install() {
	shell="$1" releases="$2"
	shift 2
	PATH="$mock/shim:$PATH" PREVIEW_RATE="$speed" \
		VMONO_DOWNLOAD_BASE="file://$mock/$releases" VMONO_INSTALL_DIR="$mock/bin" \
		"$shell" scripts/install.sh "$@"
}

# run_scenario runs one scenario and records a failure when the installer's exit
# status is not the one the scenario expects.
run_scenario() {
	name="$1"
	printf '\n-- scenario: %s --\n' "$name" >&2
	speed="$rate"
	expect=0
	status=0
	case "$name" in
	happy) mock_install sh rel || status=$? ;;
	pinned) mock_install sh rel v9.9.9 || status=$? ;;
	mismatch)
		expect=1 speed="$unlimited"
		mock_install sh rel-bad || status=$?
		;;
	missing)
		expect=1 speed="$unlimited"
		mock_install sh empty || status=$?
		;;
	nocolor)
		speed="$unlimited"
		(
			export NO_COLOR=1
			mock_install sh rel
		) || status=$?
		;;
	ascii)
		(
			export LC_ALL=C LANG=C
			mock_install sh rel
		) || status=$?
		;;
	plain)
		speed="$unlimited"
		{
			mock_install sh rel 2>&1 || echo $? >"$mock/status"
		} | cat
		if [ -f "$mock/status" ]; then
			status="$(cat "$mock/status")"
			rm "$mock/status"
		fi
		;;
	dash)
		if ! command -v dash >/dev/null 2>&1; then
			printf 'skipped: dash is not installed\n' >&2
			return 0
		fi
		mock_install dash rel || status=$?
		;;
	real)
		VMONO_INSTALL_DIR="$mock/real-bin" sh scripts/install.sh || status=$?
		;;
	esac
	[ "$status" = 0 ] || status=1
	if [ "$status" != "$expect" ]; then
		printf 'install-preview: %s: expected exit status %s, got %s\n' "$name" "$expect" "$status" >&2
		failed=1
	fi
}

# main parses the arguments, builds the mock release and runs the scenarios.
main() {
	self="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
	rate="$(bytes_of 1M)"
	unlimited="$(bytes_of 1000M)"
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
		happy | pinned | mismatch | missing | nocolor | ascii | plain | dash | real) scenarios="$scenarios $1" ;;
		all) scenarios="$scenarios happy pinned mismatch missing nocolor ascii plain dash" ;;
		*) die "unknown argument $1; see --help" ;;
		esac
		shift
	done

	cd "$(dirname "$self")/.."
	unset VMONO_VERSION VMONO_DOWNLOAD_BASE NO_COLOR
	mock="$(mktemp -d)"
	trap 'rm -rf "$mock"' EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
	build_mock

	failed=0
	for scenario in ${scenarios:-happy}; do
		run_scenario "$scenario"
	done
	return "$failed"
}

main "$@"
