package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"mime"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

type BookSummary struct {
	ID              string   `json:"id"`
	FileName        string   `json:"fileName"`
	FilePath        string   `json:"filePath"`
	Format          string   `json:"format"` // "be" | "epub"
	SizeBytes       int64    `json:"sizeBytes"`
	ModTime         int64    `json:"modTime"`
	Title           string   `json:"title"`
	Author          string   `json:"author"`
	Language        string   `json:"language"`
	TargetLanguage  string   `json:"targetLanguage,omitempty"`
	TranslationType string   `json:"translationType,omitempty"` // "human" | "machine"
	ChapterCount    int      `json:"chapterCount"`
	HasWordMappings bool     `json:"hasWordMappings"`
	SplitMappings   bool     `json:"splitMappings"`
	HasAudiobook    bool     `json:"hasAudiobook"`
	HasTtsCache     bool     `json:"hasTtsCache"`
	HasCover        bool     `json:"hasCover"`
	CoverHref       string   `json:"-"`
	MappingFiles    []string `json:"-"`
	EpubInnerPath   string   `json:"-"`
}

type SpineItem struct {
	Index int    `json:"index"`
	ID    string `json:"id"`
	Href  string `json:"href"`
	Title string `json:"title"`
}

type TocItem struct {
	Title      string `json:"title"`
	Href       string `json:"href"`
	SpineIndex int    `json:"spineIndex"`
	Level      int    `json:"level"`
}

type BookManifest struct {
	BookSummary
	OpfDir string      `json:"opfDir"`
	Spine  []SpineItem `json:"spine"`
	Toc    []TocItem   `json:"toc"`
}

type ChapterPayload struct {
	Index           int    `json:"index"`
	TotalChapters   int    `json:"totalChapters"`
	Href            string `json:"href"`
	Title           string `json:"title"`
	SourceLang      string `json:"sourceLang"`
	TargetLang      string `json:"targetLang"`
	IsRtl           bool   `json:"isRtl"`
	BodyHTML        string `json:"bodyHtml"`
}

type BookLibrary struct {
	booksDir         string
	tmpDir           string
	mu               sync.RWMutex
	books            map[string]*BookSummary
	order            []string
	concordanceCache map[string]*BookConcordanceIndex
}

func NewBookLibrary(booksDir, tmpDir string) *BookLibrary {
	return &BookLibrary{
		booksDir:         booksDir,
		tmpDir:           tmpDir,
		books:            make(map[string]*BookSummary),
		concordanceCache: make(map[string]*BookConcordanceIndex),
	}
}

func stableBookID(fileName string) string {
	h := sha1.Sum([]byte(strings.ToLower(fileName)))
	return hex.EncodeToString(h[:8])
}

func (l *BookLibrary) Scan() ([]BookSummary, error) {
	_ = os.MkdirAll(l.booksDir, 0755)
	entries, err := os.ReadDir(l.booksDir)
	if err != nil {
		return nil, err
	}

	nextMap := make(map[string]*BookSummary)
	var list []BookSummary

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".be") && !strings.HasSuffix(lower, ".epub") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		fullPath := filepath.Join(l.booksDir, name)
		summary, err := inspectBookArchive(fullPath, info)
		if err != nil {
			summary = BookSummary{
				ID:        stableBookID(name),
				FileName:  name,
				FilePath:  fullPath,
				Format:    strings.TrimPrefix(filepath.Ext(lower), "."),
				SizeBytes: info.Size(),
				ModTime:   info.ModTime().Unix(),
				Title:     strings.TrimSuffix(name, filepath.Ext(name)),
			}
		}
		cp := summary
		nextMap[summary.ID] = &cp
		list = append(list, summary)
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].ModTime > list[j].ModTime
	})

	order := make([]string, 0, len(list))
	for _, b := range list {
		order = append(order, b.ID)
	}

	l.mu.Lock()
	l.books = nextMap
	l.order = order
	l.mu.Unlock()

	return list, nil
}

func (l *BookLibrary) Get(id string) (*BookSummary, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	b, ok := l.books[id]
	return b, ok
}

