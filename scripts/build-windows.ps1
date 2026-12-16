# Builds ghm.exe (with icon and version info from rsrc_windows_*.syso) and
# ghmctl.exe, and packages dist\ghm-windows-amd64.zip.
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
$out = 'dist\ghm-windows-amd64'
if (Test-Path $out) { Remove-Item -Recurse -Force $out }
New-Item -ItemType Directory -Force $out | Out-Null

go build -trimpath -tags desktop,production -ldflags '-s -w -H windowsgui' -o "$out\ghm.exe" .
if (-not $?) { exit 1 }
go build -trimpath -ldflags '-s -w' -o "$out\ghmctl.exe" ./cmd/ghmctl
if (-not $?) { exit 1 }

Compress-Archive -Force -Path "$out\*" -DestinationPath 'dist\ghm-windows-amd64.zip'
Write-Host 'built dist\ghm-windows-amd64.zip'
