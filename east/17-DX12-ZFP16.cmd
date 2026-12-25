@echo off
cd /d "%~dp0"
"%~dp0EastDistrictAlly.exe" parallel+pool+gpufx+warm+zfp16
