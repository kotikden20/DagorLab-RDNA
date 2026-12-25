@echo off
echo Optional: install Git for Windows and 7-Zip via Windows Package Manager.
where winget.exe >nul 2>nul
if errorlevel 1 goto manual
winget install --id Git.Git --exact --source winget
winget install --id 7zip.7zip --exact --source winget
echo Review results above. Close this window, then open InstallAlly.exe.
pause
exit /b
:manual
echo Install Git for Windows and 7-Zip x64 from https://git-scm.com/ and https://www.7-zip.org/
pause
