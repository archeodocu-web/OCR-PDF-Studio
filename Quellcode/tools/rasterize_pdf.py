#!/usr/bin/env python3
"""Stream-render PDF pages to JPEG at a requested PPI and rebuild a same-size PDF.

This explicit rasterization step is intended for scan-heavy PDFs. It preserves
page size and page order, but flattens vector/text objects, links, forms and
annotations into page images. The original source PDF is never modified.
"""

from __future__ import annotations

import io
import os
import sys
import traceback


class StreamingImagePDF:
    """Minimal PDF writer that embeds one JPEG per page without caching a full batch in RAM."""

    def __init__(self, path: str, page_count: int):
        self.path = path
        self.file = open(path, "wb")
        self.object_count = 2 + page_count * 3
        self.offsets = [0] * (self.object_count + 1)
        self.file.write(b"%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
        self._write_object(1, b"<< /Type /Catalog /Pages 2 0 R >>")
        kids = " ".join(f"{3 + i * 3} 0 R" for i in range(page_count))
        pages = f"<< /Type /Pages /Kids [{kids}] /Count {page_count} >>".encode("ascii")
        self._write_object(2, pages)

    def _write_object(self, number: int, body: bytes) -> None:
        self.offsets[number] = self.file.tell()
        self.file.write(f"{number} 0 obj\n".encode("ascii"))
        self.file.write(body)
        self.file.write(b"\nendobj\n")

    def add_page(self, index: int, width_pt: float, height_pt: float, jpeg: bytes, pixel_width: int, pixel_height: int) -> None:
        page_obj = 3 + index * 3
        image_obj = page_obj + 1
        content_obj = page_obj + 2
        width = f"{width_pt:.6f}".rstrip("0").rstrip(".")
        height = f"{height_pt:.6f}".rstrip("0").rstrip(".")

        page = (
            f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 {width} {height}] "
            f"/Resources << /XObject << /Im0 {image_obj} 0 R >> >> "
            f"/Contents {content_obj} 0 R >>"
        ).encode("ascii")
        self._write_object(page_obj, page)

        image_dict = (
            f"<< /Type /XObject /Subtype /Image /Width {pixel_width} /Height {pixel_height} "
            f"/ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length {len(jpeg)} >>\nstream\n"
        ).encode("ascii")
        self._write_object(image_obj, image_dict + jpeg + b"\nendstream")

        content = f"q\n{width} 0 0 {height} 0 0 cm\n/Im0 Do\nQ\n".encode("ascii")
        content_stream = f"<< /Length {len(content)} >>\nstream\n".encode("ascii") + content + b"endstream"
        self._write_object(content_obj, content_stream)

    def close(self) -> None:
        xref_offset = self.file.tell()
        self.file.write(f"xref\n0 {self.object_count + 1}\n".encode("ascii"))
        self.file.write(b"0000000000 65535 f \n")
        for number in range(1, self.object_count + 1):
            self.file.write(f"{self.offsets[number]:010d} 00000 n \n".encode("ascii"))
        self.file.write(
            f"trailer\n<< /Size {self.object_count + 1} /Root 1 0 R >>\n"
            f"startxref\n{xref_offset}\n%%EOF\n".encode("ascii")
        )
        self.file.close()


def main() -> int:
    if len(sys.argv) != 4:
        print("Usage: rasterize_pdf.py INPUT.pdf OUTPUT.pdf PPI", file=sys.stderr)
        return 2

    input_path, output_path, raw_ppi = sys.argv[1:]
    try:
        ppi = int(raw_ppi)
    except ValueError:
        print(f"Invalid PPI value: {raw_ppi}", file=sys.stderr)
        return 2
    if ppi not in {96, 120, 144, 150, 200, 240, 300}:
        print(f"Unsupported PPI value: {ppi}", file=sys.stderr)
        return 2

    output = None
    source = None
    try:
        import pypdfium2 as pdfium
        from PIL import Image

        source = pdfium.PdfDocument(input_path)
        page_count = len(source)
        if page_count < 1:
            raise RuntimeError("Das PDF enthält keine Seiten.")

        output = StreamingImagePDF(output_path, page_count)
        for index in range(page_count):
            page = source[index]
            bitmap = None
            image = None
            rgb = None
            try:
                width_pt, height_pt = page.get_size()
                if width_pt <= 0 or height_pt <= 0:
                    raise RuntimeError(f"Seite {index + 1}: ungültige Seitengröße.")

                # PDF canvas units are points (1/72 inch); render at target PPI.
                bitmap = page.render(scale=ppi / 72.0, fill_color=(255, 255, 255, 255))
                image = bitmap.to_pil()
                if image.mode in ("RGBA", "LA") or (image.mode == "P" and "transparency" in image.info):
                    rgba = image.convert("RGBA")
                    background = Image.new("RGB", rgba.size, "white")
                    background.paste(rgba, mask=rgba.getchannel("A"))
                    rgba.close()
                    rgb = background
                else:
                    rgb = image.convert("RGB")

                buffer = io.BytesIO()
                # 4:4:4 chroma sampling helps preserve small colored map labels/linework.
                rgb.save(buffer, format="JPEG", quality=88, subsampling=0, optimize=True)
                output.add_page(index, width_pt, height_pt, buffer.getvalue(), rgb.width, rgb.height)
                buffer.close()
            finally:
                if rgb is not None:
                    rgb.close()
                if image is not None:
                    image.close()
                if bitmap is not None:
                    bitmap.close()
                page.close()

        output.close()
        output = None
        source.close()
        source = None

        if not os.path.isfile(output_path) or os.path.getsize(output_path) < 100:
            raise RuntimeError("Das gerenderte PDF wurde nicht korrekt erstellt.")
        print(f"Rasterisierung abgeschlossen: {page_count} Seiten mit {ppi} PPI.")
        return 0
    except Exception:
        if output is not None:
            try:
                output.file.close()
            except Exception:
                pass
        if source is not None:
            try:
                source.close()
            except Exception:
                pass
        traceback.print_exc(file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
