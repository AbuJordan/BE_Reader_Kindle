package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const serverVersion = "0.2.0-mvp.1"

type Server struct {
	addr        string
	webDir      string
	booksDir    string
	dataDir     string
	tmpDir      string
	reportFile  string
	initialMode string
	startedAt   time.Time
	library      *BookLibrary
	audio        *NativeAudioController
	auth         *AuthManager
	offlineDicts *OfflineDictManager
}

func defaultPaths() (booksDir, dataDir, tmpDir, reportFile string) {
	if runtime.GOOS == "linux" {
		if _, err := os.Stat("/mnt/us"); err == nil {
			return "/mnt/us/documents/BilingualEditions",
				"/mnt/us/extensions/be-reader/data",
				"/tmp/be-reader",
				"/mnt/us/be_probe_report.txt"
		}
	}
	return "./sample-books", "./.dev-data", filepath.Join(os.TempDir(), "be-reader"), "./be_probe_report.txt"
}

func main() {
	defBooks, defData, defTmp, defReport := defaultPaths()

	addr := flag.String("addr", "127.0.0.1:8787", "HTTP listen address")
	webDir := flag.String("web-dir", "./dist", "Directory containing built WebKit UI assets")
	booksDir := flag.String("books-dir", defBooks, "Directory containing .be and .epub books")
	dataDir := flag.String("data-dir", defData, "Directory for persistent JSON state")
	tmpDir := flag.String("tmp-dir", defTmp, "Temporary cache directory")
	reportFile := flag.String("report-file", defReport, "Output path for KT6 capability probe report")
	probeMode := flag.Bool("probe", false, "Boot UI directly into Capability Probe view")
	flag.Parse()

	_ = os.MkdirAll(*booksDir, 0755)
	_ = os.MkdirAll(*dataDir, 0755)
	_ = os.MkdirAll(*tmpDir, 0755)

	initMode := "library"
	if *probeMode {
		initMode = "probe"
	}

	srv := &Server{
		addr:        *addr,
		webDir:      *webDir,
		booksDir:    *booksDir,
		dataDir:     *dataDir,
		tmpDir:      *tmpDir,
		reportFile:  *reportFile,
		initialMode: initMode,
		startedAt:   time.Now(),
		library:      NewBookLibrary(*booksDir, *tmpDir),
		audio:        NewNativeAudioController(),
		auth:         NewAuthManager(*dataDir),
		offlineDicts: NewOfflineDictManager(*dataDir),
	}

	_, _ = srv.library.Scan()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", srv.handleHealth)
	mux.HandleFunc("/api/client-error", srv.handleClientError)
	mux.HandleFunc("/api/auth/status", srv.handleAuthStatus)
	mux.HandleFunc("/api/auth/device/start", srv.handleAuthDeviceStart)
	mux.HandleFunc("/api/auth/device/poll", srv.handleAuthDevicePoll)
	mux.HandleFunc("/api/auth/qr.png", srv.handleAuthQRImage)
	mux.HandleFunc("/api/auth/login", srv.handleAuthLoginEmail)
	mux.HandleFunc("/api/auth/logout", srv.handleAuthLogout)
	mux.HandleFunc("/api/probe/system", srv.handleProbeSystem)
	mux.HandleFunc("/api/probe/report", srv.handleProbeReport)
	mux.HandleFunc("/api/probe/tone.wav", srv.handleProbeToneWAV)
	mux.HandleFunc("/api/probe/audio-native", srv.handleProbeAudioNative)
	mux.HandleFunc("/api/audio/status", srv.handleAudioStatus)
	mux.HandleFunc("/api/audio/play", srv.handleAudioPlay)
	mux.HandleFunc("/api/audio/stop", srv.handleAudioStop)
	mux.HandleFunc("/api/dict/lookup", srv.handleDictionaryLookup)
	mux.HandleFunc("/api/dict/catalog", srv.handleDictCatalog)
	mux.HandleFunc("/api/dict/installed", srv.handleDictInstalled)
	mux.HandleFunc("/api/dict/download", srv.handleDictDownload)
	mux.HandleFunc("/api/dict/active", srv.handleDictSetActive)
	mux.HandleFunc("/api/dict/remove", srv.handleDictRemove)
	mux.HandleFunc("/api/ai/status", srv.handleAIStatus)
	mux.HandleFunc("/api/ai/explain", srv.handleAIExplain)
	mux.HandleFunc("/api/ai/translate", srv.handleAITranslate)
	mux.HandleFunc("/api/ai/forms", srv.handleAIForms)
	mux.HandleFunc("/api/ai/followup", srv.handleAIFollowUp)
	mux.HandleFunc("/api/books", srv.handleBooksList)
	mux.HandleFunc("/api/books/", srv.handleBookSubroutes)
	mux.HandleFunc("/api/state/", srv.handleState)
	mux.HandleFunc("/api/system/stop", srv.handleSystemStop)
	mux.HandleFunc("/", srv.handleStatic)

	log.Printf("[BE-Kindle] v%s listening on http://%s (books=%s, web=%s, data=%s)",
		serverVersion, srv.addr, srv.booksDir, srv.webDir, srv.dataDir)

	if err := http.ListenAndServe(srv.addr, withCORS(mux)); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("[HTTP] %s %s", r.Method, r.URL.RequestURI())
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Range")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleClientError(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 16*1024))
	log.Printf("[CLIENT_ERR] %s", strings.TrimSpace(string(body)))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSystemStop(w http.ResponseWriter, r *http.Request) {
	s.audio.Stop()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stopping": true})
	go func() {
		log.Printf("[BE-Kindle] Exit requested — closing Mesquite WAF and returning to Kindle Home")
		// 1. Ask appmgrd to stop our Mesquite app (with strict 2s timeout so it can never hang)
		if lipcBin, err := exec.LookPath("lipc-set-prop"); err == nil {
			ctx1, cancel1 := context.WithTimeout(context.Background(), 2*time.Second)
			_ = exec.CommandContext(ctx1, lipcBin, "com.lab126.appmgrd", "stop", "app://com.bilingualedition.reader").Run()
			cancel1()
		}
		// 2. Ensure our Mesquite process actually terminates so Kindle returns to Home Library cleanly
		// (Do NOT call appmgrd start app://com.lab126.booklet.home — fw 5.20.x shows "selected application could not be started")
		if pkillBin, err := exec.LookPath("pkill"); err == nil {
			ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
			_ = exec.CommandContext(ctx2, pkillBin, "-f", "mesquite -l com.bilingualedition.reader").Run()
			cancel2()
		}
		time.Sleep(200 * time.Millisecond)
		os.Exit(0)
	}()
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	_, gstErr := exec.LookPath("gst-launch-1.0")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"version":        serverVersion,
		"goos":           runtime.GOOS,
		"goarch":         runtime.GOARCH,
		"booksDir":       s.booksDir,
		"dataDir":        s.dataDir,
		"reportFile":     s.reportFile,
		"initialMode":    s.initialMode,
		"hasNativeAudio": gstErr == nil,
		"uptimeSec":      int64(time.Since(s.startedAt).Seconds()),
	})
}

