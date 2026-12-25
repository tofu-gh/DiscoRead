# Installs the DiscoRead helper on Windows and sets it to start when you sign in:
#   irm https://raw.githubusercontent.com/tofu-gh/DiscoRead/main/install.ps1 | iex
# It downloads the newest release from GitHub, checks it against the
# release's SHA256SUMS.txt, and runs "discoread -install". Running it again
# updates DiscoRead and keeps your pairings.
# Set $env:DISCOREAD_VERSION = "v0.1.7" first to pick a release.

& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $repo = 'tofu-gh/DiscoRead'
    $arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64' -or $env:PROCESSOR_ARCHITEW6432 -eq 'ARM64') { 'arm64' } else { 'x64' }
    $asset = "discoread-windows-$arch.exe"

    $tag = $env:DISCOREAD_VERSION
    if (-not $tag) {
        # Newest release, betas included. Drafts aren't visible without signing in.
        $tag = @(Invoke-RestMethod -UseBasicParsing "https://api.github.com/repos/$repo/releases?per_page=1")[0].tag_name
    }
    if ($tag -notmatch '^v\d+\.\d+\.\d+') { throw "Unexpected release name: $tag" }

    $base = "https://github.com/$repo/releases/download/$tag"
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("discoread-" + [guid]::NewGuid())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Write-Host "Downloading DiscoRead $tag for Windows..."
        $exe = Join-Path $tmp $asset
        Invoke-WebRequest -UseBasicParsing "$base/$asset" -OutFile $exe
        $sums = [Text.Encoding]::UTF8.GetString((Invoke-WebRequest -UseBasicParsing "$base/SHA256SUMS.txt").RawContentStream.ToArray())

        $expected = $null
        foreach ($line in $sums -split "`r?`n") {
            $parts = $line.Trim() -split '\s+'
            if ($parts.Count -eq 2 -and $parts[1].TrimStart('*') -eq $asset) { $expected = $parts[0].ToLower() }
        }
        $actual = (Get-FileHash -Algorithm SHA256 $exe).Hash.ToLower()
        if (-not $expected -or $expected -ne $actual) {
            throw "The download doesn't match SHA256SUMS.txt, so it wasn't installed."
        }

        & $exe -install
        if ($LASTEXITCODE) { throw "DiscoRead -install failed." }
    } finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }
}
