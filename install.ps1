# terraform-ls fast-completion installer for Windows: download, verify, install.
#
#   powershell -ExecutionPolicy Bypass -c "irm https://raw.githubusercontent.com/khoa-ld2804/terraform-ls/fast-completion/install.ps1 | iex"
#
# 1. picks the release zip for your CPU (amd64, arm64, 386) and checks its
#    SHA-256 against the release's SHA256SUMS
# 2. installs terraform-ls.exe to %LOCALAPPDATA%\Programs\terraform-ls-fast
#    (or -BinDir) and adds that folder to your user PATH
#
# Flags: -Version X  -BinDir DIR
# Env:   TFLS_FAST_VERSION  TFLS_FAST_BIN_DIR

param(
    [string]$Version = $(if ($env:TFLS_FAST_VERSION) { $env:TFLS_FAST_VERSION } else { "" }),
    [string]$BinDir = $(if ($env:TFLS_FAST_BIN_DIR) { $env:TFLS_FAST_BIN_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\terraform-ls-fast" })
)

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
$repo = "khoa-ld2804/terraform-ls"
$rawBase = "https://raw.githubusercontent.com/$repo/fast-completion"
function Say($m) { Write-Host "terraform-ls: $m" }

$arch = switch ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()) {
    "X64" { "amd64" }
    "Arm64" { "arm64" }
    "X86" { "386" }
    default { throw "unsupported CPU: $_" }
}
if (-not $Version) {
    $Version = (Invoke-RestMethod -Uri "https://api.github.com/repos/$repo/releases/latest" -UseBasicParsing).tag_name.TrimStart("v")
}
$asset = "terraform-ls_${Version}_windows_$arch.zip"
$base = "https://github.com/$repo/releases/download/v$Version"
Say "version $Version (windows/$arch)"

$tmp = Join-Path $env:TEMP ("terraform-ls-install-" + [guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    $zip = Join-Path $tmp $asset
    Invoke-WebRequest -Uri "$base/$asset" -OutFile $zip -UseBasicParsing
    Invoke-WebRequest -Uri "$base/SHA256SUMS" -OutFile (Join-Path $tmp "SHA256SUMS") -UseBasicParsing
    $line = Get-Content (Join-Path $tmp "SHA256SUMS") | Where-Object { ($_ -split "\s+")[1] -eq $asset } | Select-Object -First 1
    if (-not $line) { throw "$asset is not in SHA256SUMS" }
    if ((Get-FileHash -Path $zip -Algorithm SHA256).Hash.ToLowerInvariant() -ne ($line -split "\s+")[0].ToLowerInvariant()) {
        throw "checksum mismatch for $asset"
    }
    Say "checksum ok"
    Expand-Archive -Path $zip -DestinationPath $tmp -Force

    New-Item -ItemType Directory -Path $BinDir -Force | Out-Null
    $exe = Join-Path $BinDir "terraform-ls.exe"
    # KEY: an editor keeps terraform-ls.exe running, and Windows locks a running
    # exe against overwrite but allows renaming it: move it aside, copy the new
    # one in; the next install or uninstall clears the leftovers.
    Get-ChildItem $BinDir -Filter "terraform-ls.exe.old-*" -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue
    if (Test-Path $exe) { Move-Item $exe "$exe.old-$(Get-Date -Format yyyyMMddHHmmss)" -Force }
    Copy-Item -Path (Join-Path $tmp "terraform-ls.exe") -Destination $exe -Force
    Say "installed $((& $exe version | Select-Object -First 1)) -> $exe"
}
finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
$entries = @($userPath -split ";" | Where-Object { $_ })
if ($entries -notcontains $BinDir) {
    [Environment]::SetEnvironmentVariable("Path", (($entries + $BinDir) -join ";"), "User")
    Say "added $BinDir to your user PATH (new terminals and editors see it)"
}
Say "done. Editors that start terraform-ls from PATH (Neovim, Helix, ...) use it after a restart."
Say "VS Code (HashiCorp Terraform extension): set `"terraform.languageServer.path`": `"$($exe -replace '\\', '\\')`""
Say "uninstall: powershell -ExecutionPolicy Bypass -c `"irm $rawBase/uninstall.ps1 | iex`""
