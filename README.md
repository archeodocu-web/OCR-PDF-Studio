# OCR PDF Studio

### A simple, local and efficient way to make PDFs searchable.

OCR PDF Studio is a small desktop application designed to make scanned PDF documents searchable without unnecessary complexity, inflated file sizes, annoying advertisements or unwanted online services.

It allows users to process multiple PDF documents at once, add an invisible OCR text layer, adjust page resolution and combine the results into a single PDF.

The goal is simple: **make PDFs searchable, keep file sizes reasonable and give users control over their documents.**

## Why I Built This

I originally started this project out of frustration with existing PDF and OCR tools.

Many of the tools I tried felt unnecessarily complicated, relied on advertisements, pushed subscriptions or turned relatively small PDF documents into enormous files after OCR processing.

What bothered me most was that adding a searchable text layer should not require dramatically increasing the size of an otherwise perfectly usable document.

I wanted something different.

I wanted a straightforward tool that does one job well: take existing PDFs, recognize their text and make them searchable — without unnecessary modifications or bloated output files.

I also wanted batch processing, because processing dozens or hundreds of documents individually is simply not practical.

OCR PDF Studio is my attempt to solve these problems with a tool that is efficient, transparent and under the user's control.

## What It Does

**1. Batch OCR Processing**

Drag and drop multiple PDF files into the application and process them all in one operation.

The tool creates searchable PDFs by adding an invisible OCR text layer behind the original page images.

This means you can:
- Search for words and phrases.
- Select and copy recognized text.
- Use your PDFs with document search tools.
- Keep the original visual appearance when using the Original resolution setting.

**2. Resolution Control**

Not every PDF needs to retain its original scanning resolution.

OCR PDF Studio provides several resolution options:

- Original – preserve the existing PDF content without resolution conversion.
- 300 PPI – high-quality output.
- 240 PPI – very high quality.
- 200 PPI – balanced quality and file size.
- 150 PPI – reduced file size.
- 144 PPI – compact output.
- 120 PPI – stronger reduction.
- 96 PPI – suitable for basic screen viewing.

This gives users control over the balance between image quality and storage requirements.

When a specific resolution is selected, pages are rendered as images before OCR. This can affect vector content, hyperlinks and interactive PDF elements. Original source files are never modified.

**3. Merge PDFs**

Once processing is complete, all successful OCR results can be combined into one larger PDF document.

The original file order is preserved, making it easy to create a single searchable document from an entire collection.

**4. Flexible Downloads**

The application provides several ways to retrieve the results:

- Download individual PDF files.
- Download all processed files together as a ZIP archive.
- Merge all successful results into one PDF.

**5. Local Processing**

PDF processing takes place locally on your own computer.

The application uses established open-source tools, including OCRmyPDF and Tesseract OCR, rather than relying on a third-party online OCR service.

Your documents do not need to be uploaded to an external processing platform.

No advertisements, no forced online accounts and no unnecessary cloud processing.

## Design Principles

OCR PDF Studio follows a few simple principles:

- **Keep it simple:** A graphical interface that makes batch processing straightforward.
- **Avoid unnecessary file growth:** Do not reprocess or optimize page images unless the user explicitly chooses a resolution conversion.
- **Preserve the originals:** Input files remain untouched.
- **Give users control:** Choose resolution, language and output format.
- **Work locally:** Process documents on your own computer.
- **No advertising:** The application focuses on document processing, not monetization through ads.

One important distinction: the invisible OCR text layer itself is generally small. Excessive PDF growth can also come from how page images are rendered, recompressed or converted. This project therefore aims to avoid unnecessary image processing by default.

## Built for a Practical Need

OCR PDF Studio is not intended to be another oversized commercial PDF suite.

It is a practical tool developed to solve a problem I encountered myself: processing large collections of scanned documents without turning them into unnecessarily huge files or having to deal with intrusive software.

It is built around a simple idea:

**Your documents belong to you. OCR should make them more useful, not make them unnecessarily larger or harder to manage.**

---

*OCR PDF Studio is an independent project built around open-source OCR technology.*
