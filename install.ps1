# Install helios on Windows. In PowerShell, run:
#
#   irm https://raw.githubusercontent.com/part-avocado/helios/main/install.ps1 | iex
#
# Settings, all optional: $env:HELIOS_VERSION (such as v0.1.0),
# $env:HELIOS_INSTALL_DIR, $env:HELIOS_NO_MODIFY_PATH, $env:HELIOS_NO_SETUP,
# $env:HELIOS_SERVER (the site `helios setup` signs in to; default
# https://helios.partavocado.cc, but required when $env:HELIOS_KEY is set).
# $env:HELIOS_CLOUD = '1' is for a cloud environment: it sets up Claude Code and
# every other tool found, without asking. Also set $env:HELIOS_SERVER and
# $env:HELIOS_KEY as secrets there; hooks then send time straight to the site.
# Rerunning it updates helios in place. Works in Windows PowerShell 5.1 and PowerShell 7.

# Everything runs inside this block so `iex` doesn't change the caller's session
# and a download cut off midway runs nothing.
& {
	$ErrorActionPreference = 'Stop'
	$ProgressPreference = 'SilentlyContinue' # Invoke-WebRequest's own bar makes downloads far slower in 5.1; Get-File draws its own
	# Windows PowerShell 5.1 may default to TLS 1.0, which GitHub refuses.
	[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

	# Get-File downloads $uri to $out with a progress bar, and falls back to a
	# plain download if the bar's way of downloading fails for any reason.
	function Get-File($uri, $out, $label) {
		$ProgressPreference = 'Continue'
		try {
			$req = [Net.HttpWebRequest]::Create($uri)
			$req.UserAgent = 'helios-installer'
			$res = $req.GetResponse()
			try {
				$total = $res.ContentLength
				$in = $res.GetResponseStream()
				$fs = [IO.File]::Create($out)
				try {
					$buf = New-Object byte[] 81920
					$done = 0
					$last = [DateTime]::MinValue
					while (($n = $in.Read($buf, 0, $buf.Length)) -gt 0) {
						$fs.Write($buf, 0, $n)
						$done += $n
						if ($total -gt 0 -and ([DateTime]::Now - $last).TotalMilliseconds -gt 100) {
							$last = [DateTime]::Now
							Write-Progress -Activity $label -Status ('{0:N1} of {1:N1} MB' -f ($done / 1MB), ($total / 1MB)) -PercentComplete ([int](100 * $done / $total))
						}
					}
				}
				finally { $fs.Dispose(); $in.Dispose() }
			}
			finally { $res.Dispose() }
			Write-Progress -Activity $label -Completed
		}
		catch {
			Write-Progress -Activity $label -Completed
			$ProgressPreference = 'SilentlyContinue'
			Invoke-WebRequest -UseBasicParsing -Uri $uri -OutFile $out
		}
	}

	$repo = 'part-avocado/helios'
	$version = if ($env:HELIOS_VERSION) { $env:HELIOS_VERSION } else { 'latest' }
	$base = if ($env:HELIOS_BASE_URL) { $env:HELIOS_BASE_URL }
	elseif ($version -eq 'latest') { "https://github.com/$repo/releases/latest/download" }
	else { "https://github.com/$repo/releases/download/$version" }
	$dir = if ($env:HELIOS_INSTALL_DIR) { $env:HELIOS_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\helios' }

	# 32-bit PowerShell on 64-bit Windows reports x86 here and the real CPU in PROCESSOR_ARCHITEW6432.
	$cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
	$arch = switch ($cpu) {
		'AMD64' { 'amd64' }
		'ARM64' { 'arm64' }
		'x86' { '386' }
		default { Write-Host "helios install: $cpu processors are not supported" -ForegroundColor Red; return }
	}
	if (-not $arch) { return }
	$asset = "helios_windows_$arch.exe"

	$tmp = Join-Path ([IO.Path]::GetTempPath()) ('helios-' + [guid]::NewGuid())
	New-Item -ItemType Directory -Path $tmp | Out-Null
	try {
		Write-Host "Downloading helios (windows/$arch)..."
		$file = Join-Path $tmp $asset
		Get-File "$base/$asset" $file 'Downloading helios'
		Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')

		$want = $null
		foreach ($line in Get-Content (Join-Path $tmp 'checksums.txt')) {
			$parts = $line.Trim() -split '\s+'
			if ($parts.Count -ge 2 -and $parts[1].TrimStart('*') -eq $asset) { $want = $parts[0].ToLower() }
		}
		if (-not $want) { throw "checksums.txt has no entry for $asset" }
		$got = (Get-FileHash -Algorithm SHA256 -Path $file).Hash.ToLower()
		if ($got -ne $want) { throw 'download corrupted (checksum mismatch); nothing installed' }

		New-Item -ItemType Directory -Force -Path $dir | Out-Null
		$exe = Join-Path $dir 'helios.exe'
		# Windows can't overwrite a running .exe but can rename it, so move the old one aside.
		if (Test-Path $exe) {
			Move-Item -Force -Path $exe -Destination "$exe.old"
			Remove-Item -Force "$exe.old" -ErrorAction SilentlyContinue
		}
		Move-Item -Force -Path $file -Destination $exe
	}
	catch {
		Write-Host "helios install: $($_.Exception.Message)" -ForegroundColor Red
		return
	}
	finally {
		Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
	}
	$installed = try { & $exe -version } catch { 'helios' }
	Write-Host "Installed $installed to $exe"

	$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
	$entries = @($userPath -split ';' | Where-Object { $_ } | ForEach-Object { $_.TrimEnd('\') })
	$newTerminal = $false
	if ($entries -notcontains $dir.TrimEnd('\')) {
		if ($env:HELIOS_NO_MODIFY_PATH) {
			Write-Host "$dir is not on your PATH. Add it in Settings > Edit environment variables for your account."
		}
		else {
			[Environment]::SetEnvironmentVariable('Path', (($entries + $dir) -join ';'), 'User')
			Write-Host "Added $dir to your PATH"
			$newTerminal = $true
		}
	}
	if (($env:Path -split ';') -notcontains $dir) { $env:Path = "$env:Path;$dir" }

	if (-not $env:HELIOS_NO_SETUP) {
		Write-Host ''
		if ($env:HELIOS_CLOUD -in '1', 'true') {
			# -in ignores case, so True and TRUE count too.
			if (-not $env:HELIOS_SERVER -or -not $env:HELIOS_KEY) {
				Write-Host 'Warning: HELIOS_CLOUD is set, but HELIOS_SERVER and HELIOS_KEY are not both set.'
				Write-Host "Add them as secrets of this environment: setup can't sign in without them."
				Write-Host ''
			}
			# Naming claude makes its folder on a fresh container; the second run
			# sets up every other tool found, such as Codex, Copilot, or Cursor.
			& $exe setup -yes claude
			& $exe setup -yes
		}
		else {
			& $exe setup
		}
	}
	if ($newTerminal) {
		Write-Host ''
		Write-Host 'Restart open terminals to use `helios`.'
	}
}
