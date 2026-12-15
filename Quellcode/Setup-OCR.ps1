# OCR PDF Studio - Einrichtung ohne WinGet
# Installiert Tesseract (falls erforderlich), uv, ein lokales Python und OCRmyPDF.
# Die OCR-Python-Umgebung wird im Unterordner .ocr-env neben dieser Anwendung abgelegt.

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$AppDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$EngineRoot = Join-Path $env:LOCALAPPDATA 'OCR-PDF-Studio'
$EngineDir = Join-Path $EngineRoot 'ocr-env'
$TesseractPathFile = Join-Path $AppDir 'tesseract-path.txt'
$TessDataDir = Join-Path $env:LOCALAPPDATA 'OCR-PDF-Studio\tessdata'
$TessDataPrefix = $TessDataDir
$TessDataPathFile = Join-Path $AppDir 'tessdata-path.txt'
$OCRmyPDFPathFile = Join-Path $AppDir 'ocrmypdf-path.txt'
$TempDir = Join-Path $env:TEMP 'OCR-PDF-Studio-Setup'
$TranscriptPath = Join-Path $AppDir 'Setup-OCR.log'

try {
    Start-Transcript -Path $TranscriptPath -Append | Out-Null
} catch {
    # Die Einrichtung soll nicht an einem nicht beschreibbaren Log scheitern.
}

function Write-Step([string]$Message) {
    Write-Host ''
    Write-Host $Message -ForegroundColor Cyan
}

function Find-Tesseract {
    $candidates = @()

    if (Test-Path $TesseractPathFile) {
        $saved = (Get-Content -LiteralPath $TesseractPathFile -Raw -ErrorAction SilentlyContinue).Trim()
        if ($saved) { $candidates += $saved }
    }

    $command = Get-Command 'tesseract.exe' -ErrorAction SilentlyContinue
    if ($command -and $command.Source) { $candidates += $command.Source }
    $command = Get-Command 'tesseract' -ErrorAction SilentlyContinue
    if ($command -and $command.Source) { $candidates += $command.Source }

    $programFiles = $env:ProgramFiles
    $programFilesX86 = ${env:ProgramFiles(x86)}
    $localAppData = $env:LOCALAPPDATA
    $candidates += @(
        (Join-Path $programFiles 'Tesseract-OCR\tesseract.exe'),
        (Join-Path $programFilesX86 'Tesseract-OCR\tesseract.exe'),
        (Join-Path $localAppData 'Programs\Tesseract-OCR\tesseract.exe'),
        (Join-Path $localAppData 'Tesseract-OCR\tesseract.exe')
    )

    # Auch Installationspfade aus den Windows-Uninstall-Einträgen berücksichtigen.
    $registryRoots = @(
        'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
        'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
        'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'
    )
    foreach ($root in $registryRoots) {
        $entries = Get-ItemProperty -Path $root -ErrorAction SilentlyContinue
        foreach ($entry in $entries) {
            if ($entry.DisplayName -match 'Tesseract') {
                if ($entry.InstallLocation) {
                    $candidates += (Join-Path $entry.InstallLocation 'tesseract.exe')
                }
            }
        }
    }

    foreach ($candidate in ($candidates | Where-Object { $_ } | Select-Object -Unique)) {
        if (Test-Path -LiteralPath $candidate -PathType Leaf) {
            return (Resolve-Path -LiteralPath $candidate).Path
        }
    }
    return $null
}

