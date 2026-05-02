@echo off
echo Building geozoneindex for Linux...

set CGO_ENABLED=0
set GOOS=linux
set GOARCH=amd64

go build -ldflags="-s -w" -o geozoneindex ./cmd/demo

if %errorlevel% neq 0 (
    echo.
    echo Build failed.
    pause
    exit /b %errorlevel%
)

echo.
echo Build successful: geozoneindex
pause
