$ErrorActionPreference = "Stop"

$exePath = Join-Path $PSScriptRoot "lofidesk.exe"
if (-not (Test-Path $exePath)) {
    Write-Error "lofidesk.exe belum ditemukan. Jalankan .\build.ps1 terlebih dahulu."
}

$startupDir = [Environment]::GetFolderPath("Startup")
$shortcutPath = Join-Path $startupDir "LofiDesk.lnk"

$wsh = New-Object -ComObject WScript.Shell
$shortcut = $wsh.CreateShortcut($shortcutPath)
$shortcut.TargetPath = $exePath
$shortcut.WorkingDirectory = $PSScriptRoot
$shortcut.Description = "LofiDesk Local Productivity Dashboard"
$shortcut.Save()

Write-Host "Shortcut auto-start berhasil dibuat di: $shortcutPath" -ForegroundColor Green
