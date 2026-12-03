# vmono installer for Windows.
#
#   irm https://github.com/doneill612/vmono/releases/latest/download/install.ps1 | iex
#
# Downloads the release archive for this CPU, verifies it against the
# release's checksums.txt, installs vmono.exe, and adds its folder to the
# user PATH.
#
# Environment:
#   VMONO_VERSION        release tag to install, e.g. v0.1.0 (default: latest)
#   VMONO_INSTALL_DIR    where to put vmono.exe
#                        (default: %LOCALAPPDATA%\Programs\vmono\bin)
#   VMONO_DOWNLOAD_BASE  releases URL to download from
#                        (default: https://github.com/doneill612/vmono/releases)
#
# This file must stay pure ASCII: Windows PowerShell 5.1 can misread other
# characters in a script fetched with irm, so symbols are built from their
# code points.

# Install-Vmono installs vmono. Everything runs inside this function, called on
# the last line, so a download cut off partway through never executes half a
# script.
function Install-Vmono {
    $ErrorActionPreference = 'Stop'
    # Expand-Archive and other cmdlets draw their own progress bars, which would
    # break up the step lines below.
    $ProgressPreference = 'SilentlyContinue'

    # Color, the spinner and the progress bar are used only in a console that is
    # not redirected, with NO_COLOR unset.
    $interactive = $Host.Name -eq 'ConsoleHost' -and -not [Console]::IsOutputRedirected -and -not $env:NO_COLOR
    $unicode = [bool]$env:WT_SESSION -or [Console]::OutputEncoding.CodePage -eq 65001 -or $PSVersionTable.PSVersion.Major -ge 7
    if ($unicode) {
        $glyph = @{ Ok = [string][char]0x2713; Fail = [string][char]0x2717; Sep = [string][char]0x00B7
            Full = [string][char]0x2588; Empty = [string][char]0x2591; Rule = [string][char]0x2500 }
    }
    else {
        $glyph = @{ Ok = '+'; Fail = 'x'; Sep = '-'; Full = '#'; Empty = '-'; Rule = '-' }
    }
    # The braille spinner needs a font that older consoles lack, so it is used
    # only in Windows Terminal.
    $spinner = if ($env:WT_SESSION) {
        0x280B, 0x2819, 0x2839, 0x2838, 0x283C, 0x2834, 0x2826, 0x2827, 0x2807, 0x280F | ForEach-Object { [string][char]$_ }
    }
    else { '-', '\', '|', '/' }
    # The open step's name, the spinner's position, and how much of the current
    # line has been written and was written last time.
    $state = @{ Step = ''; Tick = 0; Written = 0; Drawn = 0 }

    # Write-Part adds text to the current line, in a color when interactive.
    function Write-Part([string]$Text, [string]$Color) {
        if ($interactive -and $Color) { Write-Host $Text -ForegroundColor $Color -NoNewline }
        else { Write-Host $Text -NoNewline }
        $state.Written += $Text.Length
    }

    # Start-Line begins a line, over the one last drawn when interactive.
    function Start-Line {
        if ($interactive) { Write-Host "`r" -NoNewline }
        $state.Written = 0
    }

    # Complete-Line blanks whatever is left of a longer line drawn before. With
    # -Keep the line stays open to be drawn over; otherwise it ends.
    function Complete-Line([switch]$Keep) {
        if ($state.Drawn -gt $state.Written) { Write-Host (' ' * ($state.Drawn - $state.Written)) -NoNewline }
        if ($Keep) { $state.Drawn = $state.Written }
        else {
            $state.Drawn = 0
            Write-Host ''
        }
    }

    # Write-Header prints the title block naming the version being installed.
    function Write-Header([string]$Version) {
        Write-Host ''
        Write-Host '  ' -NoNewline
        if ($interactive) { Write-Host ' vmono ' -BackgroundColor DarkCyan -ForegroundColor Black -NoNewline }
        else { Write-Host ' vmono ' -NoNewline }
        Write-Part " installer $($glyph.Sep) $Version" 'DarkGray'
        Write-Host ''
        Write-Host '  ' -NoNewline
        Write-Part ($glyph.Rule * 30) 'DarkGray'
        Write-Host ''
        Write-Host ''
    }

    # Write-StepLine writes the open step's mark and name at the start of a line.
    function Write-StepLine([string]$Mark, [string]$Color) {
        Start-Line
        Write-Part '  '
        Write-Part $Mark $Color
        Write-Part (' {0,-10} ' -f $state.Step)
    }

    # Show-Download redraws the open step during a download: a progress bar when
    # the total size is known, and otherwise the bytes received so far. It does
    # nothing when not interactive.
    function Show-Download([long]$Received, [long]$Total) {
        if (-not $interactive) { return }
        Write-StepLine ($spinner[$state.Tick % $spinner.Count]) 'Cyan'
        $state.Tick++
        if ($Total -gt 0) {
            $percent = [int][Math]::Min(100, [Math]::Floor($Received * 100 / $Total))
            if ([Console]::WindowWidth -ge 64) {
                $filled = [int][Math]::Floor($percent * 24 / 100)
                $colors = 'Blue', 'DarkCyan', 'Cyan'
                for ($i = 0; $i -lt 3; $i++) {
                    $cells = [Math]::Max(0, [Math]::Min(8, $filled - 8 * $i))
                    if ($cells -gt 0) { Write-Part ($glyph.Full * $cells) $colors[$i] }
                }
                if ($filled -lt 24) { Write-Part ($glyph.Empty * (24 - $filled)) 'DarkGray' }
                Write-Part '  '
            }
            Write-Part ('{0,3}%  ' -f $percent)
            Write-Part ('{0:0.0}/{1:0.0} MB' -f ($Received / 1MB), ($Total / 1MB)) 'DarkGray'
        }
        elseif ($Received -gt 0) {
            Write-Part ('{0:0.0} MB' -f ($Received / 1MB)) 'DarkGray'
        }
        Complete-Line -Keep
    }

    # Start-Step opens a step. When interactive it shows the step as running
    # until Complete-Step replaces that line.
    function Start-Step([string]$Name) {
        $state.Step = $Name
        if ($interactive) {
            Write-StepLine $spinner[0] 'Cyan'
            Complete-Line -Keep
        }
    }

    # Complete-Step ends the open step's line with its detail and an optional
    # dimmed remark. -Failed marks the step as failed.
    function Complete-Step([string]$Detail, [string]$Remark, [switch]$Failed) {
        if ($Failed) { Write-StepLine $glyph.Fail 'Red' }
        else { Write-StepLine $glyph.Ok 'Green' }
        Write-Part $Detail
        if ($Remark) { Write-Part "  $Remark" 'DarkGray' }
        Complete-Line
        $state.Step = ''
    }

    # Write-Note prints a non-fatal warning.
    function Write-Note([string]$Message) {
        Write-Host ''
        Write-Part '  '
        Write-Part '!' 'Yellow'
        Write-Part " $Message"
        Write-Host ''
    }

    # Wait-Download waits for a task of the current download, keeping the step
    # line moving and leaving Ctrl+C responsive. It gives up after 100 seconds.
    function Wait-Download($Task, [long]$Received, [long]$Total, [bool]$Draw) {
        $waited = [System.Diagnostics.Stopwatch]::StartNew()
        while (-not $Task.Wait(100)) {
            if ($waited.Elapsed.TotalSeconds -gt 100) { throw 'timed out' }
            if ($Draw) { Show-Download $Received $Total }
        }
        return $Task.Result
    }

    # Save-Url downloads a URL to a file and returns its size in bytes.
    # -ShowProgress draws the download on the open step's line.
    function Save-Url($Client, [string]$Url, [string]$Path, [switch]$ShowProgress) {
        $response = $null
        $file = $null
        try {
            $response = Wait-Download ($Client.GetAsync($Url, [System.Net.Http.HttpCompletionOption]::ResponseHeadersRead)) 0 0 $ShowProgress
            if (-not $response.IsSuccessStatusCode) { throw "$([int]$response.StatusCode) $($response.ReasonPhrase)" }
            $total = [long]$response.Content.Headers.ContentLength
            $stream = Wait-Download ($response.Content.ReadAsStreamAsync()) 0 $total $ShowProgress
            $file = [System.IO.File]::Create($Path)
            $buffer = New-Object byte[] 65536
            $received = [long]0
            $drawn = [System.Diagnostics.Stopwatch]::StartNew()
            while (($count = Wait-Download ($stream.ReadAsync($buffer, 0, $buffer.Length)) $received $total $ShowProgress) -gt 0) {
                $file.Write($buffer, 0, $count)
                $received += $count
                if ($ShowProgress -and $drawn.ElapsedMilliseconds -ge 100) {
                    Show-Download $received $total
                    $drawn.Restart()
                }
            }
            return $received
        }
        catch {
            throw "download failed: $Url ($($_.Exception.GetBaseException().Message))"
        }
        finally {
            if ($file) { $file.Dispose() }
            if ($response) { $response.Dispose() }
        }
    }

    $version = if ($env:VMONO_VERSION) { $env:VMONO_VERSION } else { 'latest' }
    $installDir = if ($env:VMONO_INSTALL_DIR) { $env:VMONO_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\vmono\bin' }
    $base = if ($env:VMONO_DOWNLOAD_BASE) { $env:VMONO_DOWNLOAD_BASE } else { 'https://github.com/doneill612/vmono/releases' }
    $base = $base.TrimEnd('/')
    $urlDir = if ($version -eq 'latest') { "$base/latest/download" } else { "$base/download/$version" }
    $exe = Join-Path $installDir 'vmono.exe'

    $tmp = $null
    $client = $null
    $cursor = $null
    try {
        if ($interactive) {
            $cursor = [Console]::CursorVisible
            [Console]::CursorVisible = $false
        }
        Write-Header $version

        Start-Step 'platform'
        $arch = switch ($env:PROCESSOR_ARCHITECTURE) {
            'AMD64' { 'amd64' }
            'ARM64' { 'arm64' }
            default { throw "unsupported architecture $($env:PROCESSOR_ARCHITECTURE)" }
        }
        Complete-Step "windows/$arch"

        $archive = "vmono_windows_$arch.zip"
        Start-Step 'download'
        $tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("vmono-install-" + [System.Guid]::NewGuid().ToString('N'))
        New-Item -ItemType Directory -Path $tmp | Out-Null
        # Windows PowerShell 5.1 needs the assembly loaded, and older setups that
        # name their protocols may leave out TLS 1.2, which GitHub requires. A
        # value of 0 leaves the choice to the system and is kept.
        Add-Type -AssemblyName System.Net.Http
        if ([int][Net.ServicePointManager]::SecurityProtocol -ne 0) {
            [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
        }
        $client = New-Object System.Net.Http.HttpClient
        $client.DefaultRequestHeaders.UserAgent.ParseAdd('vmono-installer')
        $size = Save-Url $client "$urlDir/$archive" (Join-Path $tmp $archive) -ShowProgress
        Save-Url $client "$urlDir/checksums.txt" (Join-Path $tmp 'checksums.txt') | Out-Null
        Complete-Step $archive ('{0:0.0} MB' -f ($size / 1MB))

        Start-Step 'verify'
        $line = Get-Content (Join-Path $tmp 'checksums.txt') | Where-Object { ($_ -split '\s+')[1] -eq $archive } | Select-Object -First 1
        if (-not $line) { throw "$archive is not listed in checksums.txt" }
        $want = ($line -split '\s+')[0].ToLower()
        $got = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $archive)).Hash.ToLower()
        if ($want -ne $got) { throw "checksum mismatch for $archive (expected $want, got $got)" }
        Complete-Step "sha256 $($got.Substring(0, 12))"

        Start-Step 'install'
        Expand-Archive -Path (Join-Path $tmp $archive) -DestinationPath (Join-Path $tmp 'x') -Force
        New-Item -ItemType Directory -Path $installDir -Force | Out-Null
        Copy-Item (Join-Path $tmp 'x\vmono.exe') $exe -Force
        $installed = (& $exe --version | Out-String).Trim()
        if ($LASTEXITCODE -ne 0) { throw 'the installed vmono did not run' }
        $installedVersion = ($installed -split '\s+')[-1].Trim('(', ')')
        Complete-Step $exe

        Write-Host ''
        Write-Part '  vmono '
        Write-Part $installedVersion 'Cyan'
        Write-Part ' is ready. Run '
        Write-Part 'vmono' 'White'
        Write-Part ' to start.'
        Write-Host ''

        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        $entries = if ($userPath) { $userPath -split ';' } else { @() }
        if ($entries -notcontains $installDir) {
            $newPath = if ($userPath) { "$userPath;$installDir" } else { $installDir }
            [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
            Write-Note "Added $installDir to your PATH. Open a new terminal to use vmono."
        }
        if (-not (Get-Command git -ErrorAction SilentlyContinue)) {
            Write-Note 'git 2.30 or newer is required and was not found.'
        }
        Write-Host ''
    }
    catch {
        # PowerShell prints the error itself once it is thrown again.
        if ($state.Step) { Complete-Step '' -Failed }
        throw
    }
    finally {
        # A step still open here was interrupted, so its line is cleared.
        if ($state.Step -and $interactive) {
            Start-Line
            Complete-Line -Keep
            Start-Line
        }
        if ($null -ne $cursor) { [Console]::CursorVisible = $cursor }
        if ($client) { $client.Dispose() }
        if ($tmp) { Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue }
    }
}

Install-Vmono
