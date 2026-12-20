package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	chapterPrefixRe = regexp.MustCompile(`^[st]_(c\d+)`)
	safeTokenIDRe   = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)
)

type WordAlignResult struct {
	WordID    string   `json:"wordId"`
	Matches   []string `json:"matches"`
	Direction string   `json:"direction"`
	DBUsed    string   `json:"dbUsed,omitempty"`
}

func (l *BookLibrary) QueryWordMappings(book *BookSummary, wordID string) (WordAlignResult, error) {
	res := WordAlignResult{
		WordID:  wordID,
		Matches: []string{},
	}
	if !safeTokenIDRe.MatchString(wordID) {
		return res, fmt.Errorf("invalid wordId format")
	}
	if !book.HasWordMappings || len(book.MappingFiles) == 0 {
		return res, nil
	}

	dbArchivePath := selectMappingDB(book.MappingFiles, wordID)
	if dbArchivePath == "" {
		return res, nil
	}
	res.DBUsed = dbArchivePath

	localDBPath, err := l.ExtractBundleFile(book, dbArchivePath)
	if err != nil {
		return res, err
	}

	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		return res, fmt.Errorf("sqlite3 binary not found in PATH")
	}

	var query string
	if strings.HasPrefix(wordID, "t_") {
		res.Direction = "target_to_source"
		query = fmt.Sprintf("SELECT source_id FROM word_mappings WHERE target_id = '%s';", wordID)
	} else {
		res.Direction = "source_to_target"
		query = fmt.Sprintf("SELECT target_id FROM word_mappings WHERE source_id = '%s';", wordID)
	}

	cmd := exec.Command(sqliteBin, "-noheader", "-batch", localDBPath, query)
	out, err := cmd.Output()
	if err != nil {
		return res, err
	}

	seen := make(map[string]bool)
	for _, line := range strings.Split(string(out), "\n") {
		tok := strings.TrimSpace(line)
		if tok != "" && !seen[tok] {
			seen[tok] = true
			res.Matches = append(res.Matches, tok)
		}
	}
	return res, nil
}

func selectMappingDB(mappingFiles []string, wordID string) string {
	if m := chapterPrefixRe.FindStringSubmatch(wordID); len(m) == 2 {
		chapterTag := "_" + strings.ToLower(m[1]) + ".db"
		for _, f := range mappingFiles {
			if strings.HasSuffix(strings.ToLower(f), chapterTag) {
				return f
			}
		}
	}
	for _, f := range mappingFiles {
		lower := strings.ToLower(f)
		if strings.HasSuffix(lower, "mappings.db") || strings.HasSuffix(lower, "word_mappings.db") {
			return f
		}
	}
	return mappingFiles[0]
}

