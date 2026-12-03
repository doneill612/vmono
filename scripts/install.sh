#!/bin/sh
# vmono installer for macOS and Linux.
#
#   curl -fsSL https://github.com/doneill612/vmono/releases/latest/download/install.sh | sh
#   curl -fsSL https://github.com/doneill612/vmono/releases/latest/download/install.sh | sh -s v0.1.0
#
# Downloads the release archive for this OS and CPU, verifies it against the
# release's checksums.txt, and installs the vmono binary. Everything it prints
# goes to stderr. scripts/install-preview.sh in the repository shows that output
# against a mock release.
#
# Environment:
#   VMONO_VERSION        release tag to install, e.g. v0.1.0 (default: latest)
#   VMONO_INSTALL_DIR    where to put the binary (default: $HOME/.local/bin)
#   VMONO_DOWNLOAD_BASE  releases URL to download from
#                        (default: https://github.com/doneill612/vmono/releases)

set -eu

# setup_style sets the color and glyph variables. Color, the spinner and the
# progress bar are used only when stderr is a terminal, NO_COLOR is unset and
# TERM is not dumb, so CI logs and redirected output stay plain. The glyphs are
# ASCII unless the locale is UTF-8.
setup_style() {
	interactive=0
	accent="" badge="" bold="" ok="" warn="" err="" dim="" reset=""
	if [ -t 2 ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-}" != dumb ]; then
		interactive=1
		esc="$(printf '\033')"
		accent="${esc}[38;5;38m" # cyan, close to the vmono TUI's accent
		badge="${esc}[1;38;5;16;48;5;38m"
		bold="${esc}[1m"
		ok="${esc}[32m"
		warn="${esc}[33m"
		err="${esc}[31m"
		dim="${esc}[2m"
		reset="${esc}[0m"
	fi
	case "${LC_ALL:-${LC_CTYPE:-${LANG:-}}}" in
	*[Uu][Tt][Ff]-8* | *[Uu][Tt][Ff]8*)
		g_ok="✓" g_fail="✗" g_sep="·"
		spin_frames="⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏"
		bar_full="█" bar_empty="░"
		rule="──────────────────────────────"
		;;
	*)
		g_ok="+" g_fail="x" g_sep="-"
		spin_frames="- \\ | /"
		bar_full="#" bar_empty="-"
		rule="------------------------------"
		;;
	esac
}

# header prints the title block naming the version $1 being installed.
header() {
	printf '\n  %s vmono %s %sinstaller %s %s%s\n' \
		"$badge" "$reset" "$dim" "$g_sep" "$1" "$reset" >&2
	printf '  %s%s%s\n\n' "$dim" "$rule" "$reset" >&2
}

# draw redraws the open step's line with the mark $1 and the text $2. Line
# wrapping is off while it prints, so a narrow terminal cuts the line short
# instead of leaving a copy of it behind on every redraw.
draw() {
	printf '\r\033[?7l  %s%s%s %-10s %s\033[K\033[?7h' \
		"$accent" "$1" "$reset" "$step_label" "$2" >&2
}

# step_begin opens a step named $1. On a terminal it hides the cursor and shows
# the step as running; step_end or die then replaces that line.
step_begin() {
	step_label="$1"
	if [ "$interactive" = 1 ]; then
		printf '\033[?25l' >&2
		draw "${spin_frames%% *}" ""
	fi
}

# close_step ends the open step's line with the color $1, the mark $2 and the
# detail $3.
close_step() {
	[ "$interactive" = 0 ] || printf '\r\033[K' >&2
	printf '  %s%s%s %-10s %s\n' "$1" "$2" "$reset" "$step_label" "$3" >&2
	step_label=""
}

# step_end marks the open step as done, with the detail $1.
step_end() {
	close_step "$ok" "$g_ok" "$1"
}

# note prints a non-fatal warning $1, followed by the line $2 when given.
note() {
	printf '\n  %s!%s %s\n' "$warn" "$reset" "$1" >&2
	[ -z "${2:-}" ] || printf '      %s%s%s\n' "$dim" "$2" "$reset" >&2
}

# die marks the open step, if any, as failed, prints the error $1 followed by
# the output $2 of the command that failed, and exits.
die() {
	[ -z "$step_label" ] || close_step "$err" "$g_fail" ""
	printf '    %serror:%s %s\n' "$err" "$reset" "$1" >&2
	[ -z "${2:-}" ] || printf '%s\n' "$2" | sed 's/^/    /' >&2
	exit 1
}

