# SPDX-License-Identifier: MIT
# Copyright (C) 2026 Aditya Salunkhe
# wasmdroid's local relay, for Windows. It fetches wasmdroid-relay, one small open-source program (a Wisp server, MIT:
# https://github.com/Aditya1404Sal/wasmdroid/tree/main/relay), into a folder of its own, checks its SHA-256 and runs it
# on this computer only (127.0.0.1), so the phone on wasmdroid.dev reaches the internet through your own connection. The
# relay serves wasmdroid's page only, refuses connections to this computer, to the private addresses of your network
# and to other special ranges (the shared address space 100.64.0.0/10, multicast, reserved), carries UDP (the phone's
# DNS and QUIC), writes no log, and stops on Ctrl+C.
#
#   irm https://wasmdroid.dev/relay.ps1 | iex
#
# Needs nothing but PowerShell 5.1 (in Windows 10 and 11); no administrator rights, nothing outside its folder (delete
# the folder to remove it). Its only network use is the program's download from wasmdroid.dev when the folder does not
# hold it yet, and the program runs only if it has the SHA-256 written below. WASMDROID_RELAY_DIR: its folder (default
# ~\.wasmdroid-relay). WASMDROID_RELAY_PORT: its port (default 6001). WASMDROID_RELAY_ORIGIN: the one page origin it
# serves (default https://wasmdroid.dev). WASMDROID_AGENT=open: your AI agent may open phones in new tabs of your
# browser (agent.ps1 sets the agent up).

# One script block, so that nothing it sets stays in your PowerShell session.
& {
	# Native commands report through exit codes: a Stop error preference in your session must not cut them short.
	$ErrorActionPreference = 'Continue'
	# Windows PowerShell's progress bar slows a download many times over.
	$ProgressPreference = 'SilentlyContinue'
	$Port = if ($env:WASMDROID_RELAY_PORT) { $env:WASMDROID_RELAY_PORT } else { '6001' }
	$Origin = if ($env:WASMDROID_RELAY_ORIGIN) { $env:WASMDROID_RELAY_ORIGIN } else { 'https://wasmdroid.dev' }
	$From = 'https://wasmdroid.dev/relay'

	# Each system's program and its SHA-256: SHA256SUMS of relay/build.sh, as is (relay.sh holds the same lines).
	$Sums = @'
b25ad8289bc593ddfc5510c41c079b74e1bf7df0317208e86e0424480b1df734  wasmdroid-relay-darwin-amd64
49a3510c32005d862b56569e5c9b44d895369bf78dfba5ee71332e2627fc87a8  wasmdroid-relay-darwin-arm64
bbc715be97dbd85c3a689f245ee0e7fa946ae893303b5d3311edce76d5da513d  wasmdroid-relay-linux-amd64
bc99c10e66801aa632d3f3a96507e55b96492ef634d459c2a934a095bf84a450  wasmdroid-relay-linux-arm64
20d8f2309bb17bf7c37ceac14bd5a753cf9965d613774756e5d60b8f1c465f74  wasmdroid-relay-windows-amd64.exe
fc367b0342c5c242e5563da701e6386b2da16f9d6d4f4fe6d774b16d5411f391  wasmdroid-relay-windows-arm64.exe
'@

	if ($Port -notmatch '^[1-9][0-9]{0,4}$' -or [int]$Port -gt 65535) {
		Write-Host "WASMDROID_RELAY_PORT=${Port}: give a port number from 1 to 65535."
		return
	}

	# The processor Windows runs on (a 32-bit PowerShell sees its own in PROCESSOR_ARCHITECTURE).
	$Arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
	$Name = switch ($Arch) {
		'AMD64' { 'wasmdroid-relay-windows-amd64.exe' }
		'ARM64' { 'wasmdroid-relay-windows-arm64.exe' }
		default { $null }
	}
	if (-not $Name) {
		Write-Host "The relay runs on 64-bit Windows (x64 or ARM64); this computer is $Arch. On macOS or Linux, run in a terminal: curl -fsSL https://wasmdroid.dev/relay.sh | sh"
		return
	}
	$Sum = $null
	foreach ($line in $Sums -split '\r?\n') {
		$f = $line -split '\s+'
		if ($f.Count -eq 2 -and $f[1] -eq $Name) { $Sum = $f[0] }
	}
	if (-not $Sum) { Write-Host "This script names no relay for $Name."; return }

	$Dir = if ($env:WASMDROID_RELAY_DIR) { $env:WASMDROID_RELAY_DIR } else { Join-Path $HOME '.wasmdroid-relay' }
	$Dir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Dir)
	$Relay = Join-Path $Dir $Name
	$Part = "$Relay.part"
	function Get-Sha256($File) {
		if (-not (Test-Path -LiteralPath $File -PathType Leaf)) { return '' }
		(Get-FileHash -LiteralPath $File -Algorithm SHA256).Hash.ToLowerInvariant()
	}
	if ((Get-Sha256 $Relay) -ne $Sum) {
		Write-Host "Fetching wasmdroid's relay into $Dir..."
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

	# The fixed name that one line of an AI client's config can name on every computer (agent.ps1 makes the same copy).
	# A copy that is in use is no error: the one there runs.
	try { Copy-Item -LiteralPath $Relay -Destination (Join-Path $Dir 'wasmdroid-relay.exe') -Force -ErrorAction Stop } catch { }
	# WASMDROID_AGENT=open lets an AI agent on this computer open phones in new tabs.
	$RelayArgs = "-port $Port -origin `"$Origin`""
	if ($env:WASMDROID_AGENT -ceq 'open') { $RelayArgs += ' -agent-open' }
	# The relay itself prints the link, the port-in-use answer, and "The relay stopped." on Ctrl+C.
	try {
		$proc = Start-Process -FilePath $Relay -ArgumentList $RelayArgs -NoNewWindow -PassThru -ErrorAction Stop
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
