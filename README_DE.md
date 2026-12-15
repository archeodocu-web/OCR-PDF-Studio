# OCR PDF Studio – PPI-Auswahl (Windows 64-Bit)

## Neu: Seitenauflösung beim OCR-Lauf auswählen

Links unter **Verarbeitungsoptionen** gibt es jetzt die Auswahl **Seitenauflösung (PPI / DPI)**:

| Auswahl | Zweck |
|---|---|
| Original | Keine Änderung an der PDF-Auflösung (Standard) |
| 300 PPI | Hohe Druckqualität, große Dateien |
| 240 PPI | Sehr gute Detailtreue |
| 200 PPI | Ausgewogener Kompromiss |
| 150 PPI | Kompaktere Ausgabe |
| 144 PPI | Deutlich kompakter, für feine Schrift eingeschränkt |
| 120 PPI | Starke Reduktion |
| 96 PPI | Eher Bildschirmdarstellung; Kleinschrift kann leiden |

Die gewählte Auflösung wird vor der OCR angewendet. Die PDF-Seiten werden mit PDFium auf den gewählten PPI-Wert gerendert und als kompakte JPEG-Bildseiten neu aufgebaut. Anschließend ergänzt OCRmyPDF die unsichtbare, durchsuchbare Textebene.

### Wichtiger Hinweis zur Rasterung

- **Original** lässt die Seite unverändert und ist die sichere Standardoption.
- Bei einer festen PPI-Auswahl wird die gesamte sichtbare Seite gerastert. Vorhandener Vektortext, Vektorgrafiken, Links, Formulare und Annotationen werden dadurch Teil des Seitenbildes.
- Die hochgeladenen Quelldateien werden nicht verändert. Nur das erzeugte OCR-Ergebnis erhält die gewählte Auflösung.
- Der Render-Schritt bewahrt Seitenreihenfolge und physische Seitengrößen.
- JPEG-Qualität 88 mit 4:4:4-Farbabtastung wird verwendet, um kleine farbige Beschriftungen und Kartenlinien besser zu erhalten.

Für detailreiche Rollenspielkarten, Atlanten und kleine Schrift sind **200 oder 240 PPI** ein sinnvoller Startpunkt. 144 PPI reduziert die Bilddaten stärker, kann aber kleine Ortsnamen und Legenden sichtbar verschlechtern. 96 PPI sollte nur gewählt werden, wenn Bildschirmgröße wichtiger ist als Detailtreue.

## Vorhandene Funktionen

- PDF-Dateien per Drag & Drop hinzufügen und als Batch verarbeiten.
- Deutsch, Englisch oder beide OCR-Sprachen.
- Vorhandene Textebene überspringen oder vorhandene OCR erneuern.
- Einzelne Ergebnisdateien herunterladen.
- Alle Ergebnisse als ZIP herunterladen.
- Erfolgreiche OCR-PDFs zu einem Sammel-PDF zusammenführen.
- Fehlermeldungen pro Datei anzeigen und Gesamtbericht kopieren oder als TXT speichern.
- Lokale Verarbeitung und Beenden-Schaltfläche oben rechts.

## Update installieren

1. OCR PDF Studio über **Beenden ×** schließen. Falls nötig `Alt` + `F4`.
2. Das Update-ZIP in einen neuen Ordner entpacken.
3. `OCR-PDF-Studio-PPI-Update.exe` in den bestehenden Anwendungsordner kopieren und dort die bisherige EXE ersetzen. Das ist der Ordner, in dem auch `ocrmypdf-path.txt` liegt.
4. Die neue EXE starten.

**Setup-OCR muss für dieses Update nicht erneut ausgeführt werden.** Die vorhandene OCR-Umgebung bleibt bestehen. Für die PPI-Funktion werden die bereits eingerichteten Pakete `pypdfium2` und Pillow aus der lokalen Python-Umgebung verwendet.

## Technische Komponenten

- OCRmyPDF: https://github.com/ocrmypdf/OCRmyPDF
- Tesseract: https://github.com/tesseract-ocr/tesseract
- pypdfium2: https://github.com/pypdfium2-team/pypdfium2
- uv: https://docs.astral.sh/uv/