# attempt runs the command after $1, and dies with the message $1 and the
# command's error output when it fails.
attempt() {
	message="$1"
	shift
	"$@" 2>"$tmp/log" || die "$message" "$(cat "$tmp/log")"
}

# have reports whether a command is available.
have() {
	command -v "$1" >/dev/null 2>&1
}

# fetch replaces the shell with curl, or wget when curl is missing, downloading
# URL $1 to file $2. curl also writes the response headers to file $3. It must
# be run in the background or a subshell; because of the exec, the process ID of
# a background fetch is the downloader's own, which cleanup can kill.
fetch() {
	if have curl; then
		exec curl -fsSL --retry 3 -D "$3" -o "$2" "$1"
	fi
	exec wget -q -O "$2" "$1"
}

# content_length prints the size announced by the last successful response in
# the header file $1, or 0 when none is known yet. Redirects are skipped.
content_length() {
	[ -f "$1" ] || {
		echo 0
		return
	}
	awk 'BEGIN { ok = 1 }
		/^HTTP\// { ok = ($2 ~ /^2/); n = 0 }
		ok && tolower($1) == "content-length:" { n = $2 }
		END { printf "%d\n", n }' "$1"
}

# size_of prints the size of file $1 in bytes, or 0 when it does not exist.
size_of() {
	if [ -f "$1" ]; then
		echo $(($(wc -c <"$1")))
	else
		echo 0
	fi
}

# human_size prints the byte count $1 in KB or MB.
human_size() {
	awk -v n="$1" 'BEGIN {
		if (n < 1048576) printf "%.0f KB", n / 1024
		else printf "%.1f MB", n / 1048576
	}'
}

# progress_bar sets bar to a 24-cell bar filled to $1 percent, shading from blue
# to cyan.
progress_bar() {
	bar=""
	cell=0
	while [ "$cell" -lt 24 ]; do
		if [ "$cell" -lt $(($1 * 24 / 100)) ]; then
			case $((cell / 4)) in
			0) shade=27 ;;
			1) shade=33 ;;
			2) shade=39 ;;
			3) shade=38 ;;
			4) shade=44 ;;
			*) shade=45 ;;
			esac
			bar="$bar${esc}[38;5;${shade}m$bar_full"
		else
			bar="$bar$reset$dim$bar_empty"
		fi
		cell=$((cell + 1))
	done
	bar="$bar$reset"
}

# watch_download redraws the open step until the background download of file $1
# ends: a progress bar when the size is known from the headers, and otherwise
# the bytes received so far.
watch_download() {
	frames="$spin_frames"
	while kill -0 "$fetch_pid" 2>/dev/null; do
		frame="${frames%% *}"
		frames="${frames#* } $frame"
		total="$(content_length "$tmp/headers")"
		got="$(size_of "$1")"
		if [ "$total" -gt 0 ]; then
			percent="$(awk -v g="$got" -v t="$total" 'BEGIN { p = int(g * 100 / t); print (p > 100 ? 100 : p) }')"
			progress_bar "$percent"
			sizes="$(awk -v g="$got" -v t="$total" 'BEGIN { printf "%.1f/%.1f MB", g / 1048576, t / 1048576 }')"
			draw "$frame" "$bar $(printf '%3s%%' "$percent")  $dim$sizes$reset"
		elif [ "$got" -gt 0 ]; then
			draw "$frame" "$dim$(human_size "$got")$reset"
		else
			draw "$frame" ""
		fi
		sleep 0.1 2>/dev/null || sleep 1
	done
}

# download fetches URL $1 to file $2, showing its progress on a terminal when $3
# is "progress", and dies when it fails.
download() {
	rm -f "$tmp/headers"
	fetch "$1" "$2" "$tmp/headers" 2>"$tmp/log" &
	fetch_pid=$!
	if [ "${3:-}" = progress ] && [ "$interactive" = 1 ]; then
		watch_download "$2"
	fi
	status=0
	wait "$fetch_pid" || status=$?
	fetch_pid=""
	[ "$status" = 0 ] || die "download failed: $1" "$(cat "$tmp/log")"
}

# cleanup runs on exit, interrupted or not. It stops a download still running,
# gives the terminal its line wrapping and cursor back, and removes the
# temporary folder.
cleanup() {
	[ -z "$fetch_pid" ] || kill "$fetch_pid" 2>/dev/null || true
	if [ "$interactive" = 1 ]; then
		[ -z "$step_label" ] || printf '\r\033[K' >&2
		printf '\033[?7h\033[?25h' >&2
	fi
	[ -z "$tmp" ] || rm -rf "$tmp"
}

