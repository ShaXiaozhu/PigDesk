@echo off
setlocal
cd /d "%~dp0"
set "PATH=%~dp0platform-tools;%PATH%"
where adb >nul 2>&1 || (echo Android SDK platform-tools required. & pause & exit /b 1)
adb -d get-state | findstr /x device >nul || (echo Connect one authorized USB test phone. & pause & exit /b 1)
set "EMULATED="
for /f %%a in ('adb -d shell getprop ro.kernel.qemu') do set "EMULATED=%%a"
if "%EMULATED%"=="1" (echo Emulator detected. & pause & exit /b 1)
adb -d shell "mkdir /data/local/tmp/pigdesk-relay-lab" || (echo Test directory already exists or permission denied. & pause & exit /b 1)
adb -d push samples/. /data/local/tmp/pigdesk-relay-lab/ || goto failed
adb -d shell CLASSPATH=/data/local/tmp/pigdesk-relay-lab/lab.jar app_process /system/bin RelayDecode >result.txt 2>&1
if errorlevel 1 goto failed
findstr /c:"Android decode lossless=true" result.txt >nul || goto failed
type result.txt
adb -d shell rm -r /data/local/tmp/pigdesk-relay-lab
pause
exit /b 0
:failed
adb -d shell rm -r /data/local/tmp/pigdesk-relay-lab
echo Test failed. Check console and result.txt if present.
pause
exit /b 1