func runCmdTrim(name string, args ...string) string {
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	out, err := exec.Command(path, args...).CombinedOutput()
	if err != nil && len(out) == 0 {
		return "ERR: " + err.Error()
	}
	return strings.TrimSpace(string(out))
}

func readFileTrim(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func collectSystemProbe(s *Server) map[string]any {
	tools := []string{
		"sqlite3", "gst-launch-1.0", "gst-inspect-1.0", "gst-launch-0.10",
		"aplay", "mpg123", "lipc-get-prop", "lipc-set-prop", "lipc-probe",
		"curl", "mesquite", "eips", "fbink",
	}
	toolPaths := make(map[string]string, len(tools))
	for _, t := range tools {
		if p, err := exec.LookPath(t); err == nil {
			toolPaths[t] = p
		} else {
			toolPaths[t] = ""
		}
	}

	abi := "unknown"
	if runtime.GOOS == "linux" {
		if _, err := os.Stat("/lib/ld-linux-armhf.so.3"); err == nil {
			abi = "armhf (kindlehf)"
		} else if _, err := os.Stat("/lib/ld-linux.so.3"); err == nil {
			abi = "armel (soft-float)"
		}
	} else {
		abi = runtime.GOOS + "/" + runtime.GOARCH
	}

	memSummary := ""
	if rawMem := readFileTrim("/proc/meminfo"); rawMem != "" {
		lines := strings.Split(rawMem, "\n")
		var keep []string
		for _, ln := range lines {
			if strings.HasPrefix(ln, "MemTotal:") ||
				strings.HasPrefix(ln, "MemFree:") ||
				strings.HasPrefix(ln, "MemAvailable:") ||
				strings.HasPrefix(ln, "SwapTotal:") {
				keep = append(keep, strings.TrimSpace(ln))
			}
		}
		memSummary = strings.Join(keep, " | ")
	}

	btStatus := ""
	if toolPaths["lipc-get-prop"] != "" {
		btState := runCmdTrim("lipc-get-prop", "com.lab126.btfd", "BTstate")
		btDev := runCmdTrim("lipc-get-prop", "com.lab126.btfd", "BTconnectedDevName")
		audioOut := runCmdTrim("lipc-get-prop", "com.lab126.audiomgrd", "audioOutputConnected")
		btStatus = fmt.Sprintf("BTstate=%s | dev=%s | audioOutputConnected=%s", btState, btDev, audioOut)
	}

	books, _ := s.library.Scan()

	return map[string]any{
		"timestamp":       time.Now().Format(time.RFC3339),
		"serverVersion":   serverVersion,
		"goos":            runtime.GOOS,
		"goarch":          runtime.GOARCH,
		"detectedABI":     abi,
		"uname":           runCmdTrim("uname", "-a"),
		"prettyVersion":   readFileTrim("/etc/prettyversion.txt"),
		"memInfo":         memSummary,
		"booksDir":        s.booksDir,
		"booksFoundCount": len(books),
		"tools":           toolPaths,
		"btStatus":        btStatus,
		"reportFile":      s.reportFile,
	}
}

func (s *Server) handleProbeSystem(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, collectSystemProbe(s))
}