# sha256_of prints the SHA-256 of file $1.
sha256_of() {
	if have sha256sum; then
		sha256sum "$1" | cut -d ' ' -f 1
	elif have shasum; then
		shasum -a 256 "$1" | cut -d ' ' -f 1
	else
		die "need sha256sum or shasum to verify the download"
	fi
}

# detect_os prints the release OS name for this machine.
detect_os() {
	case "$(uname -s)" in
	Darwin) echo darwin ;;
	Linux) echo linux ;;
	*) die "unsupported OS $(uname -s); on Windows use install.ps1" ;;
	esac
}

# detect_arch prints the release architecture name for this machine.
detect_arch() {
	case "$(uname -m)" in
	x86_64 | amd64) echo amd64 ;;
	arm64 | aarch64) echo arm64 ;;
	*) die "unsupported architecture $(uname -m)" ;;
	esac
}

# tilde prints the path $1 with a leading home folder written as ~.
tilde() {
	case "$1" in
	"$HOME"/*) printf '~%s\n' "${1#"$HOME"}" ;;
	*) printf '%s\n' "$1" ;;
	esac
}

# path_note warns that the folder $1 is not on PATH and shows the line that adds
# it.
path_note() {
	entry="$1"
	case "$1" in
	"$HOME"/*) entry="\$HOME${1#"$HOME"}" ;;
	esac
	note "$(tilde "$1") is not on your PATH. Add it to your shell profile:" \
		"export PATH=\"$entry:\$PATH\""
}

# main installs vmono. Everything runs from this function, called on the last
# line, so a download cut off partway through never executes half a script.
main() {
	setup_style
	step_label="" fetch_pid="" tmp=""
	trap cleanup EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM

	version="${1:-${VMONO_VERSION:-latest}}"
	install_dir="${VMONO_INSTALL_DIR:-$HOME/.local/bin}"
	base="${VMONO_DOWNLOAD_BASE:-https://github.com/doneill612/vmono/releases}"
	base="${base%/}"
	if [ "$version" = latest ]; then
		url_dir="$base/latest/download"
	else
		url_dir="$base/download/$version"
	fi

	header "$version"

	step_begin platform
	os="$(detect_os)"
	arch="$(detect_arch)"
	step_end "$os/$arch"

	archive="vmono_${os}_${arch}.tar.gz"
	step_begin download
	have curl || have wget || die "need curl or wget"
	tmp="$(mktemp -d)"
	download "$url_dir/$archive" "$tmp/$archive" progress
	download "$url_dir/checksums.txt" "$tmp/checksums.txt"
	step_end "$archive  $dim$(human_size "$(size_of "$tmp/$archive")")$reset"

	step_begin verify
	want="$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")"
	[ -n "$want" ] || die "$archive is not listed in checksums.txt"
	got="$(sha256_of "$tmp/$archive")"
	[ "$want" = "$got" ] || die "checksum mismatch for $archive (expected $want, got $got)"
	step_end "sha256 $(printf '%s' "$got" | cut -c 1-12)"

	step_begin install
	attempt "could not extract $archive" tar -xzf "$tmp/$archive" -C "$tmp" vmono
	attempt "could not create $install_dir" mkdir -p "$install_dir"
	attempt "could not install to $install_dir" install -m 0755 "$tmp/vmono" "$install_dir/vmono"
	if [ "$os" = darwin ]; then
		xattr -d com.apple.quarantine "$install_dir/vmono" 2>/dev/null || true
	fi
	installed="$("$install_dir/vmono" --version 2>"$tmp/log")" ||
		die "the installed vmono did not run" "$(cat "$tmp/log")"
	installed="${installed##* }" # --version prints "vmono (0.1.0)"
	installed="${installed#(}"
	installed="${installed%)}"
	step_end "$(tilde "$install_dir/vmono")"

	printf '\n  vmono %s%s%s%s is ready. Run %svmono%s to start.\n' \
		"$bold" "$accent" "$installed" "$reset" "$bold" "$reset" >&2
	case ":$PATH:" in
	*":$install_dir:"*) ;;
	*) path_note "$install_dir" ;;
	esac
	have git || note "git 2.30 or newer is required and was not found."
	printf '\n' >&2
}

main "$@"
