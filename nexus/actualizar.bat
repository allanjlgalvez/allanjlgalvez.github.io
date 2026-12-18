@echo off
setlocal
title NEXUS - Actualizar
cd /d "%~dp0"
set "URL=https://github.com/allanjlgalvez/allanjlgalvez.github.io/releases/download/nexus-latest"
set "REPO=https://github.com/allanjlgalvez/allanjlgalvez.github.io.git"
set "RAMA=ccr-04ee6d84-hyehhm"

echo.
echo   ============================================
echo     NEXUS - instalar / actualizar
echo   ============================================
echo   Carpeta: %CD%
echo   Tus datos (carpeta "datos") NO se tocan.
echo.

where curl >nul 2>nul || (
  echo   ERROR: Windows no tiene curl. Necesitas Windows 10 o superior.
  pause & exit /b 1
)

rem Go y Git sirven para compilar NEXUS en esta PC. Lo que se compila aqui no lo
rem bloquea "Control inteligente de aplicaciones" de Windows 11; lo descargado si.
set "GO="
for /f "delims=" %%G in ('where go 2^>nul') do if not defined GO set "GO=%%G"
if not defined GO if exist "%ProgramFiles%\Go\bin\go.exe" set "GO=%ProgramFiles%\Go\bin\go.exe"
set "GIT="
for /f "delims=" %%G in ('where git 2^>nul') do if not defined GIT set "GIT=%%G"
if not defined GIT if exist "%ProgramFiles%\Git\cmd\git.exe" set "GIT=%ProgramFiles%\Git\cmd\git.exe"

tasklist /fi "imagename eq nexus.exe" 2>nul | find /i "nexus.exe" >nul && (
  echo   Cerrando NEXUS...
  taskkill /im nexus.exe /f >nul 2>nul
  timeout /t 2 /nobreak >nul
)

set "VER=local"
if exist version.nuevo del version.nuevo
curl -fsL -o version.nuevo "%URL%/version.txt"
if exist version.nuevo set /p VER=<version.nuevo
if exist nexus.nuevo.exe del nexus.nuevo.exe

if not defined GO goto :sin_go
if not defined GIT goto :sin_go

:compilar
echo   Descargando el codigo y compilando NEXUS %VER% en esta PC...
set "SRC=%~dp0codigo"
if not exist "%SRC%\.git" set "SRC=%~dp0.fuente"
if not exist "%SRC%\.git" "%GIT%" clone -q --depth 1 -b %RAMA% "%REPO%" "%SRC%"
if not exist "%SRC%\.git" goto :fallo_compilar
"%GIT%" -C "%SRC%" fetch -q origin %RAMA%
if errorlevel 1 goto :fallo_compilar
rem Se compila una copia limpia del codigo publicado (no toca la carpeta del codigo).
set "TMPB=%TEMP%\nexus-build-%RANDOM%"
mkdir "%TMPB%"
"%GIT%" -C "%SRC%" archive FETCH_HEAD nexus | tar -x -C "%TMPB%"
if not exist "%TMPB%\nexus\go.mod" goto :fallo_compilar
pushd "%TMPB%\nexus"
set "CGO_ENABLED=0"
"%GO%" build -trimpath -ldflags "-s -w -X main.version=%VER%" -o "%~dp0nexus.nuevo.exe" .
popd
rmdir /s /q "%TMPB%" >nul 2>nul
if not exist nexus.nuevo.exe goto :fallo_compilar
goto :instalar

:sin_go
echo   Aviso: no se encontro Go o Git en esta PC; se descarga el programa ya compilado.
echo   Si Windows lo bloquea (Control inteligente de aplicaciones), instala Go y Git
echo   con este comando y vuelve a correr actualizar.bat:
echo     winget install GoLang.Go Git.Git
echo.
goto :descargar

:fallo_compilar
if defined TMPB rmdir /s /q "%TMPB%" >nul 2>nul
echo.
echo   Aviso: no se pudo compilar; se descarga el programa ya compilado.
echo   Windows podria bloquearlo (Control inteligente de aplicaciones).
echo.

:descargar
echo   Descargando la ultima version...
curl -fL --progress-bar -o nexus.nuevo.exe "%URL%/nexus.exe"
if errorlevel 1 goto :error

:instalar
rem Windows 11 (Control inteligente de aplicaciones) decide archivo por archivo si deja
rem abrir un programa sin firma. Si la version nueva no arranca, se conserva la actual.
nexus.nuevo.exe -h >nul 2>nul
if errorlevel 1 goto :bloqueado
if exist nexus.exe move /y nexus.exe nexus.anterior.exe >nul
move /y nexus.nuevo.exe nexus.exe >nul
curl -fsL -o LEEME.md "%URL%/LEEME.md"
if exist version.nuevo move /y version.nuevo version.txt >nul
echo.
echo   Listo: NEXUS %VER%
echo   (la version anterior quedo como nexus.anterior.exe)
echo.
rem Acceso directo con icono en el escritorio (solo si no existe)
powershell -NoProfile -ExecutionPolicy Bypass -Command "$d=[Environment]::GetFolderPath('Desktop'); $l=Join-Path $d 'NEXUS.lnk'; if(-not (Test-Path $l)){ $s=(New-Object -ComObject WScript.Shell).CreateShortcut($l); $s.TargetPath='%~dp0nexus.exe'; $s.WorkingDirectory='%~dp0'; $s.IconLocation='%~dp0nexus.exe,0'; $s.Description='NEXUS - contactos'; $s.Save(); Write-Host '  Acceso directo NEXUS creado en el escritorio.' }" 2>nul
rem Refresca el cache de iconos de Windows para que se vea el icono nuevo
ie4uinit.exe -show >nul 2>nul
start "" "%~dp0nexus.exe"

rem Este mismo archivo tambien se actualiza, al final y en segundo plano.
curl -fsL -o actualizar.nuevo "%URL%/actualizar.bat"
if exist actualizar.nuevo start "" /min cmd /c "timeout /t 2 /nobreak >nul & move /y actualizar.nuevo actualizar.bat >nul"
timeout /t 3 >nul
exit /b 0

:bloqueado
del nexus.nuevo.exe >nul 2>nul
if exist version.nuevo del version.nuevo
echo.
echo   Windows bloqueo la version nueva (Control inteligente de aplicaciones).
echo   NO se cambio nada: sigues con la version que ya tenias.
echo.
if exist nexus.exe start "" "%~dp0nexus.exe"
pause
exit /b 1

:error
echo.
echo   ERROR: no se pudo descargar. Revisa tu conexion a internet.
if exist nexus.nuevo.exe del nexus.nuevo.exe
if exist version.nuevo del version.nuevo
pause
exit /b 1