function Find-Uv {
    $command = Get-Command 'uv.exe' -ErrorAction SilentlyContinue
    if ($command -and $command.Source) { return $command.Source }

    $candidates = @(
        (Join-Path $env:USERPROFILE '.local\bin\uv.exe'),
        (Join-Path $env:LOCALAPPDATA 'Programs\uv\uv.exe'),
        (Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet\Links\uv.exe'),
        (Join-Path $env:USERPROFILE '.cargo\bin\uv.exe')
    )
    foreach ($candidate in $candidates) {
        if ($candidate -and (Test-Path -LiteralPath $candidate -PathType Leaf)) {
            return (Resolve-Path -LiteralPath $candidate).Path
        }
    }
    return $null
}

function Download-File([string]$Url, [string]$Destination) {
    Write-Host "Lade herunter: $Url" -ForegroundColor DarkGray
    Invoke-WebRequest -Uri $Url -OutFile $Destination -UseBasicParsing
    if (-not (Test-Path -LiteralPath $Destination -PathType Leaf)) {
        throw "Download fehlgeschlagen: $Destination"
    }
    if ((Get-Item -LiteralPath $Destination).Length -lt 100KB) {
        throw "Die heruntergeladene Datei ist unerwartet klein: $Destination"
    }
}

try {
    Write-Host 'OCR PDF Studio - Einrichtung ohne WinGet' -ForegroundColor Cyan
    Write-Host 'Diese Einrichtung benötigt eine Internetverbindung. Administratorrechte können beim Tesseract-Installer erforderlich sein.'
    Write-Host "Anwendungsordner: $AppDir"

    New-Item -ItemType Directory -Force -Path $TempDir | Out-Null

    # 1. Tesseract: vorhandene Installation verwenden, ansonsten den geprüften Windows-Installer laden.
    Write-Step '[1/3] Prüfe Tesseract OCR ...'
    $tesseract = Find-Tesseract
    if (-not $tesseract) {
        $installer = Join-Path $TempDir 'tesseract-ocr-w64-setup-5.5.3.20260724.exe'
        $tesseractUrl = 'https://github.com/tesseract-ocr/tesseract/releases/download/5.5.3/tesseract-ocr-w64-setup-5.5.3.20260724.exe'
        $expectedHash = 'BEE9E3434BD94FD65387D9BE28CD467A41F61B1275383B55B0F59A1331270AE4'

        if (-not (Test-Path -LiteralPath $installer -PathType Leaf)) {
            Download-File $tesseractUrl $installer
        }
        $actualHash = (Get-FileHash -LiteralPath $installer -Algorithm SHA256).Hash.ToUpperInvariant()
        if ($actualHash -ne $expectedHash) {
            Remove-Item -LiteralPath $installer -Force -ErrorAction SilentlyContinue
            throw 'Die Prüfsumme des Tesseract-Installers stimmt nicht. Die Datei wurde verworfen.'
        }

        Write-Host 'Tesseract wird jetzt mit seinem normalen Windows-Installationsfenster eingerichtet.' -ForegroundColor Yellow
        Write-Host 'Bitte den vorgeschlagenen Installationspfad beibehalten (normalerweise C:\Program Files\Tesseract-OCR).'
        Write-Host 'Eine manuelle Sprachauswahl ist nicht nötig; Deutsch und Englisch werden anschließend separat eingerichtet.'
        $process = Start-Process -FilePath $installer -Wait -PassThru
        if ($process.ExitCode -ne 0) {
            throw "Der Tesseract-Installer wurde mit Exitcode $($process.ExitCode) beendet."
        }
        $tesseract = Find-Tesseract
        if (-not $tesseract) {
            throw 'Tesseract wurde nach dem Installer nicht gefunden. Bitte Tesseract im Standardordner installieren und Setup-OCR.bat erneut starten.'
        }
        Remove-Item -LiteralPath $installer -Force -ErrorAction SilentlyContinue
    }

    $tesseract = (Resolve-Path -LiteralPath $tesseract).Path

    # Sprachdaten im Benutzerprofil ablegen, damit keine Schreibrechte in
    # C:\Program Files\Tesseract-OCR erforderlich sind.
    New-Item -ItemType Directory -Force -Path $TessDataDir | Out-Null
    foreach ($language in @('eng', 'deu')) {
        $languageFile = Join-Path $TessDataDir ($language + '.traineddata')
        if (-not (Test-Path -LiteralPath $languageFile -PathType Leaf) -or (Get-Item -LiteralPath $languageFile).Length -lt 100KB) {
            $languageUrl = "https://github.com/tesseract-ocr/tessdata_fast/raw/refs/heads/main/$language.traineddata"
            Download-File $languageUrl $languageFile
        }
    }

    # OCRmyPDF benötigt die Tesseract-Konfigurationen hocr und txt.
    $sourceConfigDir = Join-Path (Split-Path -Parent $tesseract) 'tessdata\configs'
    $targetConfigDir = Join-Path $TessDataDir 'configs'
    New-Item -ItemType Directory -Force -Path $targetConfigDir | Out-Null
    foreach ($configName in @('hocr', 'txt')) {
        $sourceConfig = Join-Path $sourceConfigDir $configName
        if (Test-Path -LiteralPath $sourceConfig -PathType Leaf) {
            Copy-Item -LiteralPath $sourceConfig -Destination (Join-Path $targetConfigDir $configName) -Force
        }
    }

    # Pfaddatei ohne BOM, damit die Go-EXE ihn sicher einlesen kann.
    [System.IO.File]::WriteAllText($TesseractPathFile, $tesseract, [System.Text.Encoding]::ASCII)
    [System.IO.File]::WriteAllText($TessDataPathFile, $TessDataPrefix, [System.Text.Encoding]::ASCII)
    Write-Host "Tesseract gefunden: $tesseract" -ForegroundColor Green

    # 2. uv: Installation über den offiziellen Astral-Installer, ausdrücklich ohne WinGet.
    Write-Step '[2/3] Prüfe uv / Python-Verwaltung ...'
    $uv = Find-Uv
    if (-not $uv) {
        Write-Host 'Installiere uv über den offiziellen PowerShell-Installer (ohne WinGet) ...' -ForegroundColor Yellow
        $uvInstaller = Invoke-RestMethod -Uri 'https://astral.sh/uv/install.ps1'
        Invoke-Expression $uvInstaller
        $uv = Find-Uv
    }
    if (-not $uv) {
        throw 'uv konnte nicht installiert oder gefunden werden. Prüfe die Internetverbindung und starte Setup-OCR.bat erneut.'
    }
    $uvBin = Split-Path -Parent $uv
    $env:PATH = $uvBin + [IO.Path]::PathSeparator + $env:PATH
    Write-Host "uv gefunden: $uv" -ForegroundColor Green

    # 3. OCRmyPDF in einer privaten virtuellen Umgebung im Benutzerprofil installieren.
    # Dadurch wächst der Downloads-Ordner nicht um die Python-Laufzeit und Paketdateien.
    Write-Step '[3/3] Installiere OCRmyPDF in der lokalen Anwendungsumgebung ...'
    New-Item -ItemType Directory -Force -Path $EngineRoot | Out-Null
    $pythonExe = Join-Path $EngineDir 'Scripts\python.exe'
    if (-not (Test-Path -LiteralPath $pythonExe -PathType Leaf)) {
        if (Test-Path -LiteralPath $EngineDir) {
            Remove-Item -LiteralPath $EngineDir -Recurse -Force
        }
        & $uv venv --python 3.13 $EngineDir
        if ($LASTEXITCODE -ne 0) {
            throw "uv konnte die lokale Python-Umgebung nicht anlegen (Exitcode $LASTEXITCODE)."
        }
    }

    if (-not (Test-Path -LiteralPath $pythonExe -PathType Leaf)) {
        throw "Die lokale Python-Umgebung ist unvollständig: $pythonExe fehlt."
    }

    & $uv pip install --python $pythonExe --upgrade ocrmypdf pypdfium2 pikepdf
    if ($LASTEXITCODE -ne 0) {
        throw "OCRmyPDF / pypdfium2 / pikepdf konnten nicht installiert werden (Exitcode $LASTEXITCODE)."
    }

    $ocrExe = Join-Path $EngineDir 'Scripts\ocrmypdf.exe'
    if (-not (Test-Path -LiteralPath $ocrExe -PathType Leaf)) {
        throw "OCRmyPDF wurde nicht angelegt: $ocrExe"
    }
    $versionOutput = & $ocrExe --version 2>&1
    if ($LASTEXITCODE -ne 0) {
        throw "OCRmyPDF konnte nicht gestartet werden: $versionOutput"
    }
    [System.IO.File]::WriteAllText($OCRmyPDFPathFile, $ocrExe, [System.Text.Encoding]::ASCII)

    $env:PATH = (Split-Path -Parent $tesseract) + [IO.Path]::PathSeparator + $env:PATH
    $env:TESSDATA_PREFIX = $TessDataPrefix
    $languages = & $tesseract --list-langs 2>&1 | Out-String
    if ($languages -notmatch '(?m)^deu\s*$' -or $languages -notmatch '(?m)^eng\s*$') {
        throw "Tesseract wurde gefunden, aber deu/eng sind nicht beide verfügbar. Ausgabe:`n$languages"
    }

    Write-Host ''
    Write-Host 'Einrichtung erfolgreich abgeschlossen.' -ForegroundColor Green
    $versionText = ($versionOutput | Out-String).Trim()
    Write-Host "OCRmyPDF: $versionText"
    Write-Host "Tesseract: $tesseract"
    Write-Host "OCRmyPDF und Python: $EngineDir"
    Write-Host "Tesseract-Sprachdaten: $TessDataDir"
    Write-Host 'Du brauchst WinGet nicht. Schließe dieses Fenster und starte OCR-PDF-Studio-Update.exe.'
    Write-Host ''
    Read-Host 'Enter zum Schließen' | Out-Null
}
catch {
    Write-Host ''
    Write-Host 'EINRICHTUNG FEHLGESCHLAGEN' -ForegroundColor Red
    Write-Host $_.Exception.Message -ForegroundColor Red
    Write-Host "Details (falls verfügbar): $TranscriptPath" -ForegroundColor Yellow
    Write-Host ''
    Read-Host 'Enter zum Schließen' | Out-Null
    exit 1
}
finally {
    try { Stop-Transcript | Out-Null } catch { }
}