func (s *Server) handleProbeReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 512*1024))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var clientReport map[string]any
	_ = json.Unmarshal(body, &clientReport)

	combined := map[string]any{
		"generatedAt": time.Now().Format(time.RFC3339),
		"system":      collectSystemProbe(s),
		"webkit":      clientReport,
	}
	pretty, err := json.MarshalIndent(combined, "", "  ")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_ = os.MkdirAll(filepath.Dir(s.reportFile), 0755)
	if err := os.WriteFile(s.reportFile, pretty, 0644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok":    false,
			"error": err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"reportFile": s.reportFile,
		"bytes":      len(pretty),
	})
}

func (s *Server) handleBooksList(w http.ResponseWriter, r *http.Request) {
	books, err := s.library.Scan()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if books == nil {
		books = []BookSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"booksDir": s.booksDir,
		"books":    books,
	})
}

func (s *Server) handleBookSubroutes(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/books/")
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}
	bookID := parts[0]
	action := parts[1]
	sub := ""
	if len(parts) == 3 {
		sub = parts[2]
	}

	book, ok := s.library.Get(bookID)
	if !ok {
		_, _ = s.library.Scan()
		book, ok = s.library.Get(bookID)
		if !ok {
			http.NotFound(w, r)
			return
		}
	}

	switch action {
	case "manifest":
		m, err := s.library.LoadManifest(book)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, m)

	case "cover":
		if book.CoverHref == "" {
			http.NotFound(w, r)
			return
		}
		data, ct, err := s.library.ReadEpubResource(book, book.CoverHref)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(data)

	case "chapter":
		idx, err := strconv.Atoi(sub)
		if err != nil || idx < 0 {
			http.Error(w, "invalid chapter index", http.StatusBadRequest)
			return
		}
		payload, err := s.library.LoadChapter(book, idx)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, payload)

	case "resource":
		data, ct, err := s.library.ReadEpubResource(book, sub)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(data)

	case "align":
		wordID := r.URL.Query().Get("wordId")
		res, err := s.library.QueryWordMappings(book, wordID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)

	case "concordance":
		word := r.URL.Query().Get("word")
		lemma := r.URL.Query().Get("lemma")
		hits, err := s.library.SearchConcordance(book, word, lemma, 20)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"hits": hits})

	case "audiobook":
		if sub == "sync" {
			localPath, err := s.library.ExtractBundleFile(book, "audiobook/sync.json")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			http.ServeFile(w, r, localPath)
			return
		}
		http.NotFound(w, r)

	case "tts":
		if sub == "manifest" {
			localPath, err := s.library.ExtractBundleFile(book, "audio/manifest.json")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			http.ServeFile(w, r, localPath)
			return
		}
		http.NotFound(w, r)

	case "bundle":
		localPath, err := s.library.ExtractBundleFile(book, sub)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, localPath)

	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/api/state/")
	if key == "" || !safeTokenIDRe.MatchString(key) {
		http.Error(w, "invalid state key", http.StatusBadRequest)
		return
	}
	target := filepath.Join(s.dataDir, key+".json")

	switch r.Method {
	case http.MethodGet:
		b, err := os.ReadFile(target)
		if err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write([]byte("{}"))
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(b)

	case http.MethodPost, http.MethodPut:
		body, err := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		tmp := target + ".tmp"
		if err := os.WriteFile(tmp, body, 0644); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := os.Rename(tmp, target); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bytes": len(body)})

	default:
		http.Error(w, "GET or POST required", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	cleanPath := filepath.Clean(r.URL.Path)
	if cleanPath == "/" || cleanPath == "." {
		cleanPath = "/index.html"
	}
	fullPath := filepath.Join(s.webDir, filepath.FromSlash(cleanPath))
	if st, err := os.Stat(fullPath); err == nil && !st.IsDir() {
		if strings.HasSuffix(fullPath, ".html") {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		}
		http.ServeFile(w, r, fullPath)
		return
	}

	indexPath := filepath.Join(s.webDir, "index.html")
	if _, err := os.Stat(indexPath); err == nil {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		http.ServeFile(w, r, indexPath)
		return
	}
	http.Error(w, fmt.Sprintf("UI not built yet (missing %s). Run 'npm run build'.", indexPath), http.StatusNotFound)
}
