# OCR PDF Studio – Windows 64-Bit

## Neu in diesem Update: PDF zusammenführen

Nach der OCR-Verarbeitung gibt es rechts drei Sammelaktionen:

- **PDF zusammenführen**: erstellt `OCR-PDF-Sammeldokument.pdf` aus allen erfolgreich verarbeiteten OCR-PDFs.
- **Alle herunterladen (.ZIP)**: lädt die einzelnen Ergebnis-PDFs gemeinsam als ZIP.
- **Debugbericht anzeigen**: zeigt die vollständigen gespeicherten Fehlermeldungen; der Bericht kann kopiert oder als TXT gespeichert werden.

Die Zusammenführung verwendet pikepdf in der bestehenden OCRmyPDF-Python-Umgebung. Die Seiten werden als PDF-Seitenobjekte übernommen; sie werden nicht gerastert und nicht erneut OCR-bearbeitet. Bestehende PDF-Strukturen wie Dokumentgliederungen, Links und Ebenen werden soweit von pikepdf unterstützt mit übernommen.

Die Reihenfolge des Sammel-PDFs entspricht der Reihenfolge in der linken Warteschlange. Dateien, deren OCR fehlgeschlagen ist, werden übersprungen; die Oberfläche nennt die Anzahl der ausgelassenen Dateien.

## Update installieren

1. OCR PDF Studio über **Beenden ×** oben rechts schließen. Falls die Oberfläche nicht mehr reagiert, `Alt` + `F4` verwenden.
2. Das Update-ZIP in einen neuen, leeren Ordner entpacken.
3. Die enthaltene `OCR-PDF-Studio-Update.exe` in den bestehenden Anwendungsordner kopieren und die bisherige EXE ersetzen. Das ist der Ordner, in dem auch `ocrmypdf-path.txt` liegt.
4. Die neue EXE starten.

**Setup-OCR muss für dieses Update nicht erneut ausgeführt werden.** Die bereits installierte lokale Python-Umgebung bleibt erhalten. In der bisherigen Installation wurde pikepdf bereits als OCRmyPDF-Abhängigkeit eingerichtet.

## OCR-Einstellungen

Die OCR-Ergebnisse werden weiterhin als normale PDF-Dateien erzeugt:

- `--output-type pdf` – keine PDF/A-Neukodierung
- `--optimize 0` – keine Bildoptimierung durch OCRmyPDF
- `--skip-text` – bereits textenthaltende Seiten überspringen (Standard)
- `--redo-ocr` – vorhandene OCR-Textebene bei Bedarf erneuern

Die Quelldateien bleiben unverändert. OCR und PDF-Zusammenführung laufen lokal auf dem Windows-PC.

## Debug und Beenden

- **Fehlerdetails** an einer betroffenen PDF öffnet die vollständige gespeicherte Prozessausgabe.
- **Debugbericht anzeigen** sammelt alle Fehler und bietet Kopieren sowie TXT-Export.
- **Beenden ×** befindet sich oben rechts.

## Technische Komponenten

- OCRmyPDF: https://github.com/ocrmypdf/OCRmyPDF
- Tesseract: https://github.com/tesseract-ocr/tesseract
- pikepdf: https://github.com/pikepdf/pikepdf
- uv: https://docs.astral.sh/uv/

Die Setup-Version installiert pikepdf ausdrücklich zusammen mit OCRmyPDF und pypdfium2. Die Tesseract-Sprachdaten liegen unter `%LOCALAPPDATA%\OCR-PDF-Studio\tessdata`; `TESSDATA_PREFIX` wird direkt auf diesen Ordner gesetzt. Ältere gespeicherte übergeordnete Pfade werden von der Anwendung ebenfalls erkannt.
