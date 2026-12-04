# Turbine online installer for Windows.
[CmdletBinding()]
param(
    [string]$Version = $env:TURBINE_VERSION,
    [string]$InstallDir = $env:TURBINE_INSTALL_DIR
)

$ErrorActionPreference = "Stop"
$repo = if ($env:TURBINE_REPO) { $env:TURBINE_REPO } else { "memran/turbine" }

if ([Net.ServicePointManager]::SecurityProtocol -notmatch "Tls12") {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
}

$arch = $env:PROCESSOR_ARCHITECTURE
if ($env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }
switch ($arch) {
    "AMD64" { $assetArch = "amd64" }
    "ARM64" { $assetArch = "arm64" }
    "x86"   { $assetArch = "386" }
    default { throw "Unsupported Windows architecture: $arch" }
}

if (-not $Version) {
    $headers = @{ "User-Agent" = "turbine-installer" }
    $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$repo/releases/latest" -Headers $headers
    $Version = $release.tag_name
}
if (-not $Version) { throw "Could not determine the latest Turbine release." }
if (-not $Version.StartsWith("v")) { $Version = "v$Version" }

$asset = "turbine_${Version}_windows_${assetArch}.zip"
$base = "https://github.com/$repo/releases/download/$Version"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("turbine-" + [Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $tmp | Out-Null

try {
    Write-Host "Downloading $asset ..."
    $zip = Join-Path $tmp $asset
    Invoke-WebRequest -UseBasicParsing -Uri "$base/$asset" -OutFile $zip

    # Verify the published SHA-256 checksum when available.
    try {
        $checksums = Join-Path $tmp "checksums.txt"
        Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile $checksums
        $line = Get-Content $checksums | Where-Object { $_ -match "\s$([regex]::Escape($asset))$" } | Select-Object -First 1
        if ($line) {
            $expected = ($line -split "\s+")[0].ToLowerInvariant()
            $actual = (Get-FileHash -Algorithm SHA256 -Path $zip).Hash.ToLowerInvariant()
            if ($expected -ne $actual) { throw "Checksum verification failed for $asset" }
        } else {
            Write-Warning "Checksum entry for $asset not found; skipping verification."
        }
    } catch {
        if ($_.Exception.Message -like "Checksum verification failed*") { throw }
        Write-Warning "checksums.txt not available; skipping checksum verification."
    }

    Expand-Archive -Path $zip -DestinationPath $tmp -Force
    $binary = Join-Path $tmp "turbine.exe"
    if (-not (Test-Path $binary)) { throw "Archive did not contain turbine.exe" }

    if (-not $InstallDir) {
        $InstallDir = Join-Path $env:LOCALAPPDATA "Turbine\bin"
    }
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Copy-Item -Force $binary (Join-Path $InstallDir "turbine.exe")

    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $parts = @($userPath -split ";" | Where-Object { $_ })
    if ($parts -notcontains $InstallDir) {
        $newPath = (@($parts) + $InstallDir) -join ";"
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
    }
    $env:Path = "$InstallDir;$env:Path"

    Write-Host "Installed turbine to $(Join-Path $InstallDir 'turbine.exe')"
    Write-Host "Open a new terminal if 'turbine' is not found immediately."
    & (Join-Path $InstallDir "turbine.exe") version
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
