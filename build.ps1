$ErrorActionPreference = "Stop"

Set-Location $PSScriptRoot

Write-Host "Menjalankan unit test LofiDesk..." -ForegroundColor Cyan
go test -v ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Mengompilasi lofidesk.exe (silent binary, tanpa jendela CMD)..." -ForegroundColor Cyan
go build -ldflags="-s -w -H windowsgui" -o lofidesk.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Selesai! Binary tersedia di: $(Join-Path $PSScriptRoot 'lofidesk.exe')" -ForegroundColor Green
Write-Host "Jalankan lofidesk.exe lalu buka http://127.0.0.1:4820 di browser atau Lively Wallpaper." -ForegroundColor Gray
