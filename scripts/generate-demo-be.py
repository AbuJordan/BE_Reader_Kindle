"""Generate a small, spec-compliant .be demo book (French LTR + Arabic RTL + SQLite word mappings)
for testing BE_Reader_Kindle on real Kindle hardware and desktop dev mode."""

import os
import sqlite3
import tempfile
import zipfile

OUT_DIR = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "sample-books")
os.makedirs(OUT_DIR, exist_ok=True)
OUT_BE = os.path.join(OUT_DIR, "Bilingual_Demo_FR_AR.be")

CONTAINER_XML = """<?xml version="1.0" encoding="utf-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>"""

CONTENT_OPF = """<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">be-kindle-demo-001</dc:identifier>
    <dc:title>Bilingual Demo (French &amp; Arabic)</dc:title>
    <dc:creator>Bilingual Edition</dc:creator>
    <dc:language>fr</dc:language>
  </metadata>
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="ch1" href="text/ch1_fr.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="text/ch2_ar.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
  </spine>
</package>"""

TOC_NCX = """<?xml version="1.0" encoding="utf-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <navMap>
    <navPoint id="np1" playOrder="1">
      <navLabel><text>Chapter 1: La Pluie (French LTR)</text></navLabel>
      <content src="text/ch1_fr.xhtml"/>
    </navPoint>
    <navPoint id="np2" playOrder="2">
      <navLabel><text>Chapter 2: المطر (Arabic RTL)</text></navLabel>
      <content src="text/ch2_ar.xhtml"/>
    </navPoint>
  </navMap>
</ncx>"""

