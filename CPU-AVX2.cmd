@echo off
setlocal
cd /d "%~dp0"
set "LOG=%CD%\CPU-AVX2.log"
set "REPO=%CD%\Build083\Dagor"
set "VIEW=%CD%\EastDistrict083\samples\dngSceneViewer\viewer"
set "OUT=%REPO%\samples\dngSceneViewer\viewer\windows-x86_64"
if not defined GDEVTOOL goto :tools
where jam.exe >nul 2>&1 || goto :tools
if not exist "%VIEW%\windows-x86_64\dng_scene_viewer-dev.exe" goto :missing
if not exist "%REPO%\samples\dngSceneViewer\prog\jamfile" goto :missing
if exist "%VIEW%\avx2" goto :exists
if exist "%OUT%\dng_scene_viewer-dev.exe" goto :exists
git -C "%REPO%" rev-parse HEAD | findstr /x /c:"0ebc89d5d795f3f96324843abf72c5ca7b8555cf" >nul || goto :missing
echo AVX2 viewer build. This requires full Dagor C++ tools and substantial free space.
echo Additional build only. Close the viewer and InstallAlly before starting.
choice /C YN /M "Build AVX2 viewer"
if not "%ERRORLEVEL%"=="1" exit /b 0
echo Building AOT and viewer. See CPU-AVX2.log
pushd "%REPO%\samples\dngSceneViewer\prog\_aot" || goto :missing
jam.exe -sPlatform=windows -sPlatformArch=x86_64 >"%LOG%" 2>&1
if errorlevel 1 goto :buildfail
popd
pushd "%REPO%\samples\dngSceneViewer\prog" || goto :missing
jam.exe -sPlatform=windows -sPlatformArch=x86_64 -sNeedDasAotCompile=yes -sGlobalCPPopt=/arch:AVX2 >>"%LOG%" 2>&1
if errorlevel 1 goto :buildfail
popd
if not exist "%OUT%\dng_scene_viewer-dev.exe" goto :fail
if exist "%VIEW%\avx2-stage" goto :exists
xcopy "%VIEW%\windows-x86_64\*" "%VIEW%\avx2-stage\" /E /I /Y /Q >>"%LOG%" || goto :fail
xcopy "%OUT%\*" "%VIEW%\avx2-stage\" /E /I /Y /Q >>"%LOG%" || goto :fail
ren "%VIEW%\avx2-stage" avx2 || goto :fail
echo Ready. Test parallel+pool+avx2 or vk+pool+avx2.
pause
exit /b 0
:tools
echo Missing GDEVTOOL or jam.exe. The full Gaijin C++ toolkit is required only for AVX2. See TESTING-RU.md.
goto :stop
:exists
echo Existing optional output found. Preserve or rename it before building. No files replaced.
goto :stop
:missing
echo Missing or incompatible Build083 or EastDistrict083.
goto :stop
:buildfail
popd
:fail
echo Build or staging failed. See CPU-AVX2.log.
:stop
pause
exit /b 1
