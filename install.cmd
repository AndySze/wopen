@echo off
setlocal
rem One-command installer for the "open" command from wopen.
rem Usage: install.cmd              (install)
rem        install.cmd -Uninstall   (remove)
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0install.ps1" %*
exit /b %ERRORLEVEL%