CH1_HTML = """<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" lang="fr">
<head><title>Chapter 1: La Pluie</title></head>
<body>
  <h1>Chapitre 1 : La Pluie</h1>
  <p>
    <span class="bilingual-pair">
      <span class="src" id="src_c01_0001" lang="fr">
        <w id="s_c01_0001_0" data-l="il">Il</w>
        <w id="s_c01_0001_1" data-l="pleuvoir">pleuvait</w>
        <w id="s_c01_0001_2" data-l="doucement">doucement</w>
        <w id="s_c01_0001_3" data-l="sur">sur</w>
        <w id="s_c01_0001_4" data-l="le">la</w>
        <w id="s_c01_0001_5" data-l="ville">ville</w>.<a class="footnote-ref" href="#fn1" data-footnote="Example publisher footnote: Paris in late autumn often saw steady drizzle along the Seine.">[1]</a>
      </span>
      <span class="trans" id="trg_c01_0001" lang="en">
        <w id="t_c01_0001_0" data-l="it">It</w>
        <w id="t_c01_0001_1" data-l="be">was</w>
        <w id="t_c01_0001_2" data-l="rain">raining</w>
        <w id="t_c01_0001_3" data-l="softly">softly</w>
        <w id="t_c01_0001_4" data-l="over">over</w>
        <w id="t_c01_0001_5" data-l="the">the</w>
        <w id="t_c01_0001_6" data-l="city">city</w>.
      </span>
    </span>
    <span class="bilingual-pair">
      <span class="src" id="src_c01_0002" lang="fr">
        <w id="s_c01_0002_0" data-l="le">Les</w>
        <w id="s_c01_0002_1" data-l="lanterne">lanternes</w>
        <w id="s_c01_0002_2" data-l="briller">brillaient</w>
        <w id="s_c01_0002_3" data-l="dans">dans</w>
        <w id="s_c01_0002_4" data-l="le">la</w>
        <w id="s_c01_0002_5" data-l="nuit">nuit</w>
        <w id="s_c01_0002_6" data-l="calme">calme</w>.
      </span>
      <span class="trans ai-trans" id="trg_c01_0002" lang="en" data-translation-type="ai">
        <w id="t_c01_0002_0" data-l="the">The</w>
        <w id="t_c01_0002_1" data-l="lantern">lanterns</w>
        <w id="t_c01_0002_2" data-l="shine">shone</w>
        <w id="t_c01_0002_3" data-l="in">in</w>
        <w id="t_c01_0002_4" data-l="the">the</w>
        <w id="t_c01_0002_5" data-l="quiet">quiet</w>
        <w id="t_c01_0002_6" data-l="night">night</w>.
      </span>
    </span>
  </p>
  <p>
    <span class="bilingual-pair">
      <span class="src" id="src_c01_0003" lang="fr">
        <w id="s_c01_0003_0" data-l="elle">Elle</w>
        <w id="s_c01_0003_1" data-l="ouvrir">ouvrit</w>
        <w id="s_c01_0003_2" data-l="son">son</w>
        <w id="s_c01_0003_3" data-l="livre">livre</w>
        <w id="s_c01_0003_4" data-l="près">près</w>
        <w id="s_c01_0003_5" data-l="de">de</w>
        <w id="s_c01_0003_6" data-l="le">la</w>
        <w id="s_c01_0003_7" data-l="fenêtre">fenêtre</w>.
      </span>
      <span class="trans" id="trg_c01_0003" lang="en">
        <w id="t_c01_0003_0">She</w>
        <w id="t_c01_0003_1">opened</w>
        <w id="t_c01_0003_2">her</w>
        <w id="t_c01_0003_3">book</w>
        <w id="t_c01_0003_4">near</w>
        <w id="t_c01_0003_5">the</w>
        <w id="t_c01_0003_6">window</w>.
      </span>
    </span>
  </p>
  <p>
    <span class="bilingual-pair">
      <span class="src" id="src_c01_0004" lang="fr">
        <w id="s_c01_0004_0" data-l="chaque">Chaque</w>
        <w id="s_c01_0004_1" data-l="mot">mot</w>
        <w id="s_c01_0004_2" data-l="sembler">semblait</w>
        <w id="s_c01_0004_3" data-l="raconter">raconter</w>
        <w id="s_c01_0004_4" data-l="un">une</w>
        <w id="s_c01_0004_5" data-l="histoire">histoire</w>
        <w id="s_c01_0004_6" data-l="oublié">oubliée</w>
        <w id="s_c01_0004_7" data-l="depuis">depuis</w>
        <w id="s_c01_0004_8" data-l="longtemps">longtemps</w>.
      </span>
      <span class="trans" id="trg_c01_0004" lang="en">
        <w id="t_c01_0004_0">Every</w>
        <w id="t_c01_0004_1">word</w>
        <w id="t_c01_0004_2">seemed</w>
        <w id="t_c01_0004_3">to</w>
        <w id="t_c01_0004_4">tell</w>
        <w id="t_c01_0004_5">a</w>
        <w id="t_c01_0004_6">long-forgotten</w>
        <w id="t_c01_0004_7">story</w>.
      </span>
    </span>
  </p>
  <p>
    <span class="bilingual-pair">
      <span class="src" id="src_c01_0005" lang="fr">
        <w id="s_c01_0005_0">Tapez</w> <w id="s_c01_0005_1">sur</w> <w id="s_c01_0005_2">n'importe</w> <w id="s_c01_0005_3">quel</w> <w id="s_c01_0005_4">mot</w> <w id="s_c01_0005_5">pour</w> <w id="s_c01_0005_6">voir</w> <w id="s_c01_0005_7">la</w> <w id="s_c01_0005_8">traduction</w> <w id="s_c01_0005_9">alignée</w> <w id="s_c01_0005_10">et</w> <w id="s_c01_0005_11">enregistrer</w> <w id="s_c01_0005_12">du</w> <w id="s_c01_0005_13">vocabulaire</w>.
      </span>
      <span class="trans" id="trg_c01_0005" lang="en">
        <w id="t_c01_0005_0">Tap</w> <w id="t_c01_0005_1">any</w> <w id="t_c01_0005_2">word</w> <w id="t_c01_0005_3">to</w> <w id="t_c01_0005_4">see</w> <w id="t_c01_0005_5">the</w> <w id="t_c01_0005_6">aligned</w> <w id="t_c01_0005_7">translation</w> <w id="t_c01_0005_8">and</w> <w id="t_c01_0005_9">save</w> <w id="t_c01_0005_10">vocabulary</w>.
      </span>
    </span>
  </p>
  <p>
    <span class="bilingual-pair">
      <span class="src" id="src_c01_0006" lang="fr">
        <w id="s_c01_0006_0">Le</w> <w id="s_c01_0006_1">vent</w> <w id="s_c01_0006_2">soufflait</w> <w id="s_c01_0006_3">doucement</w> <w id="s_c01_0006_4">entre</w> <w id="s_c01_0006_5">les</w> <w id="s_c01_0006_6">arbres</w> <w id="s_c01_0006_7">du</w> <w id="s_c01_0006_8">jardin</w> <w id="s_c01_0006_9">tandis</w> <w id="s_c01_0006_10">que</w> <w id="s_c01_0006_11">la</w> <w id="s_c01_0006_12">horloge</w> <w id="s_c01_0006_13">sonnait</w> <w id="s_c01_0006_14">minuit</w>.
      </span>
      <span class="trans" id="trg_c01_0006" lang="en">
        <w id="t_c01_0006_0">The</w> <w id="t_c01_0006_1">wind</w> <w id="t_c01_0006_2">blew</w> <w id="t_c01_0006_3">gently</w> <w id="t_c01_0006_4">through</w> <w id="t_c01_0006_5">the</w> <w id="t_c01_0006_6">garden</w> <w id="t_c01_0006_7">trees</w> <w id="t_c01_0006_8">as</w> <w id="t_c01_0006_9">the</w> <w id="t_c01_0006_10">clock</w> <w id="t_c01_0006_11">struck</w> <w id="t_c01_0006_12">midnight</w>.
      </span>
    </span>
  </p>
  <p>
    <span class="bilingual-pair">
      <span class="src" id="src_c01_0007" lang="fr">
        <w id="s_c01_0007_0">Demain</w> <w id="s_c01_0007_1">matin</w>, <w id="s_c01_0007_2">le</w> <w id="s_c01_0007_3">soleil</w> <w id="s_c01_0007_4">reviendra</w> <w id="s_c01_0007_5">éclairer</w> <w id="s_c01_0007_6">les</w> <w id="s_c01_0007_7">toits</w> <w id="s_c01_0007_8">humides</w> <w id="s_c01_0007_9">et</w> <w id="s_c01_0007_10">les</w> <w id="s_c01_0007_11">rues</w> <w id="s_c01_0007_12">pavées</w>.
      </span>
      <span class="trans" id="trg_c01_0007" lang="en">
        <w id="t_c01_0007_0">Tomorrow</w> <w id="t_c01_0007_1">morning</w>, <w id="t_c01_0007_2">the</w> <w id="t_c01_0007_3">sun</w> <w id="t_c01_0007_4">will</w> <w id="t_c01_0007_5">return</w> <w id="t_c01_0007_6">to</w> <w id="t_c01_0007_7">illuminate</w> <w id="t_c01_0007_8">the</w> <w id="t_c01_0007_9">damp</w> <w id="t_c01_0007_10">rooftops</w> <w id="t_c01_0007_11">and</w> <w id="t_c01_0007_12">cobblestone</w> <w id="t_c01_0007_13">streets</w>.
      </span>
    </span>
  </p>
</body>
</html>"""

