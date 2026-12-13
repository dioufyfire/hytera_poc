@echo off
rem Double-cliquer ici pour preparer la radio branchee.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0preparer-radio.ps1" %*
set code=%errorlevel%
if not defined PTT_TOKEN pause
exit /b %code%
