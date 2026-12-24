# SPDX-License-Identifier: MIT
# Copyright (C) 2026 Aditya Salunkhe
# Sets up wasmdroid's program for your AI agent, for Windows. It fetches wasmdroid-relay, one small open-source program
# (MIT: https://github.com/Aditya1404Sal/wasmdroid/tree/main/relay), into the folder of relay.ps1, checks its SHA-256
# and keeps a copy under the fixed name ~\.wasmdroid-relay\wasmdroid-relay.exe. Your AI client starts that program as
# its MCP server (`wasmdroid-relay.exe mcp`), which lets the agent drive a phone that you give it a link to. If the
# `claude` command is on your PATH, it adds the server to Claude Code; for any other client it prints the command.
# It does not start the relay, and it writes nothing outside its folder but Claude Code's own entry (when it adds one).
#
#   irm https://wasmdroid.dev/agent.ps1 | iex
#
# Needs nothing but PowerShell 5.1. WASMDROID_RELAY_DIR: its folder (default ~\.wasmdroid-relay).
# WASMDROID_RELAY_ORIGIN: the site of the links (default https://wasmdroid.dev). WASMDROID_RELAY_PORT: the port of the
# relay your AI agent reaches (default 6001); the entry names it when it is another one.

# One script block, so that nothing it sets stays in your PowerShell session.
& {
	$ErrorActionPreference = 'Continue'
	$ProgressPreference = 'SilentlyContinue'
	$Port = if ($env:WASMDROID_RELAY_PORT) { $env:WASMDROID_RELAY_PORT } else { '6001' }
	$Origin = if ($env:WASMDROID_RELAY_ORIGIN) { $env:WASMDROID_RELAY_ORIGIN } else { 'https://wasmdroid.dev' }
	$From = 'https://wasmdroid.dev/relay'
	if ($Port -notmatch '^[1-9][0-9]{0,4}$' -or [int]$Port -gt 65535) {
		Write-Host "WASMDROID_RELAY_PORT=${Port}: give a port number from 1 to 65535."
		return
	}

	# Each system's program and its SHA-256: SHA256SUMS of relay/build.sh, as is (relay.sh holds the same lines).
	$Sums = @'
c99a5566074666eb8d894ed7e48e383c0a407105e055e887c3273ff3179acee8  wasmdroid-relay-darwin-amd64
f015e00b14231a407a6e58b06f6bace8ad06608956df8d0bd4d82c0ae6099b74  wasmdroid-relay-darwin-arm64
258a0036599dac72ac97d11390380d158cfb2a86a233c082ff520530d2f061e9  wasmdroid-relay-linux-amd64
7f44a78beb47690778d537c623de5dab9a56c4de7206aec1df689fabcbea0f20  wasmdroid-relay-linux-arm64
fbfa7a3e92215563b737b381589baee5220b657338c3b95e99a769b999589db9  wasmdroid-relay-windows-amd64.exe
6d1d9d658fae2e80f7fbd198be18f94ba44ba819a2241bd0047aabe512150561  wasmdroid-relay-windows-arm64.exe
'@

	$Arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
	$Name = switch ($Arch) {
		'AMD64' { 'wasmdroid-relay-windows-amd64.exe' }
		'ARM64' { 'wasmdroid-relay-windows-arm64.exe' }
		default { $null }
	}
	if (-not $Name) {
		Write-Host "The program runs on 64-bit Windows (x64 or ARM64); this computer is $Arch. On macOS or Linux, run in a terminal: curl -fsSL https://wasmdroid.dev/agent.sh | sh"
		return
	}
	$Sum = $null
	foreach ($line in $Sums -split '\r?\n') {
		$f = $line -split '\s+'
		if ($f.Count -eq 2 -and $f[1] -eq $Name) { $Sum = $f[0] }
	}
	if (-not $Sum) { Write-Host "This script names no program for $Name."; return }

	$Dir = if ($env:WASMDROID_RELAY_DIR) { $env:WASMDROID_RELAY_DIR } else { Join-Path $HOME '.wasmdroid-relay' }
	$Dir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Dir)
	$Relay = Join-Path $Dir $Name
	$Part = "$Relay.part"
	function Get-Sha256($File) {
		if (-not (Test-Path -LiteralPath $File -PathType Leaf)) { return '' }
		(Get-FileHash -LiteralPath $File -Algorithm SHA256).Hash.ToLowerInvariant()
	}
	if ((Get-Sha256 $Relay) -ne $Sum) {
		Write-Host "Fetching wasmdroid's program into $Dir..."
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
			Write-Host "The download of the program failed ($($_.Exception.Message)). Check your internet connection, then run this again."
			return
		}
		if ((Get-Sha256 $Part) -ne $Sum) {
			Remove-Item -LiteralPath $Part -Force -ErrorAction SilentlyContinue
			Write-Host "The program from $From/$Name is not the program this script names (its SHA-256 differs), so it was deleted without running. Run this again later."
			return
		}
		try {
			Move-Item -LiteralPath $Part -Destination $Relay -Force -ErrorAction Stop
		} catch {
			Write-Host "Could not put the program into $Dir."
			return
		}
	}
	# The fixed name: a copy, which a running relay's own file cannot be replaced by (a copy that is in use is no error).
	$Fixed = Join-Path $Dir 'wasmdroid-relay.exe'
	try { Copy-Item -LiteralPath $Relay -Destination $Fixed -Force -ErrorAction Stop } catch { }
	if ((Get-Sha256 $Fixed) -ne $Sum) {
		Write-Host "Could not make $Fixed from the program: stop a relay or AI client that runs from it, then run this again."
		return
	}
	Write-Host "The program is $Fixed (checked: its SHA-256 is the one this script names)."

	$ArgList = @('mcp')
	if ($Origin -ne 'https://wasmdroid.dev') { $ArgList += @('-origin', $Origin) }
	if ($Port -ne '6001') { $ArgList += @('-relay-port', $Port) }
	$Cmd = "$Fixed $($ArgList -join ' ')"
	if (Get-Command claude -ErrorAction SilentlyContinue) {
		& claude mcp get wasmdroid *> $null
		if ($LASTEXITCODE -eq 0) {
			Write-Host "Claude Code has a wasmdroid entry already: left as it is. It may name another relay port than $Port; to replace it, run: claude mcp remove --scope user wasmdroid, then run this script again."
		} else {
			# Quoted: a bare -- is PowerShell's own end of parameters, which a claude.ps1 (npm's) would never get.
			& claude mcp add --scope user wasmdroid '--' $Fixed @ArgList *> $null
			if ($LASTEXITCODE -eq 0) {
				Write-Host "Added wasmdroid to Claude Code (user scope): claude mcp add --scope user wasmdroid -- $Cmd"
			} else {
				Write-Host 'Claude Code did not take the entry; add it yourself with the command below.'
			}
		}
	}
	Write-Host ''
	Write-Host "For any other AI client, the MCP server is this command (stdio): $Cmd"
	Write-Host "Its command is $Fixed and its argument is mcp."
	Write-Host "Then ask your agent to connect to the link from a phone's AI panel on $Origin."
}
