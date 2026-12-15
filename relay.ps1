# SPDX-License-Identifier: MIT
# Copyright (C) 2026 Aditya Salunkhe
# Copyright (C) 2026 Daniel Georg
# The local relay of ivishell.dev, for Windows: wasmdroid's relay.ps1 with another program name, port and site. It
# fetches aaos-relay, one small open-source program (MIT, https://github.com/passenger6/ivishell-relay), into a folder of
# its own, checks its SHA-256 and runs it on this computer only (127.0.0.1), so that the car in the page reaches the
# internet through your own connection and adb on this computer reaches the car. The relay serves the page's site
# only, its adb port takes connections of this computer only, its internet refuses connections to this
# computer, to the private addresses of your network and to other special ranges (the shared address space
# 100.64.0.0/10, multicast, reserved), carries UDP, writes no log, and stops on Ctrl+C.
#
#   irm https://github.com/passenger6/ivishell-relay/releases/latest/download/relay.ps1 | iex
#   $env:AAOS_RELAY_SERVE = 'adb'; irm https://github.com/passenger6/ivishell-relay/releases/latest/download/relay.ps1 | iex      (or internet: one of the two only)
#
# Needs nothing but PowerShell 5.1 (in Windows 10 and 11); no administrator rights, nothing outside its folder (delete
# the folder to remove it). Its only network use is the program's download from this repository's release when the
# folder does not hold it yet, and the program runs only if it has the SHA-256 written below. AAOS_RELAY_DIR: its folder (default ~\.aaos-relay). AAOS_RELAY_PORT: its port
# (default 6002). AAOS_RELAY_ORIGIN: the one page origin it serves (default the site's). AAOS_RELAY_SERVE: what it
# gives the car, internet, adb or both (internet,adb, the default). AAOS_RELAY_ADB_PORT: the adb port (default the
# first free of 5555, 5557 ... 5585).