// handleDictionaryLookup tries local offline SQLite dictionaries first, then proxies
// to the Bilingual Edition edge dictionary over Go's modern TLS 1.3 stack if Wi-Fi is online.
func (s *Server) handleDictionaryLookup(w http.ResponseWriter, r *http.Request) {
	word := strings.TrimSpace(r.URL.Query().Get("word"))
	lemma := strings.TrimSpace(r.URL.Query().Get("lemma"))
	srcLang := strings.TrimSpace(r.URL.Query().Get("src"))
	tgtLang := strings.TrimSpace(r.URL.Query().Get("tgt"))
	if word == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing word"})
		return
	}
	if srcLang == "" {
		srcLang = "de"
	}
	if tgtLang == "" {
		tgtLang = "en"
	}

	// Normalize SinaTools Arabic lemmas ("أحس | أحس ب" -> "أحس", "كان2" -> "كان") & strip diacritics
	cleanLemmas := splitLemmaCandidates(lemma)
	cleanWord := normalizeSearchTerm(word)
	queryWord := cleanWord
	if len(cleanLemmas) > 0 {
		queryWord = cleanLemmas[0]
	}
	if queryWord == "" {
		queryWord = word
	}

	examplesOnly := r.URL.Query().Get("examplesOnly") == "1"

	// 1. Check downloaded Bilingual Edition offline dictionary packs first (< 2ms, 100% offline!)
	hasOfflineForPair := false
	if !examplesOnly && s.offlineDicts != nil {
		if offlineRes, hasDict := s.offlineDicts.Lookup(word, lemma, srcLang, tgtLang); hasDict {
			hasOfflineForPair = true
			if offlineRes != nil && offlineRes.Found {
				writeJSON(w, http.StatusOK, map[string]any{
					"source":            "offline-pack",
					"hasOfflineForPair": true,
					"dictId":            offlineRes.DictID,
					"dictName":          offlineRes.DictName,
					"dictSource":        offlineRes.DictSource,
					"word":              word,
					"headword":          offlineRes.Headword,
					"matchedVia":        offlineRes.MatchedVia,
					"ipa":               offlineRes.IPA,
					"senses":            offlineRes.Senses,
					"definition":        offlineRes.Definition,
					"examples":          []any{},
				})
				return
			}
		}
	}

	// 2. Check legacy local SQLite dictionaries in <dataDir>/../dictionaries/
	if !examplesOnly {
		dictDir := filepath.Join(filepath.Dir(s.dataDir), "dictionaries")
		if offlineDef := queryLocalSqliteDictionaries(dictDir, cleanWord, queryWord); offlineDef != "" {
			writeJSON(w, http.StatusOK, map[string]any{
				"source":            "offline",
				"hasOfflineForPair": true,
				"word":              word,
				"definition":        offlineDef,
				"examples":          []any{},
			})
			return
		}
	}

	// 3. Fallback to Bilingual Edition edge dictionary API over Go TLS 1.3 (graceful offline degradation)
	apiURL := fmt.Sprintf(
		"https://ebook-store-api.jeremyhbullard.workers.dev/api/dictionary?word=%s&src=%s&tgt=%s",
		url.QueryEscape(queryWord),
		url.QueryEscape(srcLang),
		url.QueryEscape(tgtLang),
	)

	reqHTTP, _ := http.NewRequest(http.MethodGet, apiURL, nil)
	if reqHTTP != nil {
		reqHTTP.Header.Set("User-Agent", kindleUserAgent)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(reqHTTP)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"source":            "offline-unavailable",
			"hasOfflineForPair": hasOfflineForPair,
			"word":              word,
			"definition":        "Offline mode (no local dictionary match and Wi-Fi unavailable).",
			"examples":          []any{},
		})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	var parsed map[string]any
	if json.Unmarshal(body, &parsed) == nil {
		parsed["source"] = "online"
		parsed["hasOfflineForPair"] = hasOfflineForPair
		writeJSON(w, http.StatusOK, parsed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source":            "online-raw",
		"hasOfflineForPair": hasOfflineForPair,
		"word":              word,
		"definition":        strings.TrimSpace(string(body)),
		"examples":          []any{},
	})
}

func sqlEscapeSingleQuote(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func queryLocalSqliteDictionaries(dictDir, word, lemma string) string {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		return ""
	}
	entries, err := os.ReadDir(dictDir)
	if err != nil {
		return ""
	}
	candidates := []string{strings.ToLower(word)}
	if lemma != "" && strings.ToLower(lemma) != candidates[0] {
		candidates = append(candidates, strings.ToLower(lemma))
	}

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".db") {
			continue
		}
		dbPath := filepath.Join(dictDir, e.Name())
		for _, cand := range candidates {
			esc := sqlEscapeSingleQuote(cand)
			// Try standard entries(word, definition) schema
			q := fmt.Sprintf("SELECT definition FROM entries WHERE lower(word) = '%s' LIMIT 3;", esc)
			out, err := exec.Command(sqliteBin, "-noheader", "-batch", dbPath, q).Output()
			if err == nil && strings.TrimSpace(string(out)) != "" {
				return strings.TrimSpace(string(out))
			}
		}
	}
	return ""
}