CH2_HTML = """<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" lang="ar">
<head><title>الفصل الثاني: المطر</title></head>
<body>
  <h1>الفصل الثاني: المطر</h1>
  <p>
    <span class="bilingual-pair">
      <span class="src" id="src_c02_0001" lang="ar">
        <w id="s_c02_0001_0" data-l="كان">كان</w>
        <w id="s_c02_0001_1" data-l="مطر">المطر</w>
        <w id="s_c02_0001_2" data-l="هطل">يهطل</w>
        <w id="s_c02_0001_3" data-l="هدوء">بهدوء</w>
        <w id="s_c02_0001_4" data-l="على">على</w>
        <w id="s_c02_0001_5" data-l="مدينة">المدينة</w>.
      </span>
      <span class="trans" id="trg_c02_0001" lang="en">
        <w id="t_c02_0001_0">The</w>
        <w id="t_c02_0001_1">rain</w>
        <w id="t_c02_0001_2">was</w>
        <w id="t_c02_0001_3">falling</w>
        <w id="t_c02_0001_4">quietly</w>
        <w id="t_c02_0001_5">over</w>
        <w id="t_c02_0001_6">the</w>
        <w id="t_c02_0001_7">city</w>.
      </span>
    </span>
  </p>
  <p>
    <span class="bilingual-pair">
      <span class="src" id="src_c02_0002" lang="ar">
        <w id="s_c02_0002_0" data-l="فتح">فتحت</w>
        <w id="s_c02_0002_1" data-l="كتاب">كتابها</w>
        <w id="s_c02_0002_2" data-l="قرب">قرب</w>
        <w id="s_c02_0002_3" data-l="نافذة">النافذة</w>
        <w id="s_c02_0002_4" data-l="قرأ">وقرأت</w>
        <w id="s_c02_0002_5" data-l="صفحة">الصفحة</w>
        <w id="s_c02_0002_6" data-l="أول">الأولى</w>.
      </span>
      <span class="trans" id="trg_c02_0002" lang="en">
        <w id="t_c02_0002_0">She</w>
        <w id="t_c02_0002_1">opened</w>
        <w id="t_c02_0002_2">her</w>
        <w id="t_c02_0002_3">book</w>
        <w id="t_c02_0002_4">near</w>
        <w id="t_c02_0002_5">the</w>
        <w id="t_c02_0002_6">window</w>
        <w id="t_c02_0002_7">and</w>
        <w id="t_c02_0002_8">read</w>
        <w id="t_c02_0002_9">the</w>
        <w id="t_c02_0002_10">first</w>
        <w id="t_c02_0002_11">page</w>.
      </span>
    </span>
  </p>
</body>
</html>"""


