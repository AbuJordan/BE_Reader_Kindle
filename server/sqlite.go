package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

var (
	chapterPrefixRe = regexp.MustCompile(`^[st]_(c\d+)`)
	safeTokenIDRe   = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)
)

type WordAlignResult struct {
	WordID    string   `json:"wordId"`
	Matches   []string `json:"matches"`
	Direction string   `json:"direction"` // "source_to_target" | "target_to_source"
	DBUsed    string   `json:"dbUsed,omitempty"`
}

// QueryWordMappings uses the Kindle's built-in /usr/bin/sqlite3 binary against the chapter's
// extracted mappings_cXX.db (or unified mappings.db), avoiding WASM/sql-asm RAM bloat.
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
