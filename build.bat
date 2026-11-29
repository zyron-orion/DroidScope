@echo off
REM Build DroidScope from source on Windows.
REM
REM Requires on PATH:
REM   Go 1.27+        https://go.dev/dl/
REM   MinGW-w64 GCC   https://www.mingw-w64.org/   (cgo is required by Wails)
REM   Node.js 20+     https://nodejs.org/
REM   Wails CLI       go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
REM
REM Usage:
REM   build.bat            build the executable
REM   build.bat clean      rebuild from scratch
REM   build.bat installer  build the executable, then the Inno Setup installer
REM
REM For the installer you also need Inno Setup 6: https://jrsoftware.org/isdl.php

setlocal
cd /d "%~dp0"

where go >nul 2>nul
if errorlevel 1 (
  echo.
  echo go was not found on PATH. Install Go 1.27 or newer.
  exit /b 1
)

where wails >nul 2>nul
if errorlevel 1 (
  echo.
  echo wails was not found on PATH. Install it with:
  echo   go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
  echo and make sure %%GOPATH%%\bin is on PATH.
  exit /b 1
)

where npm >nul 2>nul
if errorlevel 1 (
  echo.
  echo npm was not found on PATH. Install Node.js 20 or newer.
  exit /b 1
)

REM wails build runs the frontend build itself and creates dist/, which main.go
REM embeds. Nothing else needs to run first, even in a fresh clone.
if /i "%1"=="clean" (
  echo Building clean...
  wails build -clean
) else (
  echo Building...
  wails build
)
if errorlevel 1 exit /b 1

echo.
echo Verifying the backend compiles on its own...
go build ./...
if errorlevel 1 exit /b 1

echo Running the test suite...
go test ./...
if errorlevel 1 (
  echo.
  echo Tests failed. The executable was still produced, but review the output above.
  exit /b 1
)

if /i "%1"=="installer" (
  echo.
  where iscc >nul 2>nul
  if errorlevel 1 (
    echo iscc was not found. Install Inno Setup 6 and add it to PATH:
    echo   https://jrsoftware.org/isdl.php
    exit /b 1
  )
  iscc "installer\DroidScope.iss"
  if errorlevel 1 exit /b 1
  echo.
  echo Installer written to installer\Output\
)

echo.
echo Done.
echo   Executable: build\bin\DroidScope.exe
endlocal
