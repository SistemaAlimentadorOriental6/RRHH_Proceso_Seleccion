"""Consulta contrapartes por número de documento en OFAC (buscador web) y ONU (lista consolidada) y genera un PDF por contraparte.

Uso: python consulta_listas.py   ->  PDFs en ./reportes, capturas en ./capturas
"""
import re
import xml.etree.ElementTree as ET
from datetime import datetime
from pathlib import Path

import requests
from playwright.sync_api import sync_playwright
from reportlab.lib.pagesizes import A4
from reportlab.lib.utils import ImageReader
from reportlab.pdfgen import canvas

HTML_UN = ""  # HTML oficial de la ONU, se carga en main()
BASE = Path(__file__).parent
CAPS, REPS = BASE / "capturas", BASE / "reportes"
CAPS.mkdir(exist_ok=True)
REPS.mkdir(exist_ok=True)

CONTRAPARTES = [
    ("EMPRESAS PUBLICAS DE MEDELLIN E.S.P.", "890.904.996"),
    ("CUMMINS DE LOS ANDES S.A", "800.071.617"),
    ("PONTUM S.A.S.", "890.929.080"),
    ("AUTOLARTE S A", "890.900.081"),
    ("CHANEME COMERCIAL S.A", "830.065.609"),
    ("MULTIMANGUERAS C&C S.A.S.", "900.616.264"),
    ("JIMENEZ ZULUAGA MONICA MARIA", "1.020.396.973"),
    ("MARCAS LIDERES DE COLOMBIA S.A.S", "900.082.988"),
    ("JIMENEZ ZULUAGA CRUZ ELENA", "1.017.133.885"),
    ("BUSTAMANTE VELASQUEZ MONICA YOURLADY", "43.806.380"),
]
UN_XML = "https://scsanctions.un.org/resources/xml/en/consolidated.xml"
UN_URL = "https://scsanctions.un.org/consolidated/"
OFAC_URL = "https://sanctionssearch.ofac.treas.gov/"


def solo_digitos(doc):
    return re.sub(r"\D", "", doc)


def cargar_un():
    """Devuelve (fecha_lista, [(nombre, tipo, referencia, ids)])."""
    root = ET.fromstring(requests.get(UN_XML, timeout=120).content)
    registros = []
    for tipo, tag in (("Individuo", "INDIVIDUAL"), ("Entidad", "ENTITY")):
        for e in root.iter(tag):
            partes = [e.findtext(k, "") for k in ("FIRST_NAME", "SECOND_NAME", "THIRD_NAME", "FOURTH_NAME")]
            ids = [solo_digitos(n.text) for n in e.iter("NUMBER") if n.text]
            registros.append((" ".join(p for p in partes if p), tipo, e.findtext("REFERENCE_NUMBER", ""), ids))
    return root.get("dateGenerated", ""), registros


def buscar_un(registros, doc):
    return [(n, t, r) for n, t, r, ids in registros if doc in ids]


def captura_un(page, doc, hits, ruta):
    """Captura de la página HTML real de la ONU con un banner del criterio y el resultado resaltado."""
    page.set_content(HTML_UN)
    page.evaluate(
        """([doc, n, refs]) => {
        const b = document.createElement('div');
        b.style = 'position:sticky;top:0;z-index:9;background:#ffd;border:2px solid #c90;padding:10px;font:bold 16px Arial';
        b.textContent = 'Consulta por documento: ' + doc + ' - ' + n + ' coincidencia(s) en la Lista Consolidada ONU';
        document.body.prepend(b);
        const ref = refs[0];
        if (ref) {
            const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
            for (let t; (t = w.nextNode());) {
                if (t.nodeValue.trim().startsWith(ref)) {
                    const p = t.parentElement.parentElement;
                    p.style.background = 'yellow';
                    p.scrollIntoView({block: 'center'});
                    break;
                }
            }
        }
    }""", [doc, len(hits), [r for _, _, r in hits]])
    page.screenshot(path=str(ruta))


def buscar_ofac(page, doc, ruta):
    page.goto(OFAC_URL, timeout=90000)
    page.fill("#ctl00_MainContent_txtID", doc)
    page.click("#ctl00_MainContent_btnSearch")
    page.wait_for_load_state("networkidle")
    n = page.locator("#ctl00_MainContent_lblResults").inner_text().strip() if page.locator("#ctl00_MainContent_lblResults").count() else ""
    alto = page.evaluate("document.documentElement.scrollHeight")
    page.screenshot(path=str(ruta), full_page=True, clip={"x": 100, "y": 380, "width": 1000, "height": alto - 380})
    return n


def pdf(ruta, nombre, doc, fecha_un, hits_un, res_ofac, img_ofac, img_un):
    w, h = A4
    c = canvas.Canvas(str(ruta), pagesize=A4)
    c.setFont("Helvetica-Bold", 14)
    c.drawString(40, h - 50, "Reporte de verificación en listas restrictivas")
    c.setFont("Helvetica", 10)
    c.drawString(40, h - 70, f"Contraparte: {nombre}    Documento: {solo_digitos(doc)}")
    c.drawString(40, h - 85, f"Fecha de consulta: {datetime.now():%Y-%m-%d %H:%M}")
    c.drawString(40, h - 100, f"ONU: {len(hits_un)} coincidencia(s) (lista del {fecha_un})    OFAC: {res_ofac or 'ver captura'}")
    for titulo, img in (("1. OFAC - Sanctions List Search (por ID)", img_ofac), ("2. ONU - Lista consolidada", img_un)):
        c.showPage()
        c.setFont("Helvetica-Bold", 12)
        c.drawString(40, h - 40, f"{titulo} - {nombre}")
        iw, ih = ImageReader(str(img)).getSize()
        esc = min((w - 80) / iw, (h - 90) / ih)
        c.drawImage(str(img), 40, h - 60 - ih * esc, iw * esc, ih * esc)
    c.save()


def main():
    global HTML_UN
    HTML_UN = requests.get(UN_URL, timeout=120).content.decode("utf-8")
    fecha_un, registros = cargar_un()
    resumen = []
    with sync_playwright() as p:
        b = p.chromium.launch()
        page = b.new_page(viewport={"width": 1200, "height": 900})
        for nombre, doc in CONTRAPARTES:
            slug = re.sub(r"\W+", "_", nombre).strip("_")
            img_o, img_u = CAPS / f"{slug}_OFAC.png", CAPS / f"{slug}_ONU.png"
            try:
                res_ofac = buscar_ofac(page, solo_digitos(doc), img_o)
            except Exception as ex:  # no abortar el lote por una falla de red
                res_ofac = f"ERROR: {ex}"
                page.screenshot(path=str(img_o))
            hits = buscar_un(registros, solo_digitos(doc))
            captura_un(page, solo_digitos(doc), hits, img_u)
            pdf(REPS / f"{slug}.pdf", nombre, doc, fecha_un, hits, res_ofac, img_o, img_u)
            resumen.append((nombre, doc, len(hits), res_ofac))
            print(f"{nombre}: ONU={len(hits)} OFAC={res_ofac}")
        b.close()


if __name__ == "__main__":
    main()
