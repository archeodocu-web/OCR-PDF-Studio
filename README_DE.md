# OCR PDF Studio – Windows-Neustartpaket (WinGet-frei)

Diese Version enthält eine grafische Batch-Oberfläche. Links werden PDFs per Drag-and-drop gesammelt; rechts erscheinen nach der Verarbeitung die Ergebnisse mit Einzel-Download und einem ZIP-Download für den gesamten Stapel.

## Wichtig: Dieses Paket braucht kein WinGet

Die bisherige Einrichtung ist fehlgeschlagen, weil `winget` auf dem Windows-PC nicht vorhanden ist. Diese Version verwendet WinGet **überhaupt nicht**.

## Installation

1. Das ZIP vollständig in einen **neuen Ordner** entpacken, zum Beispiel `OCR-PDF-Studio-Neustart-20261214`. Nicht in den alten, gesperrten Programmordner entpacken.
2. `Setup-OCR.bat` doppelklicken.
3. Falls Tesseract noch nicht installiert ist, lädt das Setup den Windows-Installer herunter und öffnet ihn. Den vorgeschlagenen Installationspfad beibehalten; der Installer kann eine Windows-Administratorbestätigung anzeigen.
4. Das Setup installiert `uv` über den offiziellen Astral-PowerShell-Installer, legt die Python-Umgebung mit OCRmyPDF und pypdfium2 unter `%LOCALAPPDATA%\OCR-PDF-Studio\ocr-env` an. Der Downloadordner wird dadurch nicht mit den vielen Python-Unterordnern gefüllt.
5. Nach der Meldung **„Einrichtung erfolgreich abgeschlossen“** das Fenster schließen und `OCR-PDF-Studio-Update.exe` starten.

Die Setup-Datei lädt die deutschen und englischen Tesseract-Sprachdaten bei Bedarf nach. Sie schreibt die tatsächlichen Pfade in `tesseract-path.txt`, `tessdata-path.txt` und `ocrmypdf-path.txt`; die EXE liest diese Pfade direkt aus. Die Tesseract-Sprachdaten werden unter `%LOCALAPPDATA%\OCR-PDF-Studio\tessdata` abgelegt; `TESSDATA_PREFIX` zeigt auf den übergeordneten Ordner. Dadurch sind keine Schreibrechte im Tesseract-Installationsordner nötig. Ein globaler PATH-Eintrag ist für die Anwendung nicht erforderlich.

## Bedienung

- Links PDFs per Drag-and-drop ablegen oder über **Dateien auswählen** hinzufügen.
- Sprache Deutsch, Englisch oder Deutsch + Englisch auswählen.
- Standardmodus **Vorhandenen Text überspringen** verwenden. Bereits durchsuchbare Seiten bleiben so unangetastet.
- Optional **Vorhandene OCR-Textebene erneuern** nutzen, wenn ein Dokument bereits eine fehlerhafte OCR-Schicht besitzt.
- **Alle PDFs verarbeiten** anklicken.
- Rechts fertige PDFs einzeln herunterladen oder **Alle herunterladen (.ZIP)** wählen.

## PDF-Größen und Bildtreue

Die Verarbeitung verwendet OCRmyPDF mit:

- `--output-type pdf` – normale PDF-Ausgabe, keine PDF/A-Neukodierung
- `--optimize 0` – keine Bildoptimierung durch OCRmyPDF
- `--skip-text` – bereits textenthaltende Seiten überspringen (Standard)
- `--redo-ocr` – vorhandene OCR-Schicht optional erneuern

Die ursprünglichen PDF-Seitenbilder werden nicht absichtlich herunterskaliert oder durch eine aggressive Kompression ersetzt. Die Texterkennung selbst ergänzt eine üblicherweise kleine Textschicht. Eine feste maximale Größensteigerung kann bei beliebigen PDFs nicht garantiert werden.

## Alte Programmordner entsperren

Wenn eine ältere Version noch läuft, zuerst `Beenden-und-Entsperren.bat` doppelklicken. Das beendet nur bekannte Prozesse der OCR-PDF-Studio-Versionen. Danach einige Sekunden warten und den alten Programmordner erneut löschen oder verschieben.

Bei dieser neuen Version steht außerdem unten in der Oberfläche **Anwendung beenden**. Darüber wird der lokale Server regulär geschlossen und temporäre Sitzungsdateien werden entfernt.

## Fehlerprotokoll

- Setup-Protokoll: `Setup-OCR.log` im Programmordner
- Anwendungsprotokoll: `%APPDATA%\OCR-PDF-Studio\app.log`

## Technische Basis

- OCRmyPDF: https://github.com/ocrmypdf/OCRmyPDF
- Tesseract: https://github.com/tesseract-ocr/tesseract
- Windows-Installer für Tesseract: UB Mannheim (vom Tesseract-Projekt als Windows-Installerquelle dokumentiert)
- uv: https://docs.astral.sh/uv/

Die App verarbeitet die Dateien lokal auf dem Windows-PC. PDFs werden nicht an einen OCR-Webdienst übertragen.


## Debug-Menü und Fehlerbericht

Fehlgeschlagene Dateien zeigen jetzt eine Schaltfläche **„Fehlerdetails anzeigen“**. Dort stehen die vollständige OCRmyPDF-Ausgabe, der verwendete Sprachcode, die Tesseract-Pfade, die verfügbare Sprachliste und die Prozessparameter. Über **„Debugbericht“** werden alle Fehler gesammelt angezeigt. Der Bericht lässt sich kopieren oder als TXT speichern und anschließend zur Fehleranalyse weitergeben.

## Korrektur für Tesseract unter Windows

Ältere Setup-Versionen speicherten `TESSDATA_PREFIX` als übergeordneten Ordner. Einige Windows-Tesseract-Builds führen dann Sprachen als `tessdata\deu` und `tessdata\eng` auf. OCRmyPDF erwartet aber reine Einträge `deu` und `eng`. Die neue Anwendung zeigt `TESSDATA_PREFIX` direkt auf den tatsächlichen `tessdata`-Ordner und übernimmt die benötigten `configs`-Dateien (`hocr`, `txt`) aus der Tesseract-Installation, damit OCRmyPDF die Sprachpakete korrekt erkennt.

## Update einer bereits installierten Version

Für diesen Fehlerfix muss das Setup **nicht** erneut ausgeführt werden. Die neue Datei `OCR-PDF-Studio-Update.exe` ersetzt nur die bisherige EXE im bestehenden Ordner `ocr-pdf-studio`. Die Dateien `ocrmypdf-path.txt`, `tesseract-path.txt` und `tessdata-path.txt` müssen dort erhalten bleiben. Vor dem Ersetzen die alte Studio-Anwendung über **„Beenden ×“** schließen.
