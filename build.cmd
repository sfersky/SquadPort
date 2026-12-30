@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0"
set "GOARCH=amd64"
set "GOOS=windows"
set "CGO_ENABLED=0"
set "GOFLAGS=-buildvcs=false"
if not exist dist mkdir dist
where go >nul 2>nul || (echo Install Go 1.26.4 or newer. & exit /b 1)
set "NSIS=makensis.exe"
if exist "%ProgramFiles%\NSIS\makensis.exe" set "NSIS=%ProgramFiles%\NSIS\makensis.exe"
if exist "%ProgramFiles(x86)%\NSIS\makensis.exe" set "NSIS=%ProgramFiles(x86)%\NSIS\makensis.exe"
go mod download || exit /b 1
go mod verify || exit /b 1
set "REL="
for /f "delims=" %%v in ('powershell.exe -NoProfile -Command "(Get-Content -Raw -Encoding UTF8 release.json | ConvertFrom-Json).Version"') do set "REL=%%v"
if not defined REL exit /b 1
go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --manifest gui --icon art/SquadPort.ico --product-version %REL% --file-version %REL% --file-description "SquadPort • Игровые комнаты" --product-name SquadPort --original-filename SquadPort.exe || exit /b 1
go test ./... || exit /b 1
go vet ./... || exit /b 1
go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/SquadPort.exe . || exit /b 1
go build -trimpath -ldflags="-s -w" -o dist/Prepare.exe ./cmd/prepare || exit /b 1
copy /y "dist\SquadPort.exe" "dist\SPUpdate.exe" >nul || exit /b 1
if not exist dist\publisher\input mkdir dist\publisher\input
go build -trimpath -ldflags="-s -w" -o dist/publisher/Publisher.exe ./cmd/publish || exit /b 1
copy /y "dist\SquadPort.exe" "dist\publisher\input\" >nul || exit /b 1
for %%n in (ui.html README.txt NOTICES.txt release.json) do copy /y "%%n" "dist\publisher\input\" >nul || exit /b 1
for %%n in (Start.cmd GUIDE.txt) do copy /y "publisher\%%n" "dist\publisher\" >nul || exit /b 1
"%NSIS%" /V3 /DRELEASE=%REL% setup.nsi || exit /b 1
copy /y "dist\SquadPort-Setup-%REL%-x64.exe" "dist\publisher\input\" >nul || exit /b 1
echo Built dist\SquadPort-Setup-%REL%-x64.exe