def make_db(path, rows):
    conn = sqlite3.connect(path)
    cur = conn.cursor()
    cur.execute("CREATE TABLE word_mappings (source_id TEXT NOT NULL, target_id TEXT NOT NULL)")
    cur.execute("CREATE INDEX idx_src ON word_mappings (source_id)")
    cur.execute("CREATE INDEX idx_trg ON word_mappings (target_id)")
    cur.executemany("INSERT INTO word_mappings (source_id, target_id) VALUES (?, ?)", rows)
    conn.commit()
    conn.close()


with tempfile.TemporaryDirectory() as tmp:
    epub_path = os.path.join(tmp, "demo.epub")
    with zipfile.ZipFile(epub_path, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("mimetype", "application/epub+zip", compress_type=zipfile.ZIP_STORED)
        z.writestr("META-INF/container.xml", CONTAINER_XML)
        z.writestr("OEBPS/content.opf", CONTENT_OPF)
        z.writestr("OEBPS/toc.ncx", TOC_NCX)
        z.writestr("OEBPS/text/ch1_fr.xhtml", CH1_HTML)
        z.writestr("OEBPS/text/ch2_ar.xhtml", CH2_HTML)

    db1 = os.path.join(tmp, "mappings_c01.db")
    make_db(db1, [
        ("s_c01_0001_0", "t_c01_0001_0"),
        ("s_c01_0001_1", "t_c01_0001_1"),
        ("s_c01_0001_1", "t_c01_0001_2"),
        ("s_c01_0001_2", "t_c01_0001_3"),
        ("s_c01_0001_3", "t_c01_0001_4"),
        ("s_c01_0001_4", "t_c01_0001_5"),
        ("s_c01_0001_5", "t_c01_0001_6"),
        ("s_c01_0002_1", "t_c01_0002_1"),
        ("s_c01_0002_2", "t_c01_0002_2"),
        ("s_c01_0002_5", "t_c01_0002_6"),
        ("s_c01_0003_1", "t_c01_0003_1"),
        ("s_c01_0003_3", "t_c01_0003_3"),
        ("s_c01_0003_7", "t_c01_0003_6"),
    ])

    db2 = os.path.join(tmp, "mappings_c02.db")
    make_db(db2, [
        ("s_c02_0001_1", "t_c02_0001_0"),
        ("s_c02_0001_1", "t_c02_0001_1"),
        ("s_c02_0001_2", "t_c02_0001_2"),
        ("s_c02_0001_2", "t_c02_0001_3"),
        ("s_c02_0001_3", "t_c02_0001_4"),
        ("s_c02_0001_5", "t_c02_0001_6"),
        ("s_c02_0001_5", "t_c02_0001_7"),
        ("s_c02_0002_0", "t_c02_0002_0"),
        ("s_c02_0002_0", "t_c02_0002_1"),
        ("s_c02_0002_1", "t_c02_0002_2"),
        ("s_c02_0002_1", "t_c02_0002_3"),
        ("s_c02_0002_3", "t_c02_0002_5"),
        ("s_c02_0002_3", "t_c02_0002_6"),
    ])

    with zipfile.ZipFile(OUT_BE, "w", zipfile.ZIP_DEFLATED) as z:
        z.write(epub_path, "book.epub")
        z.write(db1, "mappings_c01.db")
        z.write(db2, "mappings_c02.db")

print(f"Generated {OUT_BE} ({os.path.getsize(OUT_BE)} bytes)")
