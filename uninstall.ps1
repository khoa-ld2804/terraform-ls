# terraform-ls fast-completion uninstaller for Windows: undoes install.ps1.
#
#   powershell -ExecutionPolicy Bypass -c "irm https://raw.githubusercontent.com/khoa-ld2804/terraform-ls/fast-completion/uninstall.ps1 | iex"
#
# Removes terraform-ls.exe (only this fork's build) and its folder from
# %LOCALAPPDATA%\Programs\terraform-ls-fast (or -BinDir), and that folder
# from your user PATH. Close editors first: a running exe can't be deleted.
#
# Flags: -BinDir DIR
# Env:   TFLS_FAST_BIN_DIR

param(
    [string]$BinDir = $(if ($env:TFLS_FAST_BIN_DIR) { $env:TFLS_FAST_BIN_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\terraform-ls-fast" })
)

$ErrorActionPreference = "Stop"
function Say($m) { Write-Host "terraform-ls: $m" }

$exe = Join-Path $BinDir "terraform-ls.exe"
if (Test-Path $exe) {
    # KEY: only this fork's build is removed; any other terraform-ls stays.
    if (-not ((& $exe version | Select-Object -First 1) -match "-fast")) { throw "$exe is not this fork's build; left it alone" }
    try { Remove-Item -Force $exe } catch { throw "could not remove $exe; close editors using it and run again" }
    Say "removed $exe"
} else {
    Say "no terraform-ls.exe in $BinDir"
}
Get-ChildItem $BinDir -Filter "terraform-ls.exe.old-*" -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue
if ((Test-Path $BinDir) -and -not (Get-ChildItem $BinDir -Force)) { Remove-Item $BinDir; Say "removed $BinDir" }

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
$entries = @($userPath -split ";" | Where-Object { $_ })
if ($entries -contains $BinDir) {
    [Environment]::SetEnvironmentVariable("Path", (($entries | Where-Object { $_ -ne $BinDir }) -join ";"), "User")
    Say "removed $BinDir from your user PATH"
}
Say "done. Point VS Code's terraform.languageServer.path back if you set it."
