@echo off
setlocal
cd /d "%~dp0"
set "GOAMD64=v1"
if /I "%~1"=="v2" set "GOAMD64=v2"
if /I "%~1"=="v3" set "GOAMD64=v3"
if /I "%~1"=="v4" set "GOAMD64=v4"
if not "%~1"=="" if /I not "%~1"=="%GOAMD64%" goto usage
where go.exe >nul 2>&1 || goto usage
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
set "D=cpu-builds\%GOAMD64%"
echo Compiling tools for %GOAMD64% in %D%
go test -count=1 ./... || goto fail
go build -trimpath -buildvcs=false -o "%D%\DagorLabWT.exe" ./wt/src || goto fail
go build -trimpath -buildvcs=false -o "%D%\InstallAlly.exe" ./east/src/builder || goto fail
go build -trimpath -buildvcs=false -o "%D%\EastDistrictAlly.exe" ./east/src/viewer || goto fail
go build -trimpath -buildvcs=false -o "%D%\Frames10.exe" ./east/src/frames || goto fail
go version -m "%D%\EastDistrictAlly.exe"
echo Done. No game files were changed.
exit /b 0
:usage
echo Usage: BUILD-CPU.cmd v1, v2, v3 or v4. Requires Go 1.23 or later for Windows x64.
exit /b 1
:fail
echo Build or CPU compatibility test failed. Try v1. Do not use incomplete output.
exit /b 1
