@ECHO off
REM Relocatable shim written into the staged runtime's node_modules\.bin by
REM scripts/stage-runtime.mjs. The LSP runs with cwd = the open workspace and
REM cmd.exe looks in the current directory before PATH, so never run a bare
REM `node` from here: use the absolute Node the OpenHarness sidecar resolved
REM (OPENHARNESS_NODE) and, in the fallback, turn the cwd lookup off.
SETLOCAL
SET NoDefaultCurrentDirectoryInExePath=1
IF NOT DEFINED OPENHARNESS_NODE GOTO pathnode
"%OPENHARNESS_NODE%" "%~dp0..\typescript-language-server\lib\cli.mjs" %*
EXIT /B %ERRORLEVEL%
:pathnode
node "%~dp0..\typescript-language-server\lib\cli.mjs" %*