func (l *BookLibrary) openEpubReader(book *BookSummary) (*zip.ReadCloser, error) {
	if book.Format == "epub" || book.EpubInnerPath == "" {
		return zip.OpenReader(book.FilePath)
	}

	cacheDir := filepath.Join(l.tmpDir, "books", book.ID)
	_ = os.MkdirAll(cacheDir, 0755)
	cachedEpub := filepath.Join(cacheDir, "book.epub")

	if st, err := os.Stat(cachedEpub); err == nil && st.Size() > 0 && st.ModTime().Unix() >= book.ModTime {
		return zip.OpenReader(cachedEpub)
	}

	zr, err := zip.OpenReader(book.FilePath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.Name == book.EpubInnerPath {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			tmpPath := cachedEpub + ".tmp"
			out, err := os.Create(tmpPath)
			if err != nil {
				rc.Close()
				return nil, err
			}
			_, copyErr := io.Copy(out, rc)
			rc.Close()
			out.Close()
			if copyErr != nil {
				_ = os.Remove(tmpPath)
				return nil, copyErr
			}
			_ = os.Rename(tmpPath, cachedEpub)
			return zip.OpenReader(cachedEpub)
		}
	}
	return nil, fmt.Errorf("inner epub %q not found in bundle", book.EpubInnerPath)
}

func inspectBookArchive(fullPath string, info os.FileInfo) (BookSummary, error) {
	name := info.Name()
	lower := strings.ToLower(name)
	format := "epub"
	if strings.HasSuffix(lower, ".be") {
		format = "be"
	}

	s := BookSummary{
		ID:        stableBookID(name),
		FileName:  name,
		FilePath:  fullPath,
		Format:    format,
		SizeBytes: info.Size(),
		ModTime:   info.ModTime().Unix(),
		Title:     strings.TrimSuffix(name, filepath.Ext(name)),
	}

	zr, err := zip.OpenReader(fullPath)
	if err != nil {
		return s, err
	}
	defer zr.Close()

	if format == "be" {
		for _, f := range zr.File {
			ln := strings.ToLower(f.Name)
			if strings.HasSuffix(ln, ".epub") && s.EpubInnerPath == "" {
				s.EpubInnerPath = f.Name
			} else if strings.HasSuffix(ln, ".db") {
				s.HasWordMappings = true
				s.MappingFiles = append(s.MappingFiles, f.Name)
				if strings.Contains(ln, "_c") {
					s.SplitMappings = true
				}
			} else if ln == "audiobook/sync.json" {
				s.HasAudiobook = true
			} else if ln == "audio/manifest.json" {
				s.HasTtsCache = true
			}
		}
		if s.EpubInnerPath != "" {
			for _, f := range zr.File {
				if f.Name == s.EpubInnerPath && f.UncompressedSize64 <= 25*1024*1024 {
					rc, err := f.Open()
					if err == nil {
						data, readErr := io.ReadAll(rc)
						rc.Close()
						if readErr == nil {
							if innerZ, zErr := zip.NewReader(bytes.NewReader(data), int64(len(data))); zErr == nil {
								fillOpfSummary(innerZ.File, &s)
							}
						}
					}
					break
				}
			}
		}
	} else {
		fillOpfSummary(zr.File, &s)
	}

	return s, nil
}

