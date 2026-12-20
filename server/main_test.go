package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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

	// Health endpoint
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

	// Probe report save
	body := bytes.NewBufferString(`{"userAgent":"KindleTest","innerWidth":1072}`)
	req2 := httptest.NewRequest(http.MethodPost, "/api/probe/report", body)
	rec2 := httptest.NewRecorder()
	srv.handleProbeReport(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("report status = %d, body=%s", rec2.Code, rec2.Body.String())
	}

	// WAV tone endpoint
	req3 := httptest.NewRequest(http.MethodGet, "/api/probe/tone.wav", nil)
	rec3 := httptest.NewRecorder()
	srv.handleProbeToneWAV(rec3, req3)
	if rec3.Code != http.StatusOK || rec3.Header().Get("Content-Type") != "audio/wav" {
		t.Fatalf("tone status=%d ct=%s", rec3.Code, rec3.Header().Get("Content-Type"))
	}
}
