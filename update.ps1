# Adds the app icon, rebuilds, reinstalls, and refreshes the Start Menu shortcut.
Stop-Process -Name Astaghfirullah -ErrorAction SilentlyContinue
Start-Sleep -Seconds 1

go run github.com/tc-hib/go-winres@latest simply --icon icon.ico --manifest gui --arch amd64
go build -ldflags "-H=windowsgui -s -w" -o Astaghfirullah.exe .
if (-not (Test-Path .\Astaghfirullah.exe)) { Write-Host "Build failed"; exit 1 }

$dir = "$env:LOCALAPPDATA\Programs\FocusNest"
New-Item -ItemType Directory -Force $dir | Out-Null
Copy-Item .\Astaghfirullah.exe $dir -Force

$ws = New-Object -ComObject WScript.Shell
$lnk = $ws.CreateShortcut("$env:APPDATA\Microsoft\Windows\Start Menu\Programs\Astaghfirullah.lnk")
$lnk.TargetPath = "$dir\Astaghfirullah.exe"
$lnk.WorkingDirectory = $dir
$lnk.IconLocation = "$dir\Astaghfirullah.exe,0"
$lnk.Save()

ie4uinit.exe -show
Write-Host "Done. Press the Windows key and type Astaghfirullah."