type containerXML struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type opfPackage struct {
	Metadata struct {
		Titles    []string `xml:"title"`
		Creators  []string `xml:"creator"`
		Languages []string `xml:"language"`
		Metas     []struct {
			Name    string `xml:"name,attr"`
			Content string `xml:"content,attr"`
		} `xml:"meta"`
	} `xml:"metadata"`
	Manifest struct {
		Items []struct {
			ID         string `xml:"id,attr"`
			Href       string `xml:"href,attr"`
			MediaType  string `xml:"media-type,attr"`
			Properties string `xml:"properties,attr"`
		} `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		Toc      string `xml:"toc,attr"`
		Itemrefs []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

type ncxDoc struct {
	NavMap struct {
		NavPoints []ncxNavPoint `xml:"navPoint"`
	} `xml:"navMap"`
}

type ncxNavPoint struct {
	NavLabel struct {
		Text string `xml:"text"`
	} `xml:"navLabel"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Children []ncxNavPoint `xml:"navPoint"`
}

func readZipFileBytes(files []*zip.File, target string) ([]byte, error) {
	cleanTarget := strings.TrimPrefix(path.Clean("/"+target), "/")
	for _, f := range files {
		cleanName := strings.TrimPrefix(path.Clean("/"+f.Name), "/")
		if cleanName == cleanTarget {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, os.ErrNotExist
}

func parseOpfFromZip(files []*zip.File) (opfPackage, string, []byte, error) {
	var pkg opfPackage
	contBytes, err := readZipFileBytes(files, "META-INF/container.xml")
	if err != nil {
		return pkg, "", nil, err
	}
	var cont containerXML
	if err := xml.Unmarshal(contBytes, &cont); err != nil || len(cont.Rootfiles) == 0 {
		return pkg, "", nil, fmt.Errorf("invalid container.xml")
	}
	opfPath := cont.Rootfiles[0].FullPath
	opfBytes, err := readZipFileBytes(files, opfPath)
	if err != nil {
		return pkg, "", nil, err
	}
	if err := xml.Unmarshal(opfBytes, &pkg); err != nil {
		return pkg, "", opfBytes, err
	}
	opfDir := path.Dir(opfPath)
	if opfDir == "." {
		opfDir = ""
	}
	return pkg, opfDir, opfBytes, nil
}

func joinOpfHref(opfDir, href string) string {
	href = strings.TrimSpace(href)
	if opfDir == "" {
		return strings.TrimPrefix(path.Clean("/"+href), "/")
	}
	return strings.TrimPrefix(path.Clean("/"+path.Join(opfDir, href)), "/")
}

func fillOpfSummary(files []*zip.File, s *BookSummary) {
	pkg, opfDir, opfBytes, err := parseOpfFromZip(files)
	if err != nil {
		return
	}
	if len(pkg.Metadata.Titles) > 0 && strings.TrimSpace(pkg.Metadata.Titles[0]) != "" {
		s.Title = strings.TrimSpace(pkg.Metadata.Titles[0])
	}
	if len(pkg.Metadata.Creators) > 0 {
		s.Author = strings.TrimSpace(pkg.Metadata.Creators[0])
	}
	if len(pkg.Metadata.Languages) > 0 {
		s.Language = strings.TrimSpace(pkg.Metadata.Languages[0])
	}
	if bytes.Contains(bytes.ToLower(opfBytes), []byte("machine-translation")) {
		s.TranslationType = "machine"
	} else {
		s.TranslationType = "human"
	}
	s.ChapterCount = len(pkg.Spine.Itemrefs)

	coverMetaID := ""
	for _, m := range pkg.Metadata.Metas {
		if strings.EqualFold(m.Name, "cover") && m.Content != "" {
			coverMetaID = m.Content
		}
	}

	for _, item := range pkg.Manifest.Items {
		isImg := strings.HasPrefix(item.MediaType, "image/")
		if !isImg {
			continue
		}
		if strings.Contains(item.Properties, "cover-image") ||
			(coverMetaID != "" && item.ID == coverMetaID) ||
			strings.Contains(strings.ToLower(item.ID), "cover") {
			s.CoverHref = joinOpfHref(opfDir, item.Href)
			s.HasCover = true
			break
		}
	}
}

func normalizeHrefNoFrag(href string) string {
	base := strings.SplitN(href, "#", 2)[0]
	base = strings.SplitN(base, "?", 2)[0]
	return strings.ToLower(strings.TrimPrefix(path.Clean("/"+base), "/"))
}

func flattenNcxPoints(points []ncxNavPoint, ncxDir string, spineByPath map[string]int, level int, out *[]TocItem) {
	for _, pt := range points {
		title := strings.TrimSpace(pt.NavLabel.Text)
		src := strings.TrimSpace(pt.Content.Src)
		if title != "" && src != "" {
			full := joinOpfHref(ncxDir, src)
			idx, ok := spineByPath[normalizeHrefNoFrag(full)]
			if !ok {
				// Fallback match by basename
				base := strings.ToLower(path.Base(strings.SplitN(full, "#", 2)[0]))
				for spPath, spIdx := range spineByPath {
					if strings.ToLower(path.Base(spPath)) == base {
						idx = spIdx
						ok = true
						break
					}
				}
			}
			if ok {
				*out = append(*out, TocItem{
					Title:      title,
					Href:       full,
					SpineIndex: idx,
					Level:      level,
				})
			}
		}
		if len(pt.Children) > 0 {
			flattenNcxPoints(pt.Children, ncxDir, spineByPath, level+1, out)
		}
	}
}

var navAnchorRe = regexp.MustCompile(`(?is)<a\b[^>]*href=["']([^"']+)["'][^>]*>(.*?)</a>`)
var stripTagRe = regexp.MustCompile(`(?s)<[^>]+>`)

func parseNavHtmlToc(navBytes []byte, navDir string, spineByPath map[string]int) []TocItem {
	var out []TocItem
	matches := navAnchorRe.FindAllSubmatch(navBytes, -1)
	for _, m := range matches {
		href := strings.TrimSpace(string(m[1]))
		title := strings.TrimSpace(stripTagRe.ReplaceAllString(string(m[2]), ""))
		if href == "" || title == "" {
			continue
		}
		full := joinOpfHref(navDir, href)
		idx, ok := spineByPath[normalizeHrefNoFrag(full)]
		if !ok {
			base := strings.ToLower(path.Base(strings.SplitN(full, "#", 2)[0]))
			for spPath, spIdx := range spineByPath {
				if strings.ToLower(path.Base(spPath)) == base {
					idx = spIdx
					ok = true
					break
				}
			}
		}
		if ok {
			out = append(out, TocItem{
				Title:      title,
				Href:       full,
				SpineIndex: idx,
				Level:      0,
			})
		}
	}
	return out
}

func (l *BookLibrary) LoadManifest(book *BookSummary) (*BookManifest, error) {
	zr, err := l.openEpubReader(book)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	pkg, opfDir, _, err := parseOpfFromZip(zr.File)
	if err != nil {
		return nil, err
	}

	itemByID := make(map[string]string, len(pkg.Manifest.Items))
	var ncxHref, navHref string
	for _, it := range pkg.Manifest.Items {
		href := joinOpfHref(opfDir, it.Href)
		itemByID[it.ID] = href
		if strings.Contains(it.Properties, "nav") {
			navHref = href
		}
		if it.MediaType == "application/x-dtbncx+xml" || (pkg.Spine.Toc != "" && it.ID == pkg.Spine.Toc) {
			ncxHref = href
		}
	}

	spine := make([]SpineItem, 0, len(pkg.Spine.Itemrefs))
	spineByPath := make(map[string]int, len(pkg.Spine.Itemrefs))
	for _, ref := range pkg.Spine.Itemrefs {
		href := itemByID[ref.IDRef]
		if href == "" {
			continue
		}
		idx := len(spine)
		spineByPath[normalizeHrefNoFrag(href)] = idx
		spine = append(spine, SpineItem{
			Index: idx,
			ID:    ref.IDRef,
			Href:  href,
			Title: fmt.Sprintf("Section %d", idx+1),
		})
	}

	// Parse TOC from NCX first, then EPUB 3 nav fallback
	var toc []TocItem
	if ncxHref != "" {
		if ncxBytes, err := readZipFileBytes(zr.File, ncxHref); err == nil {
			var doc ncxDoc
			if xml.Unmarshal(ncxBytes, &doc) == nil {
				ncxDir := path.Dir(ncxHref)
				if ncxDir == "." {
					ncxDir = ""
				}
				flattenNcxPoints(doc.NavMap.NavPoints, ncxDir, spineByPath, 0, &toc)
			}
		}
	}
	if len(toc) == 0 && navHref != "" {
		if navBytes, err := readZipFileBytes(zr.File, navHref); err == nil {
			navDir := path.Dir(navHref)
			if navDir == "." {
				navDir = ""
			}
			toc = parseNavHtmlToc(navBytes, navDir, spineByPath)
		}
	}

	// Propagate TOC labels onto matching spine items
	for _, ti := range toc {
		if ti.SpineIndex >= 0 && ti.SpineIndex < len(spine) && strings.HasPrefix(spine[ti.SpineIndex].Title, "Section ") {
			spine[ti.SpineIndex].Title = ti.Title
		}
	}
	if len(toc) == 0 {
		for _, sp := range spine {
			toc = append(toc, TocItem{
				Title:      sp.Title,
				Href:       sp.Href,
				SpineIndex: sp.Index,
				Level:      0,
			})
		}
	}

	summaryCopy := *book
	fillOpfSummary(zr.File, &summaryCopy)
	return &BookManifest{
		BookSummary: summaryCopy,
		OpfDir:      opfDir,
		Spine:       spine,
		Toc:         toc,
	}, nil
}

var (
	bodyExtractRe  = regexp.MustCompile(`(?is)<body\b[^>]*>(.*)</body>`)
	scriptStripRe  = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	styleStripRe   = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	imgSrcRe       = regexp.MustCompile(`(?i)(\bsrc\s*=\s*)(["'])([^"']+)(["'])`)
	svgHrefRe      = regexp.MustCompile(`(?i)(\b(?:xlink:)?href\s*=\s*)(["'])([^"']+\.(?:png|jpe?g|gif|svg|webp))(["'])`)
	srcLangAttrRe  = regexp.MustCompile(`(?i)<span\b[^>]*class=["'][^"']*\bsrc\b[^"']*["'][^>]*\blang=["']([^"']+)["']`)
	srcLangAttrRe2 = regexp.MustCompile(`(?i)<span\b[^>]*\blang=["']([^"']+)["'][^>]*class=["'][^"']*\bsrc\b[^"']*["']`)
	trgLangAttrRe  = regexp.MustCompile(`(?i)<span\b[^>]*class=["'][^"']*\btrans\b[^"']*["'][^>]*\blang=["']([^"']+)["']`)
	trgLangAttrRe2 = regexp.MustCompile(`(?i)<span\b[^>]*\blang=["']([^"']+)["'][^>]*class=["'][^"']*\btrans\b[^"']*["']`)
	arabicCharRe   = regexp.MustCompile(`[\x{0590}-\x{05FF}\x{0600}-\x{06FF}]`)
)

func isRtlLang(lang string) bool {
	l := strings.ToLower(strings.TrimSpace(lang))
	if len(l) >= 2 {
		l = l[:2]
	}
	switch l {
	case "ar", "he", "fa", "ur", "ug", "ps", "yi", "sd":
		return true
	}
	return false
}

func detectLangAttr(html string, re1, re2 *regexp.Regexp) string {
	if m := re1.FindStringSubmatch(html); len(m) == 2 {
		return strings.ToLower(strings.TrimSpace(m[1]))
	}
	if m := re2.FindStringSubmatch(html); len(m) == 2 {
		return strings.ToLower(strings.TrimSpace(m[1]))
	}
	return ""
}

func rewriteRelativeResources(bodyHTML, bookID, chapterHref string) string {
	chapterDir := path.Dir(chapterHref)
	if chapterDir == "." {
		chapterDir = ""
	}
	prefix := "/api/books/" + bookID + "/resource/"

	rewrite := func(re *regexp.Regexp, in string) string {
		return re.ReplaceAllStringFunc(in, func(match string) string {
			sub := re.FindStringSubmatch(match)
			if len(sub) < 5 {
				return match
			}
			attr, q1, val, q2 := sub[1], sub[2], strings.TrimSpace(sub[3]), sub[4]
			low := strings.ToLower(val)
			if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") ||
				strings.HasPrefix(low, "data:") || strings.HasPrefix(low, "/") || strings.HasPrefix(low, "#") {
				return match
			}
			resolved := joinOpfHref(chapterDir, val)
			return attr + q1 + prefix + resolved + q2
		})
	}

	out := rewrite(imgSrcRe, bodyHTML)
	out = rewrite(svgHrefRe, out)
	return out
}

func (l *BookLibrary) LoadChapter(book *BookSummary, chapterIdx int) (*ChapterPayload, error) {
	manifest, err := l.LoadManifest(book)
	if err != nil {
		return nil, err
	}
	if chapterIdx < 0 || chapterIdx >= len(manifest.Spine) {
		return nil, os.ErrNotExist
	}
	sp := manifest.Spine[chapterIdx]
	rawBytes, _, err := l.ReadEpubResource(book, sp.Href)
	if err != nil {
		return nil, err
	}

	rawHTML := string(rawBytes)
	bodyHTML := rawHTML
	if m := bodyExtractRe.FindStringSubmatch(rawHTML); len(m) == 2 {
		bodyHTML = m[1]
	}
	bodyHTML = scriptStripRe.ReplaceAllString(bodyHTML, "")
	bodyHTML = styleStripRe.ReplaceAllString(bodyHTML, "")
	bodyHTML = rewriteRelativeResources(bodyHTML, book.ID, sp.Href)

	srcLang := detectLangAttr(bodyHTML, srcLangAttrRe, srcLangAttrRe2)
	if srcLang == "" {
		srcLang = strings.ToLower(strings.TrimSpace(manifest.Language))
	}
	trgLang := detectLangAttr(bodyHTML, trgLangAttrRe, trgLangAttrRe2)
	if trgLang == "" {
		trgLang = "en"
	}
	rtl := isRtlLang(srcLang)
	if !rtl && srcLang == "" && arabicCharRe.MatchString(bodyHTML) {
		rtl = true
		srcLang = "ar"
	}

	return &ChapterPayload{
		Index:         chapterIdx,
		TotalChapters: len(manifest.Spine),
		Href:          sp.Href,
		Title:         sp.Title,
		SourceLang:    srcLang,
		TargetLang:    trgLang,
		IsRtl:         rtl,
		BodyHTML:      bodyHTML,
	}, nil
}

func (l *BookLibrary) ReadEpubResource(book *BookSummary, resourcePath string) ([]byte, string, error) {
	zr, err := l.openEpubReader(book)
	if err != nil {
		return nil, "", err
	}
	defer zr.Close()

	data, err := readZipFileBytes(zr.File, resourcePath)
	if err != nil {
		return nil, "", err
	}

	ext := strings.ToLower(filepath.Ext(resourcePath))
	ct := mime.TypeByExtension(ext)
	switch ext {
	case ".xhtml", ".html", ".htm":
		ct = "text/html; charset=utf-8"
	case ".css":
		ct = "text/css; charset=utf-8"
	case ".svg":
		ct = "image/svg+xml"
	case ".jpg", ".jpeg":
		ct = "image/jpeg"
	case ".png":
		ct = "image/png"
	case ".gif":
		ct = "image/gif"
	case ".webp":
		ct = "image/webp"
	case ".woff2":
		ct = "font/woff2"
	case ".woff":
		ct = "font/woff"
	case ".ttf":
		ct = "font/ttf"
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	return data, ct, nil
}

func (l *BookLibrary) ExtractBundleFile(book *BookSummary, innerPath string) (string, error) {
	cleanInner := strings.TrimPrefix(path.Clean("/"+innerPath), "/")
	cachePath := filepath.Join(l.tmpDir, "books", book.ID, "bundle", filepath.FromSlash(cleanInner))
	if st, err := os.Stat(cachePath); err == nil && st.Size() > 0 && st.ModTime().Unix() >= book.ModTime {
		return cachePath, nil
	}

	zr, err := zip.OpenReader(book.FilePath)
	if err != nil {
		return "", err
	}
	defer zr.Close()

	for _, f := range zr.File {
		if strings.TrimPrefix(path.Clean("/"+f.Name), "/") == cleanInner {
			if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err != nil {
				return "", err
			}
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			tmpOut := cachePath + ".tmp"
			out, err := os.Create(tmpOut)
			if err != nil {
				rc.Close()
				return "", err
			}
			_, copyErr := io.Copy(out, rc)
			rc.Close()
			out.Close()
			if copyErr != nil {
				_ = os.Remove(tmpOut)
				return "", copyErr
			}
			_ = os.Rename(tmpOut, cachePath)
			return cachePath, nil
		}
	}
	return "", os.ErrNotExist
}

type ConcordanceHit struct {
	ChapterIndex int    `json:"chapterIndex"`
	ChapterTitle string `json:"chapterTitle"`
	SrcText      string `json:"srcText"`
	TrgText      string `json:"trgText"`
}

type indexedSentence struct {
	ChapterIndex int
	ChapterTitle string
	SrcText      string
	NormSrcText  string
	TrgText      string
}

type BookConcordanceIndex struct {
	ModTime   int64
	Sentences []indexedSentence
	ByLemma   map[string][]int
}

var (
	spanOpenTagRe = regexp.MustCompile(`(?is)<span\b([^>]*)>`)
	attrClassRe   = regexp.MustCompile(`(?i)\bclass\s*=\s*["']([^"']+)["']`)
	attrIdRe      = regexp.MustCompile(`(?i)\bid\s*=\s*["']([^"']+)["']`)
	wTagLemmaRe   = regexp.MustCompile(`(?i)\bdata-l\s*=\s*["']([^"']+)["']`)
	arabicDiacRe  = regexp.MustCompile(`[\x{064B}-\x{065F}\x{0670}\x{06D6}-\x{06ED}]`)
	trailingDigRe = regexp.MustCompile(`\s*\d+$`)
	wsCollapseRe  = regexp.MustCompile(`\s+`)
)

func cleanPlainText(html string) string {
	txt := stripTagRe.ReplaceAllString(html, " ")
	return strings.TrimSpace(wsCollapseRe.ReplaceAllString(txt, " "))
}

// normalizeSearchTerm strips Arabic diacritics/tashkeel and trailing SinaTools sense digits ("كان2" / "مهضوم 1").
func normalizeSearchTerm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = arabicDiacRe.ReplaceAllString(s, "")
	s = trailingDigRe.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func splitLemmaCandidates(raw string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, "|") {
		norm := normalizeSearchTerm(part)
		if norm != "" && !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	return out
}

type extractedSpan struct {
	id    string
	class string
	inner string
}

// extractMatchingSpans finds balanced <span ...>...</span> blocks in O(N) time by lowercasing once.
func extractMatchingSpans(html string) (srcSpans []extractedSpan, trgBySuffix map[string]string) {
	trgBySuffix = make(map[string]string)
	lowHTML := strings.ToLower(html)
	locList := spanOpenTagRe.FindAllStringSubmatchIndex(html, -1)
	for _, loc := range locList {
		attrs := html[loc[2]:loc[3]]
		idM := attrIdRe.FindStringSubmatch(attrs)
		if len(idM) < 2 {
			continue
		}
		idVal := idM[1]
		isSrc := strings.HasPrefix(idVal, "src_")
		isTrg := strings.HasPrefix(idVal, "trg_")
		if !isSrc && !isTrg {
			continue
		}
		cls := ""
		if cm := attrClassRe.FindStringSubmatch(attrs); len(cm) >= 2 {
			cls = cm[1]
		}
		pos := loc[1]
		depth := 1
		endPos := -1
		for pos < len(lowHTML) && depth > 0 {
			nextOpen := strings.Index(lowHTML[pos:], "<span")
			nextClose := strings.Index(lowHTML[pos:], "</span>")
			if nextClose == -1 {
				break
			}
			if nextOpen != -1 && nextOpen < nextClose {
				depth++
				pos += nextOpen + 5
			} else {
				depth--
				if depth == 0 {
					endPos = pos + nextClose
					break
				}
				pos += nextClose + 7
			}
		}
		if endPos == -1 {
			continue
		}
		inner := html[loc[1]:endPos]
		if isSrc {
			srcSpans = append(srcSpans, extractedSpan{id: idVal, class: cls, inner: inner})
		} else if isTrg {
			trgBySuffix[strings.TrimPrefix(idVal, "trg_")] = cleanPlainText(inner)
		}
	}
	return srcSpans, trgBySuffix
}

func (l *BookLibrary) getOrBuildConcordanceIndex(book *BookSummary) (*BookConcordanceIndex, error) {
	l.mu.RLock()
	cached := l.concordanceCache[book.ID]
	l.mu.RUnlock()
	if cached != nil && cached.ModTime == book.ModTime {
		return cached, nil
	}

	manifest, err := l.LoadManifest(book)
	if err != nil {
		return nil, err
	}
	zr, err := l.openEpubReader(book)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	idx := &BookConcordanceIndex{
		ModTime: book.ModTime,
		ByLemma: make(map[string][]int),
	}

	for _, sp := range manifest.Spine {
		rawBytes, err := readZipFileBytes(zr.File, sp.Href)
		if err != nil {
			continue
		}
		srcSpans, trgMap := extractMatchingSpans(string(rawBytes))
		for _, sSpan := range srcSpans {
			plainSrc := cleanPlainText(sSpan.inner)
			suffix := strings.TrimPrefix(sSpan.id, "src_")
			sentIdx := len(idx.Sentences)
			idx.Sentences = append(idx.Sentences, indexedSentence{
				ChapterIndex: sp.Index,
				ChapterTitle: sp.Title,
				SrcText:      plainSrc,
				NormSrcText:  normalizeSearchTerm(plainSrc),
				TrgText:      trgMap[suffix],
			})
			seenInSent := make(map[string]bool)
			for _, lm := range wTagLemmaRe.FindAllStringSubmatch(sSpan.inner, -1) {
				for _, tokLemma := range splitLemmaCandidates(lm[1]) {
					if !seenInSent[tokLemma] {
						seenInSent[tokLemma] = true
						idx.ByLemma[tokLemma] = append(idx.ByLemma[tokLemma], sentIdx)
					}
				}
			}
		}
	}

	l.mu.Lock()
	l.concordanceCache[book.ID] = idx
	l.mu.Unlock()
	return idx, nil
}

// SearchConcordance uses the cached per-book inverted lemma index for sub-5ms lookups.
func (l *BookLibrary) SearchConcordance(book *BookSummary, word, lemma string, limit int) ([]ConcordanceHit, error) {
	if limit <= 0 {
		limit = 25
	}
	normWord := normalizeSearchTerm(word)
	lemmaCands := splitLemmaCandidates(lemma)
	if normWord == "" && len(lemmaCands) == 0 {
		return []ConcordanceHit{}, nil
	}

	idx, err := l.getOrBuildConcordanceIndex(book)
	if err != nil {
		return nil, err
	}

	hits := []ConcordanceHit{}
	seenSent := make(map[int]bool)

	// 1. O(1) lookup via inverted lemma index
	for _, want := range lemmaCands {
		for _, sentIdx := range idx.ByLemma[want] {
			if seenSent[sentIdx] {
				continue
			}
			seenSent[sentIdx] = true
			s := idx.Sentences[sentIdx]
			hits = append(hits, ConcordanceHit{
				ChapterIndex: s.ChapterIndex,
				ChapterTitle: s.ChapterTitle,
				SrcText:      s.SrcText,
				TrgText:      s.TrgText,
			})
			if len(hits) >= limit {
				return hits, nil
			}
		}
	}

	// 2. Fast fallback scan over normalized in-memory sentences if lemma had few/no hits
	if len(hits) < limit && normWord != "" {
		for sentIdx, s := range idx.Sentences {
			if seenSent[sentIdx] {
				continue
			}
			if strings.Contains(s.NormSrcText, normWord) {
				seenSent[sentIdx] = true
				hits = append(hits, ConcordanceHit{
					ChapterIndex: s.ChapterIndex,
					ChapterTitle: s.ChapterTitle,
					SrcText:      s.SrcText,
					TrgText:      s.TrgText,
				})
				if len(hits) >= limit {
					return hits, nil
				}
			}
		}
	}

	return hits, nil
}
