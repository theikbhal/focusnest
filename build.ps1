# Builds a small windowless exe:  .\build.ps1
go build -ldflags "-H=windowsgui -s -w" -o Astaghfirullah.exe .
Write-Host "Built Astaghfirullah.exe"
