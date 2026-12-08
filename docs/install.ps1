# Installs the laravel-pack CLI on Windows:
#
#   powershell -ExecutionPolicy Bypass -c "irm https://mohamed-rekiba.github.io/laravel-pack/install.ps1 | iex"
#
# It downloads the binary of the latest release, checks it against the
# SHA256SUMS of that release, installs it to
# %LOCALAPPDATA%\Programs\laravel-pack, and adds that folder to the PATH of
# the user.
#
# Settings:
#   LARAVEL_PACK_VERSION      a release to install, such as v0.3.0
#   LARAVEL_PACK_INSTALL_DIR  the folder to install to
#   LARAVEL_PACK_BASE_URL     the folder that holds the release files, for tests

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$repo = 'mohamed-rekiba/laravel-pack'

switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw "laravel-pack install: $($env:PROCESSOR_ARCHITECTURE) is not amd64 or arm64." }
}

$version = if ($env:LARAVEL_PACK_VERSION) { $env:LARAVEL_PACK_VERSION } else { 'latest' }
$base = if ($env:LARAVEL_PACK_BASE_URL) {
    $env:LARAVEL_PACK_BASE_URL
} elseif ($version -eq 'latest') {
    "https://github.com/$repo/releases/latest/download"
} else {
    "https://github.com/$repo/releases/download/$version"
}
$file = "laravel-pack-windows-$arch.exe"
$dir = if ($env:LARAVEL_PACK_INSTALL_DIR) { $env:LARAVEL_PACK_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\laravel-pack' }

$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ([System.IO.Path]::GetRandomFileName())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    Write-Output "Downloading $file ($version)"
    Invoke-WebRequest -UseBasicParsing -Uri "$base/$file" -OutFile (Join-Path $tmp $file)
    Invoke-WebRequest -UseBasicParsing -Uri "$base/SHA256SUMS" -OutFile (Join-Path $tmp 'SHA256SUMS')

    $want = Get-Content (Join-Path $tmp 'SHA256SUMS') |
        ForEach-Object { $hash, $name = $_ -split '\s+', 2; if ($name -eq $file) { $hash } } |
        Select-Object -First 1
    if (-not $want) { throw "laravel-pack install: SHA256SUMS has no line for $file." }
    $have = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $file)).Hash
    if ($have -ne $want) { throw "laravel-pack install: $file does not match SHA256SUMS. Nothing was installed." }

    New-Item -ItemType Directory -Force -Path $dir | Out-Null
    $target = Join-Path $dir 'laravel-pack.exe'
    Move-Item -Force (Join-Path $tmp $file) $target
    Write-Output "Installed $(& $target version) to $target"
} finally {
    Remove-Item -Recurse -Force $tmp
}

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
    [Environment]::SetEnvironmentVariable('Path', (@($userPath, $dir) | Where-Object { $_ }) -join ';', 'User')
    Write-Output "Added $dir to your PATH. Open a new terminal, then run laravel-pack."
}
