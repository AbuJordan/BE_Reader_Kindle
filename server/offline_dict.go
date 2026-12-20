package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const dictCDNBase = "https://bilingual-dicts.pages.dev"

type DictCatalogPack struct {
	ID         string `json:"id"`
	Src        string `json:"src"`
	Tgt        string `json:"tgt"`
	PairKey    string `json:"pairKey"`
	Tier       string `json:"tier"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	License    string `json:"license"`
	EntryCount int    `json:"entryCount"`
	SizeBytes  int64  `json:"sizeBytes"`
	Path       string `json:"path"`
}

type DictCatalog struct {
	UpdatedAt string            `json:"updatedAt,omitempty"`
	Packs     []DictCatalogPack `json:"packs"`
}

type InstalledDictMeta struct {
	ID          string `json:"id"`
	PairKey     string `json:"pairKey"`
	Src         string `json:"src"`
	Tgt         string `json:"tgt"`
	Name        string `json:"name"`
	Source      string `json:"source"`
	License     string `json:"license,omitempty"`
	EntryCount  int    `json:"entryCount"`
	SizeBytes   int64  `json:"sizeBytes"`
	InstalledAt int64  `json:"installedAt"`
}

type DictRegistry struct {
	Installed    []InstalledDictMeta `json:"installed"`
	ActiveByPair map[string]string   `json:"activeByPair"`
}

type DictSense struct {
	POS     string   `json:"pos"`
	Glosses []string `json:"glosses"`
}

type OfflineDictEntry struct {
	Word   string      `json:"word"`
	Senses []DictSense `json:"senses"`
	IPA    string      `json:"ipa,omitempty"`
}

type loadedDictIndex struct {
	meta     InstalledDictMeta
	entries  map[string]*OfflineDictEntry
	forms    map[string][]string
	loadedAt time.Time
}

type OfflineLookupResult struct {
	Found      bool        `json:"found"`
	DictID     string      `json:"dictId"`
	DictName   string      `json:"dictName"`
	DictSource string      `json:"dictSource"`
	Headword   string      `json:"headword"`
	MatchedVia string      `json:"matchedVia,omitempty"`
	IPA        string      `json:"ipa,omitempty"`
	Senses     []DictSense `json:"senses"`
	Definition string      `json:"definition"`
}

type OfflineDictManager struct {
	mu           sync.Mutex
	dictDir      string
	registry     DictRegistry
	loaded       map[string]*loadedDictIndex
	catalogCache *DictCatalog
	catalogAt    time.Time
}

func NewOfflineDictManager(dataDir string) *OfflineDictManager {
	dir := filepath.Join(dataDir, "dictionaries")
	_ = os.MkdirAll(dir, 0755)
	mgr := &OfflineDictManager{
		dictDir: dir,
		registry: DictRegistry{
			Installed:    []InstalledDictMeta{},
			ActiveByPair: map[string]string{},
		},
		loaded: map[string]*loadedDictIndex{},
	}
	mgr.loadRegistry()
	return mgr
}

func normalizeDictLang(code string) string {
	c := strings.ToLower(strings.TrimSpace(code))
	if idx := strings.IndexAny(c, "-_"); idx > 0 {
		c = c[:idx]
	}
	switch c {
	case "cmn", "zho":
		return "zh"
	case "deu", "ger":
		return "de"
	case "fra", "fre":
		return "fr"
	case "spa":
		return "es"
	case "ara":
		return "ar"
	case "eng":
		return "en"
	case "ita":
		return "it"
	case "por":
		return "pt"
	case "rus":
		return "ru"
	case "jpn":
		return "ja"
	case "kor":
		return "ko"
	case "nld", "dut":
		return "nl"
	case "pol":
		return "pl"
	case "swe":
		return "sv"
	case "tur":
		return "tr"
	case "ell", "gre":
		return "el"
	case "fin":
		return "fi"
	case "ces", "cze":
		return "cs"
	case "hun":
		return "hu"
	case "hin":
		return "hi"
	case "heb", "iw", "hebrew":
		return "he"
	case "ukr":
		return "uk"
	case "vie":
		return "vi"
	case "fas", "per":
		return "fa"
	case "nob", "nno", "nor":
		return "no"
	case "dan":
		return "da"
	case "ron", "rum":
		return "ro"
	case "ind":
		return "id"
	case "lat":
		return "la"
	}
	if c == "" {
		return "en"
	}
	return c
}

func makePairKey(src, tgt string) string {
	return normalizeDictLang(src) + "-" + normalizeDictLang(tgt)
}

var dictEdgePunctRe = regexp.MustCompile(`^[.,/#!$%^&*;:{}=\-_` + "`" + `~()"'«»“”‘’¿¡?،؛\[\]<>。，！？、；：「」『』《》（）【】—…·～]+|[.,/#!$%^&*;:{}=\-_` + "`" + `~()"'«»“”‘’¿¡?،؛\[\]<>。，！？、；：「」『』《》（）【】—…·～]+$`)
var dictWhitespaceRe = regexp.MustCompile(`\s+`)

var dictArabicDiacriticsRe = regexp.MustCompile("[\u064B-\u065F\u0670\u0640]")

func normalizeDictLookupWord(w string) string {
	w = dictArabicDiacriticsRe.ReplaceAllString(w, "")
	w = strings.TrimSpace(w)
	w = dictEdgePunctRe.ReplaceAllString(w, "")
	w = dictWhitespaceRe.ReplaceAllString(w, " ")
	return strings.ToLower(strings.TrimSpace(w))
}

func normalizeDictArabicLoose(w string) string {
	n := normalizeDictLookupWord(w)
	var b strings.Builder
	b.Grow(len(n))
	for _, r := range n {
		switch r {
		case 'أ', 'إ', 'آ', 'ٱ':
			b.WriteRune('ا')
		case 'ى':
			b.WriteRune('ي')
		case 'ة':
			b.WriteRune('ه')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func hasArabicChars(s string) bool {
	for _, r := range s {
		if r >= 0x0600 && r <= 0x06FF {
			return true
		}
	}
	return false
}

func (m *OfflineDictManager) registryPath() string {
	return filepath.Join(m.dictDir, "index.json")
}

func (m *OfflineDictManager) packFilePath(dictID string) string {
	safe := strings.ReplaceAll(dictID, "/", "_")
	safe = strings.ReplaceAll(safe, "\\", "_")
	safe = strings.ReplaceAll(safe, "..", "_")
	return filepath.Join(m.dictDir, safe+".json.gz")
}

func (m *OfflineDictManager) loadRegistry() {
	b, err := os.ReadFile(m.registryPath())
	if err != nil {
		return
	}
	var reg DictRegistry
	if err := json.Unmarshal(b, &reg); err != nil {
		return
	}
	if reg.ActiveByPair == nil {
		reg.ActiveByPair = map[string]string{}
	}
	// Keep only packs whose .json.gz actually exists on disk
	valid := make([]InstalledDictMeta, 0, len(reg.Installed))
	for _, item := range reg.Installed {
		if _, err := os.Stat(m.packFilePath(item.ID)); err == nil {
			valid = append(valid, item)
		}
	}
	reg.Installed = valid
	m.registry = reg
}

func (m *OfflineDictManager) saveRegistryLocked() error {
	_ = os.MkdirAll(m.dictDir, 0755)
	b, err := json.MarshalIndent(m.registry, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.registryPath(), b, 0644)
}

func (m *OfflineDictManager) FetchCatalog(force bool) (*DictCatalog, error) {
	m.mu.Lock()
	if !force && m.catalogCache != nil && time.Since(m.catalogAt) < 6*time.Hour {
		cp := *m.catalogCache
		m.mu.Unlock()
		return &cp, nil
	}
	m.mu.Unlock()

	req, err := http.NewRequest(http.MethodGet, dictCDNBase+"/catalog.json", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", kindleUserAgent)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Wi-Fi error fetching dictionary catalog: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("catalog HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, err
	}
	var cat DictCatalog
	if err := json.Unmarshal(body, &cat); err != nil {
		return nil, err
	}

	m.mu.Lock()
	m.catalogCache = &cat
	m.catalogAt = time.Now()
	m.mu.Unlock()
	return &cat, nil
}

func (m *OfflineDictManager) ListInstalled() (installed []InstalledDictMeta, activeByPair map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	installed = append([]InstalledDictMeta{}, m.registry.Installed...)
	activeByPair = make(map[string]string, len(m.registry.ActiveByPair))
	for k, v := range m.registry.ActiveByPair {
		activeByPair[k] = v
	}
	return
}

func (m *OfflineDictManager) SetActive(dictID, src, tgt string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var found *InstalledDictMeta
	for i := range m.registry.Installed {
		if m.registry.Installed[i].ID == dictID {
			found = &m.registry.Installed[i]
			break
		}
	}
	if found == nil {
		return fmt.Errorf("dictionary %q is not installed", dictID)
	}
	pk := found.PairKey
	if pk == "" {
		pk = makePairKey(src, tgt)
	}
	m.registry.ActiveByPair[pk] = dictID
	return m.saveRegistryLocked()
}

func (m *OfflineDictManager) Remove(dictID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_ = os.Remove(m.packFilePath(dictID))
	delete(m.loaded, dictID)

	next := make([]InstalledDictMeta, 0, len(m.registry.Installed))
	var removedPair string
	for _, item := range m.registry.Installed {
		if item.ID == dictID {
			removedPair = item.PairKey
			continue
		}
		next = append(next, item)
	}
	m.registry.Installed = next

	if removedPair != "" && m.registry.ActiveByPair[removedPair] == dictID {
		delete(m.registry.ActiveByPair, removedPair)
		for _, item := range next {
			if item.PairKey == removedPair {
				m.registry.ActiveByPair[removedPair] = item.ID
				break
			}
		}
	}
	return m.saveRegistryLocked()
}

func (m *OfflineDictManager) DownloadAndInstall(pack DictCatalogPack) (*InstalledDictMeta, error) {
	if strings.TrimSpace(pack.ID) == "" || strings.TrimSpace(pack.Path) == "" {
		return nil, fmt.Errorf("invalid dictionary pack")
	}
	dlURL := pack.Path
	if !strings.HasPrefix(dlURL, "http://") && !strings.HasPrefix(dlURL, "https://") {
		dlURL = dictCDNBase + dlURL
	}

	req, err := http.NewRequest(http.MethodGet, dlURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", kindleUserAgent)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 40*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("download interrupted: %w", err)
	}

	// Ensure we store gzip-compressed bytes on disk
	var gzBytes []byte
	var jsonBytes []byte
	if len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		gzBytes = raw
		gr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("corrupt gzip pack: %w", err)
		}
		jsonBytes, err = io.ReadAll(gr)
		_ = gr.Close()
		if err != nil {
			return nil, fmt.Errorf("decompress failed: %w", err)
		}
	} else {
		jsonBytes = raw
		var buf bytes.Buffer
		gw := gzip.NewWriter(&buf)
		_, _ = gw.Write(raw)
		_ = gw.Close()
		gzBytes = buf.Bytes()
	}

	idx, meta, err := parseDictPackJSON(jsonBytes, pack, int64(len(gzBytes)))
	if err != nil {
		return nil, fmt.Errorf("invalid dictionary format: %w", err)
	}

	_ = os.MkdirAll(m.dictDir, 0755)
	tmpFile := m.packFilePath(meta.ID) + ".tmp"
	if err := os.WriteFile(tmpFile, gzBytes, 0644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmpFile, m.packFilePath(meta.ID)); err != nil {
		_ = os.Remove(tmpFile)
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	replaced := false
	for i := range m.registry.Installed {
		if m.registry.Installed[i].ID == meta.ID {
			m.registry.Installed[i] = meta
			replaced = true
			break
		}
	}
	if !replaced {
		m.registry.Installed = append(m.registry.Installed, meta)
	}
	m.registry.ActiveByPair[meta.PairKey] = meta.ID
	if err := m.saveRegistryLocked(); err != nil {
		return nil, err
	}

	// Cache loaded index right away (evicting oldest if > 2 loaded)
	m.cacheLoadedLocked(idx)
	log.Printf("[OfflineDict] Installed %s (%d entries, %d KB)", meta.ID, meta.EntryCount, meta.SizeBytes/1024)
	cp := meta
	return &cp, nil
}

func (m *OfflineDictManager) cacheLoadedLocked(idx *loadedDictIndex) {
	m.loaded[idx.meta.ID] = idx
	if len(m.loaded) <= 2 {
		return
	}
	var oldestID string
	var oldestTime time.Time
	for id, v := range m.loaded {
		if id == idx.meta.ID {
			continue
		}
		if oldestID == "" || v.loadedAt.Before(oldestTime) {
			oldestID = id
			oldestTime = v.loadedAt
		}
	}
	if oldestID != "" {
		delete(m.loaded, oldestID)
	}
}

func parseDictPackJSON(jsonBytes []byte, fallback DictCatalogPack, diskSize int64) (*loadedDictIndex, InstalledDictMeta, error) {
	var raw struct {
		ID         string            `json:"id"`
		Src        string            `json:"src"`
		Tgt        string            `json:"tgt"`
		Name       string            `json:"name"`
		Source     string            `json:"source"`
		License    string            `json:"license"`
		EntryCount int               `json:"entryCount"`
		Entries    []json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(jsonBytes, &raw); err != nil {
		return nil, InstalledDictMeta{}, err
	}

	id := raw.ID
	if id == "" {
		id = fallback.ID
	}
	src := normalizeDictLang(raw.Src)
	if raw.Src == "" {
		src = normalizeDictLang(fallback.Src)
	}
	tgt := normalizeDictLang(raw.Tgt)
	if raw.Tgt == "" {
		tgt = normalizeDictLang(fallback.Tgt)
	}
	name := raw.Name
	if name == "" {
		name = fallback.Name
	}
	source := raw.Source
	if source == "" {
		source = fallback.Source
	}

	entries := make(map[string]*OfflineDictEntry, len(raw.Entries))
	forms := make(map[string][]string, len(raw.Entries))
	isArabic := src == "ar"

	addForm := func(formKey, lemmaKey string) {
		if formKey == "" || formKey == lemmaKey {
			return
		}
		arr := forms[formKey]
		for _, existing := range arr {
			if existing == lemmaKey {
				return
			}
		}
		if len(arr) < 10 {
			forms[formKey] = append(arr, lemmaKey)
		}
	}

	for _, rowRaw := range raw.Entries {
		var row []json.RawMessage
		if err := json.Unmarshal(rowRaw, &row); err != nil || len(row) < 2 {
			continue
		}
		var displayWord string
		if err := json.Unmarshal(row[0], &displayWord); err != nil {
			continue
		}
		displayWord = strings.TrimSpace(displayWord)
		nk := normalizeDictLookupWord(displayWord)
		if nk == "" {
			continue
		}

		senses := parseSensesRaw(row[1])
		if len(senses) == 0 {
			continue
		}
		var ipa string
		if len(row) >= 3 {
			_ = json.Unmarshal(row[2], &ipa)
		}
		var formList []string
		if len(row) >= 4 {
			_ = json.Unmarshal(row[3], &formList)
		}

		if existing, ok := entries[nk]; !ok {
			if len(senses) > 8 {
				senses = senses[:8]
			}
			entries[nk] = &OfflineDictEntry{
				Word:   displayWord,
				Senses: senses,
				IPA:    ipa,
			}
		} else if len(existing.Senses) < 8 {
			for _, s := range senses {
				if len(existing.Senses) >= 8 {
					break
				}
				existing.Senses = append(existing.Senses, s)
			}
		}

		wordHasArabic := isArabic || hasArabicChars(nk)
		if wordHasArabic {
			loose := normalizeDictArabicLoose(nk)
			if loose != "" && loose != nk {
				addForm(loose, nk)
			}
		}
		for _, f := range formList {
			fnk := normalizeDictLookupWord(f)
			if fnk == "" || fnk == nk {
				continue
			}
			addForm(fnk, nk)
			if wordHasArabic {
				looseF := normalizeDictArabicLoose(fnk)
				if looseF != "" && looseF != fnk && looseF != nk {
					addForm(looseF, nk)
				}
			}
		}
	}

	count := len(entries)
	if count == 0 {
		count = raw.EntryCount
	}
	meta := InstalledDictMeta{
		ID:          id,
		PairKey:     makePairKey(src, tgt),
		Src:         src,
		Tgt:         tgt,
		Name:        name,
		Source:      source,
		License:     raw.License,
		EntryCount:  count,
		SizeBytes:   diskSize,
		InstalledAt: time.Now().Unix(),
	}
	idx := &loadedDictIndex{
		meta:     meta,
		entries:  entries,
		forms:    forms,
		loadedAt: time.Now(),
	}
	return idx, meta, nil
}

func parseSensesRaw(raw json.RawMessage) []DictSense {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	out := make([]DictSense, 0, len(items))
	for _, it := range items {
		// Try [pos, [glosses...]] array format
		var tuple []json.RawMessage
		if err := json.Unmarshal(it, &tuple); err == nil && len(tuple) >= 2 {
			var pos string
			var glosses []string
			_ = json.Unmarshal(tuple[0], &pos)
			_ = json.Unmarshal(tuple[1], &glosses)
			if len(glosses) > 0 {
				out = append(out, DictSense{POS: strings.TrimSpace(pos), Glosses: glosses})
				continue
			}
		}
		// Try {pos, glosses} object format
		var obj DictSense
		if err := json.Unmarshal(it, &obj); err == nil && len(obj.Glosses) > 0 {
			obj.POS = strings.TrimSpace(obj.POS)
			out = append(out, obj)
		}
	}
	return out
}

func (m *OfflineDictManager) getActiveDictForPair(srcLang, tgtLang string) (*loadedDictIndex, bool) {
	pk := makePairKey(srcLang, tgtLang)
	m.mu.Lock()
	var targetMeta *InstalledDictMeta
	activeID := m.registry.ActiveByPair[pk]
	if activeID != "" {
		for i := range m.registry.Installed {
			if m.registry.Installed[i].ID == activeID {
				cp := m.registry.Installed[i]
				targetMeta = &cp
				break
			}
		}
	}
	if targetMeta == nil {
		for i := range m.registry.Installed {
			if m.registry.Installed[i].PairKey == pk {
				cp := m.registry.Installed[i]
				targetMeta = &cp
				break
			}
		}
	}
	if targetMeta == nil {
		m.mu.Unlock()
		return nil, false
	}
	if cached, ok := m.loaded[targetMeta.ID]; ok {
		cached.loadedAt = time.Now()
		m.mu.Unlock()
		return cached, true
	}
	packPath := m.packFilePath(targetMeta.ID)
	m.mu.Unlock()

	raw, err := os.ReadFile(packPath)
	if err != nil {
		return nil, false
	}
	var jsonBytes []byte
	if len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		gr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, false
		}
		jsonBytes, err = io.ReadAll(gr)
		_ = gr.Close()
		if err != nil {
			return nil, false
		}
	} else {
		jsonBytes = raw
	}

	idx, _, err := parseDictPackJSON(jsonBytes, DictCatalogPack{
		ID:      targetMeta.ID,
		Src:     targetMeta.Src,
		Tgt:     targetMeta.Tgt,
		PairKey: targetMeta.PairKey,
		Name:    targetMeta.Name,
		Source:  targetMeta.Source,
		License: targetMeta.License,
	}, targetMeta.SizeBytes)
	if err != nil {
		return nil, false
	}
	idx.meta = *targetMeta

	m.mu.Lock()
	m.cacheLoadedLocked(idx)
	m.mu.Unlock()
	return idx, true
}

func formatConciseSenses(senses []DictSense) string {
	var parts []string
	limit := len(senses)
	if limit > 4 {
		limit = 4
	}
	for i := 0; i < limit; i++ {
		s := senses[i]
		if len(s.Glosses) == 0 {
			continue
		}
		gLim := len(s.Glosses)
		if gLim > 4 {
			gLim = 4
		}
		top := strings.Join(s.Glosses[:gLim], "; ")
		if s.POS != "" {
			parts = append(parts, "("+s.POS+") "+top)
		} else {
			parts = append(parts, top)
		}
	}
	return strings.Join(parts, "\n")
}

func (m *OfflineDictManager) Lookup(word, lemma, srcLang, tgtLang string) (res *OfflineLookupResult, hasDictForPair bool) {
	idx, ok := m.getActiveDictForPair(srcLang, tgtLang)
	if !ok || idx == nil {
		return nil, false
	}

	// Build prioritized candidate list (cleaned SinaTools lemmas first, then surface word, then Arabic morphological stems)
	candidates := make([]string, 0, 12)
	seen := map[string]bool{}
	addCand := func(c string) {
		n := normalizeDictLookupWord(c)
		if n != "" && !seen[n] {
			seen[n] = true
			candidates = append(candidates, n)
		}
	}

	for _, lv := range splitLemmaCandidates(lemma) {
		addCand(lv)
		if sp := strings.IndexByte(lv, ' '); sp > 0 {
			addCand(lv[:sp])
		}
	}
	addCand(word)

	// Arabic morphological prefix/suffix stripping fallbacks
	if normalizeDictLang(srcLang) == "ar" || hasArabicChars(word) {
		baseList := append([]string{}, candidates...)
		prefixes := []string{"وال", "فال", "بال", "كال", "لل", "ال", "و", "ف", "ب", "ك", "ل", "س"}
		suffixes := []string{"هما", "كما", "ها", "هم", "هن", "كم", "نا", "ني", "ات", "ون", "ين", "ة", "ه", "ك", "ي"}
		for _, base := range baseList {
			addCand(normalizeDictArabicLoose(base))
			for _, p := range prefixes {
				if strings.HasPrefix(base, p) && len([]rune(base))-len([]rune(p)) >= 2 {
					stem := strings.TrimPrefix(base, p)
					addCand(stem)
					addCand(normalizeDictArabicLoose(stem))
					for _, sf := range suffixes {
						if strings.HasSuffix(stem, sf) && len([]rune(stem))-len([]rune(sf)) >= 2 {
							s2 := strings.TrimSuffix(stem, sf)
							addCand(s2)
							addCand(normalizeDictArabicLoose(s2))
						}
					}
				}
			}
			for _, sf := range suffixes {
				if strings.HasSuffix(base, sf) && len([]rune(base))-len([]rune(sf)) >= 2 {
					s2 := strings.TrimSuffix(base, sf)
					addCand(s2)
					addCand(normalizeDictArabicLoose(s2))
				}
			}
		}
	}

	// 1. Direct headword match
	for _, c := range candidates {
		if entry, exists := idx.entries[c]; exists {
			return &OfflineLookupResult{
				Found:      true,
				DictID:     idx.meta.ID,
				DictName:   idx.meta.Name,
				DictSource: idx.meta.Source,
				Headword:   entry.Word,
				IPA:        entry.IPA,
				Senses:     entry.Senses,
				Definition: formatConciseSenses(entry.Senses),
			}, true
		}
	}

	// 2. Inflected form / loose Arabic match -> lemma headword
	for _, c := range candidates {
		if lemmas, exists := idx.forms[c]; exists && len(lemmas) > 0 {
			for _, lk := range lemmas {
				if entry, ok2 := idx.entries[lk]; ok2 {
					return &OfflineLookupResult{
						Found:      true,
						DictID:     idx.meta.ID,
						DictName:   idx.meta.Name,
						DictSource: idx.meta.Source,
						Headword:   entry.Word,
						MatchedVia: c,
						IPA:        entry.IPA,
						Senses:     entry.Senses,
						Definition: formatConciseSenses(entry.Senses),
					}, true
				}
			}
		}
	}

	return nil, true
}

// --- HTTP Handlers ---

func (s *Server) handleDictCatalog(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("refresh") == "1"
	cat, err := s.offlineDicts.FetchCatalog(force)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	installed, activeByPair := s.offlineDicts.ListInstalled()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"packs":        cat.Packs,
		"installed":    installed,
		"activeByPair": activeByPair,
	})
}

func (s *Server) handleDictInstalled(w http.ResponseWriter, r *http.Request) {
	installed, activeByPair := s.offlineDicts.ListInstalled()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"installed":    installed,
		"activeByPair": activeByPair,
	})
}

func (s *Server) handleDictDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var pack DictCatalogPack
	if err := json.NewDecoder(r.Body).Decode(&pack); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid request"})
		return
	}
	meta, err := s.offlineDicts.DownloadAndInstall(pack)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	installed, activeByPair := s.offlineDicts.ListInstalled()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"dict":         meta,
		"installed":    installed,
		"activeByPair": activeByPair,
	})
}

func (s *Server) handleDictSetActive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		DictID string `json:"dictId"`
		Src    string `json:"src"`
		Tgt    string `json:"tgt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid request"})
		return
	}
	if err := s.offlineDicts.SetActive(req.DictID, req.Src, req.Tgt); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	installed, activeByPair := s.offlineDicts.ListInstalled()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"installed":    installed,
		"activeByPair": activeByPair,
	})
}

func (s *Server) handleDictRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		DictID string `json:"dictId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid request"})
		return
	}
	if err := s.offlineDicts.Remove(req.DictID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	installed, activeByPair := s.offlineDicts.ListInstalled()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"installed":    installed,
		"activeByPair": activeByPair,
	})
}
