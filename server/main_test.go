package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGenerateTestToneWAV(t *testing.T) {
	wav := generateTestToneWAV(440.0, 0.5)
	if len(wav) < 44 {
		t.Fatalf("expected valid wav >= 44 bytes, got %d", len(wav))
	}
	if string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		t.Fatalf("invalid wav header: %q / %q", string(wav[0:4]), string(wav[8:12]))
	}
}

func TestSelectMappingDB(t *testing.T) {
	files := []string{"mappings_c00.db", "mappings_c01.db", "mappings_c02.db"}
	got := selectMappingDB(files, "s_c01_0042_3")
	if got != "mappings_c01.db" {
		t.Fatalf("expected mappings_c01.db, got %q", got)
	}
	fallback := selectMappingDB([]string{"word_mappings.db"}, "t_c09_0001_0")
	if fallback != "word_mappings.db" {
		t.Fatalf("expected word_mappings.db, got %q", fallback)
	}
}

func createSampleBilingualEpub(t *testing.T, destPath string) {
	t.Helper()
	f, err := os.Create(destPath)
	if err != nil {
		t.Fatalf("create epub: %v", err)
	}
	zw := zip.NewWriter(f)
	files := map[string]string{
		"META-INF/container.xml": `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"OEBPS/content.opf": `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Test Bilingual</dc:title><dc:creator>Author A</dc:creator><dc:language>fr</dc:language></metadata><manifest><item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/><item id="c1" href="text/ch1.xhtml" media-type="application/xhtml+xml"/></manifest><spine toc="ncx"><itemref idref="c1"/></spine></package>`,
		"OEBPS/toc.ncx": `<?xml version="1.0"?><ncx><navMap><navPoint id="n1"><navLabel><text>Chapitre Premier</text></navLabel><content src="text/ch1.xhtml"/></navPoint></navMap></ncx>`,
		"OEBPS/text/ch1.xhtml": `<?xml version="1.0"?><html><body><img src="../images/fig1.png"/><p><span class="bilingual-pair"><span class="src" id="src_c01_0001" lang="fr"><w id="s_c01_0001_0">Bonjour</w></span><span class="trans" id="trg_c01_0001" lang="en"><w id="t_c01_0001_0">Hello</w></span></span></p></body></html>`,
	}
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		_, _ = w.Write([]byte(content))
	}
	_ = zw.Close()
	_ = f.Close()
}

func TestBookScanManifestAndChapterRewrite(t *testing.T) {
	tmp := t.TempDir()
	booksDir := filepath.Join(tmp, "books")
	_ = os.MkdirAll(booksDir, 0755)
	createSampleBilingualEpub(t, filepath.Join(booksDir, "sample.epub"))

	lib := NewBookLibrary(booksDir, filepath.Join(tmp, "tmp"))
	books, err := lib.Scan()
	if err != nil || len(books) != 1 {
		t.Fatalf("expected 1 book, got %d (err=%v)", len(books), err)
	}
	if books[0].Title != "Test Bilingual" || books[0].Author != "Author A" {
		t.Fatalf("unexpected metadata: %+v", books[0])
	}

	manifest, err := lib.LoadManifest(&books[0])
	if err != nil || len(manifest.Toc) != 1 || manifest.Toc[0].Title != "Chapitre Premier" {
		t.Fatalf("unexpected TOC: %+v (err=%v)", manifest, err)
	}

	ch, err := lib.LoadChapter(&books[0], 0)
	if err != nil {
		t.Fatalf("load chapter: %v", err)
	}
	if ch.SourceLang != "fr" || ch.TargetLang != "en" || ch.IsRtl {
		t.Fatalf("unexpected langs: %+v", ch)
	}
	expectedImg := "/api/books/" + books[0].ID + "/resource/OEBPS/images/fig1.png"
	if !strings.Contains(ch.BodyHTML, expectedImg) {
		t.Fatalf("expected rewritten image path %q in %q", expectedImg, ch.BodyHTML)
	}
}

func TestArabicConcordanceNormalization(t *testing.T) {
	html := `<p><span id="src_c05s007" class="src" lang="ar"><w id="s_c05s007w001" data-l="كان2">كُنْتُ</w> <w id="s_c05s007w002" data-l="أحس | أحس ب">وَأَحْسَسْتُ</w></span><span id="trg_c05s007" class="trans" lang="en">I was and I felt</span></p>`
	srcSpans, trgMap := extractMatchingSpans(html)
	if len(srcSpans) != 1 || trgMap["c05s007"] != "I was and I felt" {
		t.Fatalf("unexpected spans: %+v trg=%+v", srcSpans, trgMap)
	}
	if normalizeSearchTerm("كُنْتُ") != "كنت" {
		t.Fatalf("diacritic strip failed: %q", normalizeSearchTerm("كُنْتُ"))
	}
	if normalizeSearchTerm("كان2") != "كان" {
		t.Fatalf("sense digit strip failed: %q", normalizeSearchTerm("كان2"))
	}
	if normalizeSearchTerm("مهضوم 1") != "مهضوم" {
		t.Fatalf("spaced sense digit strip failed: %q", normalizeSearchTerm("مهضوم 1"))
	}
	cands := splitLemmaCandidates("أحس | أحس ب")
	if len(cands) != 2 || cands[0] != "أحس" || cands[1] != "أحس ب" {
		t.Fatalf("pipe lemma split failed: %+v", cands)
	}
}

func TestHealthAndProbeReport(t *testing.T) {
	tmp := t.TempDir()
	srv := &Server{
		addr:        "127.0.0.1:0",
		webDir:      tmp,
		booksDir:    filepath.Join(tmp, "books"),
		dataDir:     filepath.Join(tmp, "data"),
		tmpDir:      filepath.Join(tmp, "tmp"),
		reportFile:  filepath.Join(tmp, "be_probe_report.txt"),
		initialMode: "probe",
		startedAt:   time.Now(),
		library:     NewBookLibrary(filepath.Join(tmp, "books"), filepath.Join(tmp, "tmp")),
		audio:       &NativeAudioController{},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	srv.handleHealth(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d", rec.Code)
	}
	var health map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatalf("invalid health json: %v", err)
	}
	if health["initialMode"] != "probe" {
		t.Fatalf("expected initialMode=probe, got %v", health["initialMode"])
	}

	body := bytes.NewBufferString(`{"userAgent":"KindleTest","innerWidth":1072}`)
	req2 := httptest.NewRequest(http.MethodPost, "/api/probe/report", body)
	rec2 := httptest.NewRecorder()
	srv.handleProbeReport(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("report status = %d, body=%s", rec2.Code, rec2.Body.String())
	}

	req3 := httptest.NewRequest(http.MethodGet, "/api/probe/tone.wav", nil)
	rec3 := httptest.NewRecorder()
	srv.handleProbeToneWAV(rec3, req3)
	if rec3.Code != http.StatusOK || rec3.Header().Get("Content-Type") != "audio/wav" {
		t.Fatalf("tone status=%d ct=%s", rec3.Code, rec3.Header().Get("Content-Type"))
	}
}

func TestAuthSessionAndQR(t *testing.T) {
	tmp := t.TempDir()
	am := NewAuthManager(tmp)
	if am.GetSession() != nil {
		t.Fatalf("expected nil session initially")
	}
	if err := am.SaveSession("test-jwt-token", AuthUser{ID: "u1", Email: "reader@example.com", FullName: "Test Reader"}); err != nil {
		t.Fatalf("SaveSession failed: %v", err)
	}
	// Reload from disk to verify persistence
	am2 := NewAuthManager(tmp)
	sess := am2.GetSession()
	if sess == nil || sess.Token != "test-jwt-token" || sess.User.Email != "reader@example.com" {
		t.Fatalf("reloaded session mismatch: %+v", sess)
	}

	srv := &Server{dataDir: tmp, auth: am2}
	req := httptest.NewRequest(http.MethodGet, "/api/auth/qr.png?url=https://reader.bilingualedition.com/link?code=ABCD-EFGH", nil)
	rec := httptest.NewRecorder()
	srv.handleAuthQRImage(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("QR handler failed: status=%d ct=%s", rec.Code, rec.Header().Get("Content-Type"))
	}
	pngBytes := rec.Body.Bytes()
	if len(pngBytes) < 100 || string(pngBytes[:4]) != "\x89PNG" {
		t.Fatalf("invalid PNG output len=%d", len(pngBytes))
	}

	if err := am2.ClearSession(); err != nil {
		t.Fatalf("ClearSession failed: %v", err)
	}
	if NewAuthManager(tmp).GetSession() != nil {
		t.Fatalf("expected session cleared from disk")
	}
}

func TestOfflineDictPackParsingAndArabicLookup(t *testing.T) {
	tmp := t.TempDir()
	mgr := NewOfflineDictManager(tmp)

	sampleJSON := []byte(`{
		"v": 1,
		"id": "ar-en-test",
		"src": "ar",
		"tgt": "en",
		"name": "Test Arabic-English",
		"source": "Buckwalter",
		"entries": [
			["كَتَبَ", [["v.", ["to write", "to record"]]], "", ["يكتب", "كاتب"]],
			["كِتَاب", [["n.", ["book", "letter"]]], "/ki.taːb/", ["كتب"]]
		]
	}`)
	idx, meta, err := parseDictPackJSON(sampleJSON, DictCatalogPack{ID: "ar-en-test", Src: "ar", Tgt: "en"}, int64(len(sampleJSON)))
	if err != nil {
		t.Fatalf("parseDictPackJSON failed: %v", err)
	}
	mgr.registry.Installed = []InstalledDictMeta{meta}
	mgr.registry.ActiveByPair["ar-en"] = meta.ID
	mgr.loaded[meta.ID] = idx

	// Direct diacritic-stripped + prefix lookup ("والكتاب" -> "كتاب")
	res, hasDict := mgr.Lookup("والكِتاب", "", "ar", "en")
	if !hasDict || res == nil || !res.Found || len(res.Senses) == 0 || res.Senses[0].Glosses[0] != "book" {
		t.Fatalf("expected Arabic prefix match for والكتاب, got hasDict=%v res=%+v", hasDict, res)
	}

	// Inflected form lookup ("يكتب" -> "كتب")
	res2, _ := mgr.Lookup("يكتب", "", "ar", "en")
	if res2 == nil || !res2.Found || res2.Senses[0].Glosses[0] != "to write" {
		t.Fatalf("expected inflected form match for يكتب, got %+v", res2)
	}
}
