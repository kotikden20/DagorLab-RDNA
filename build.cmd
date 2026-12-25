@echo off
cd /d "%~dp0"
setlocal
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go test ./... || exit /b 1
go build -trimpath -buildvcs=false -o wt/DagorLabWT.exe ./wt/src || exit /b 1
go build -trimpath -buildvcs=false -o east/InstallAlly.exe ./east/src/builder || exit /b 1
go build -trimpath -buildvcs=false -o east/EastDistrictAlly.exe ./east/src/viewer || exit /b 1
go build -trimpath -buildvcs=false -o east/Frames10.exe ./east/src/frames || exit /b 1
echo Build completed.
