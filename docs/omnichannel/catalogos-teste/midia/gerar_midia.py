"""Gera fotos ilustrativas e fichas tecnicas (PDF) para um catalogo de teste e escreve o SQL
que grava tudo em messaging.catalog_media (migration 0350).

Uso (fora do repositorio de imagens; nada binario vai para o Git):
  docker run --rm -v "$PWD":/w -w /w python:3.12-slim sh -c \
    'pip -q install pillow reportlab && python gerar_midia.py itens.json <account_id> <source_id> saida.sql'

itens.json = a coluna items do catalogo (lista de {id, name, price, category, description}).
As imagens sao desenhos ilustrativos (nao sao fotos reais nem de marca); trocar por fotos da
loja quando houver.
"""
import io
import json
import math
import sys

from PIL import Image, ImageDraw, ImageFont
from reportlab.lib.pagesizes import A4
from reportlab.pdfgen import canvas

PALETTE = [(31, 58, 96), (128, 32, 32), (40, 90, 60), (90, 60, 30), (60, 60, 70), (110, 80, 20)]


def font(size, bold=False):
    name = "DejaVuSans-Bold.ttf" if bold else "DejaVuSans.ttf"
    for path in (f"/usr/share/fonts/truetype/dejavu/{name}",):
        try:
            return ImageFont.truetype(path, size)
        except OSError:
            pass
    return ImageFont.load_default()


def draw_moto(d, ox, oy, s, color, style):
    wheel = 95 * s
    back, front = (ox, oy), (ox + 420 * s, oy)
    for cx, cy in (back, front):
        d.ellipse([cx - wheel, cy - wheel, cx + wheel, cy + wheel], outline=(25, 25, 25), width=int(22 * s))
        d.ellipse([cx - 22 * s, cy - 22 * s, cx + 22 * s, cy + 22 * s], fill=(120, 120, 120))
        for k in range(8):
            a = k * math.pi / 4
            d.line([cx, cy, cx + math.cos(a) * (wheel - 12 * s), cy + math.sin(a) * (wheel - 12 * s)], fill=(150, 150, 150), width=int(3 * s))
    seat_y = oy - (170 if style != "custom" else 140) * s
    d.line([back[0], back[1], ox + 170 * s, seat_y + 40 * s], fill=(40, 40, 40), width=int(16 * s))
    d.line([ox + 170 * s, seat_y + 40 * s, ox + 300 * s, oy - 30 * s], fill=(40, 40, 40), width=int(16 * s))
    d.line([ox + 300 * s, oy - 30 * s, front[0], front[1]], fill=(40, 40, 40), width=int(14 * s))
    fork_top = (ox + 360 * s, oy - (260 if style == "aventura" else 220) * s)
    d.line([front[0], front[1], fork_top[0], fork_top[1]], fill=(70, 70, 70), width=int(14 * s))
    d.ellipse([ox + 200 * s, seat_y - 30 * s, ox + 350 * s, seat_y + 45 * s], fill=color)
    d.rounded_rectangle([ox + 40 * s, seat_y, ox + 215 * s, seat_y + 28 * s], radius=int(12 * s), fill=(30, 25, 20))
    d.rectangle([ox + 210 * s, oy - 70 * s, ox + 300 * s, oy - 10 * s], fill=(90, 90, 95))
    bar_y = fork_top[1] - (40 if style == "aventura" else 10) * s
    d.line([fork_top[0] - 50 * s, bar_y, fork_top[0] + 30 * s, bar_y + 10 * s], fill=(30, 30, 30), width=int(9 * s))
    d.ellipse([fork_top[0] + 5 * s, fork_top[1] + 5 * s, fork_top[0] + 55 * s, fork_top[1] + 55 * s], fill=(235, 220, 150), outline=(60, 60, 60), width=int(4 * s))
    d.line([ox + 60 * s, oy - 40 * s, ox - 40 * s, oy - 30 * s], fill=(160, 160, 165), width=int(12 * s))


def style_for(category):
    c = (category or "").lower()
    if "aventura" in c or "scrambler" in c:
        return "aventura"
    if "custom" in c or "cruiser" in c:
        return "custom"
    return "classica"


def money(v):
    return "R$ " + f"{v:,.2f}".replace(",", "X").replace(".", ",").replace("X", ".")


def image_for(item, idx):
    w, h = 1200, 900
    img = Image.new("RGB", (w, h), (236, 232, 224))
    d = ImageDraw.Draw(img)
    d.rectangle([0, 640, w, h], fill=(205, 198, 186))
    color = PALETTE[idx % len(PALETTE)]
    draw_moto(d, 330, 560, 1.25, color, style_for(item.get("category")))
    d.text((60, 50), item["name"], font=font(54, True), fill=(30, 30, 30))
    d.text((60, 120), item.get("category", ""), font=font(34), fill=(80, 80, 80))
    d.text((60, 820), "Imagem ilustrativa", font=font(26), fill=(110, 110, 110))
    buf = io.BytesIO()
    img.save(buf, "JPEG", quality=85)
    return buf.getvalue()


def pdf_for(item):
    buf = io.BytesIO()
    c = canvas.Canvas(buf, pagesize=A4)
    width, height = A4
    c.setTitle("Ficha tecnica - " + item["name"])
    c.setFont("Helvetica-Bold", 22)
    c.drawString(50, height - 70, item["name"])
    c.setFont("Helvetica", 12)
    c.drawString(50, height - 95, "Ficha tecnica (catalogo de teste)")
    rows = [("Categoria", item.get("category", "")), ("Preco", money(item.get("price", 0))),
            ("Disponivel", "sim" if (item.get("stock") is None or item.get("stock", 0) > 0) else "sob encomenda"),
            ("Descricao", item.get("description", ""))]
    for k, v in (item.get("attributes") or {}).items():
        if k != "destaque":
            rows.append((k.capitalize(), str(v)))
    y = height - 140
    for label, value in rows:
        c.setFont("Helvetica-Bold", 12)
        c.drawString(50, y, label)
        c.setFont("Helvetica", 12)
        text = c.beginText(170, y)
        line = ""
        for word in str(value).split():
            if len(line) + len(word) > 60:
                text.textLine(line)
                y -= 16
                line = ""
            line = (line + " " + word).strip()
        text.textLine(line)
        c.drawText(text)
        y -= 28
    c.setFont("Helvetica-Oblique", 9)
    c.drawString(50, 40, "Documento de teste gerado para o simulador. Valores do catalogo no momento da geracao.")
    c.showPage()
    c.save()
    return buf.getvalue()


def main():
    items_path, account, source, out = sys.argv[1:5]
    items = json.load(open(items_path))
    with open(out, "w") as sql:
        sql.write("begin;\n")
        sql.write(f"delete from messaging.catalog_media where account_id='{account}' and source_id='{source}';\n")
        for idx, item in enumerate(items):
            iid = item["id"].replace("'", "")
            for kind, mime, name, data, caption in (
                ("image", "image/jpeg", iid + ".jpg", image_for(item, idx), item["name"]),
                ("document", "application/pdf", "ficha-" + iid + ".pdf", pdf_for(item), "Ficha técnica - " + item["name"]),
            ):
                sql.write("insert into messaging.catalog_media (account_id, source_id, item_id, kind, mime_type, file_name, caption, size_bytes, data) values "
                          f"('{account}','{source}','{iid}','{kind}','{mime}','{name}',$c${caption}$c$,{len(data)},decode('{data.hex()}','hex'));\n")
        sql.write("commit;\n")


if __name__ == "__main__":
    main()