# One script block, so that nothing it sets stays in your PowerShell session.
& {
	# Native commands report through exit codes: a Stop error preference in your session must not cut them short.
	$ErrorActionPreference = 'Continue'
	# Windows PowerShell's progress bar slows a download many times over.
	$ProgressPreference = 'SilentlyContinue'
	$Port = if ($env:AAOS_RELAY_PORT) { $env:AAOS_RELAY_PORT } else { '6002' }
	$Origin = if ($env:AAOS_RELAY_ORIGIN) { $env:AAOS_RELAY_ORIGIN } else { 'https://ivishell.dev' }
	$Serve = if ($env:AAOS_RELAY_SERVE) { $env:AAOS_RELAY_SERVE } else { 'internet,adb' }
	$AdbPort = if ($env:AAOS_RELAY_ADB_PORT) { $env:AAOS_RELAY_ADB_PORT } else { '0' }
	$From = 'https://github.com/passenger6/ivishell-relay/releases/download/v1.0.0'

	# Each system's program and its SHA-256: SHA256SUMS of build.sh, as is (relay.sh holds the same lines).
	$Sums = @'
29a65bbb62f83886e208355b4b20bfa605a32d1c2539f063790c091368598875  aaos-relay-darwin-amd64
058c2bf2d8f74deca0464201fd0a35c9c6af0921ab2e1185a2b2994aafecd8a9  aaos-relay-darwin-arm64
a66bfa8cde0318af4e00c7c470256a8aa23009067a112714eeebad42c27bd788  aaos-relay-linux-amd64
a5f1232968a7127e9335416f4a08a81b0158412ddd6a0bd030ce4b32b1ce8705  aaos-relay-linux-arm64
a1adef7c463ca3e61281f24ffdea8a6fb0686b568f74eef305b3d679f09c3e73  aaos-relay-windows-amd64.exe
5403fa3d0fced4f13b75703583be8b69c2eac886c266f764fd5e270c12fda881  aaos-relay-windows-arm64.exe
'@

	if ($Port -notmatch '^[1-9][0-9]{0,4}$' -or [int]$Port -gt 65535) {
		Write-Host "AAOS_RELAY_PORT=${Port}: give a port number from 1 to 65535."
		return
	}

	if ($AdbPort -ne '0' -and ($AdbPort -notmatch '^[1-9][0-9]{0,4}$' -or [int]$AdbPort -gt 65535)) {
		Write-Host "AAOS_RELAY_ADB_PORT=${AdbPort}: give a port number from 1 to 65535."
		return
	}
	if ($Serve -notin @('internet,adb', 'adb,internet', 'internet', 'adb')) {
		Write-Host "AAOS_RELAY_SERVE=${Serve}: give internet, adb, or both (internet,adb)."
		return
	}

	# The processor Windows runs on (a 32-bit PowerShell sees its own in PROCESSOR_ARCHITECTURE).
	$Arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
	$Name = switch ($Arch) {
		'AMD64' { 'aaos-relay-windows-amd64.exe' }
		'ARM64' { 'aaos-relay-windows-arm64.exe' }
		default { $null }
	}
	if (-not $Name) {
		Write-Host "The relay runs on 64-bit Windows (x64 or ARM64); this computer is $Arch. On macOS or Linux, run in a terminal: curl -fsSL https://github.com/passenger6/ivishell-relay/releases/latest/download/relay.sh | sh"
		return
	}
	$Sum = $null
	foreach ($line in $Sums -split '\r?\n') {
		$f = $line -split '\s+'
		if ($f.Count -eq 2 -and $f[1] -eq $Name) { $Sum = $f[0] }
	}
	if (-not $Sum) { Write-Host "This script names no relay for $Name."; return }

	$Dir = if ($env:AAOS_RELAY_DIR) { $env:AAOS_RELAY_DIR } else { Join-Path $HOME '.aaos-relay' }
	$Dir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Dir)
	$Relay = Join-Path $Dir $Name
	$Part = "$Relay.part"
	function Get-Sha256($File) {
		if (-not (Test-Path -LiteralPath $File -PathType Leaf)) { return '' }
		(Get-FileHash -LiteralPath $File -Algorithm SHA256).Hash.ToLowerInvariant()
	}
	if ((Get-Sha256 $Relay) -ne $Sum) {
		Write-Host "Fetching the relay into $Dir..."
		try {
			New-Item -ItemType Directory -Force -Path $Dir -ErrorAction Stop | Out-Null
		} catch {
			Write-Host "Could not make the folder $Dir."
			return
		}
		Remove-Item -LiteralPath $Part -Force -ErrorAction SilentlyContinue
		try {
			Invoke-WebRequest -Uri "$From/$Name" -OutFile $Part -UseBasicParsing -ErrorAction Stop
		} catch {
			Remove-Item -LiteralPath $Part -Force -ErrorAction SilentlyContinue
			Write-Host "The download of the relay failed ($($_.Exception.Message)). Check your internet connection, then run this again."
			return
		}
		if ((Get-Sha256 $Part) -ne $Sum) {
			Remove-Item -LiteralPath $Part -Force -ErrorAction SilentlyContinue
			Write-Host "The relay from $From/$Name is not the program this script names (its SHA-256 differs), so it was deleted without running. Run this again later."
			return
		}
		try {
			Move-Item -LiteralPath $Part -Destination $Relay -Force -ErrorAction Stop
		} catch {
			Write-Host "Could not put the relay into $Dir."
			return
		}
	}

	# The relay itself prints the link, the port-in-use answer, and "The relay stopped." on Ctrl+C.
	try {
		$proc = Start-Process -FilePath $Relay -ArgumentList "-port $Port -origin `"$Origin`" -serve $Serve -adb-port $AdbPort" -NoNewWindow -PassThru -ErrorAction Stop
	} catch {
		Write-Host "The relay did not start: $($_.Exception.Message)"
		return
	}
	try {
		while (-not $proc.HasExited) { Start-Sleep -Milliseconds 200 }
	} finally {
		# Ctrl+C reaches the relay too, which stops by itself; one that does not is ended here.
		if (-not $proc.WaitForExit(3000)) {
			Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
			Write-Host 'The relay stopped.'
		}
	}
}
