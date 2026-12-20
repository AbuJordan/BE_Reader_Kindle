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
	ChapterCount    int      `json:"chapterCount"`
	HasWordMappings bool     `json:"hasWordMappings"`
	SplitMappings   bool     `json:"splitMappings"`
	HasAudiobook    bool     `json:"hasAudiobook"`
	HasTtsCache     bool     `json:"hasTtsCache"`
	CoverHref       string   `json:"coverHref,omitempty"`
	MappingFiles    []string `json:"-"`
	EpubInnerPath   string   `json:"-"`
}

type SpineItem struct {
	Index int    `json:"index"`
	ID    string `json:"id"`
	Href  string `json:"href"`
	Title string `json:"title"`
}

type BookManifest struct {
	BookSummary
	OpfDir string      `json:"opfDir"`
	Spine  []SpineItem `json:"spine"`
}

type BookLibrary struct {
	booksDir string
	tmpDir   string
	mu       sync.RWMutex
	books    map[string]*BookSummary
	order    []string
}

func NewBookLibrary(booksDir, tmpDir string) *BookLibrary {
	return &BookLibrary{
		booksDir: booksDir,
		tmpDir:   tmpDir,
		books:    make(map[string]*BookSummary),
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
			// Still list unreadable files gracefully with filename as title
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

// openEpubReader returns a *zip.Reader for the EPUB (either directly or extracted from inside a .be bundle)
// plus a cleanup closer. For .be bundles, the inner .epub is cached in tmpDir so chapters stream with minimal RAM.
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
		// Inspect inner EPUB metadata by reading its central directory in memory only if small (< 20MB)
		// or skip heavy reads during directory listing — wait: .epub inside .be is typically stored or deflated.
		// To stay under strict 512MB Kindle RAM, read OPF metadata only if inner epub <= 12MB, otherwise defer to manifest open.
		if s.EpubInnerPath != "" {
			for _, f := range zr.File {
				if f.Name == s.EpubInnerPath && f.UncompressedSize64 <= 12*1024*1024 {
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
		Itemrefs []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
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

func parseOpfFromZip(files []*zip.File) (opfPackage, string, error) {
	var pkg opfPackage
	contBytes, err := readZipFileBytes(files, "META-INF/container.xml")
	if err != nil {
		return pkg, "", err
	}
	var cont containerXML
	if err := xml.Unmarshal(contBytes, &cont); err != nil || len(cont.Rootfiles) == 0 {
		return pkg, "", fmt.Errorf("invalid container.xml")
	}
	opfPath := cont.Rootfiles[0].FullPath
	opfBytes, err := readZipFileBytes(files, opfPath)
	if err != nil {
		return pkg, "", err
	}
	if err := xml.Unmarshal(opfBytes, &pkg); err != nil {
		return pkg, "", err
	}
	opfDir := path.Dir(opfPath)
	if opfDir == "." {
		opfDir = ""
	}
	return pkg, opfDir, nil
}

func fillOpfSummary(files []*zip.File, s *BookSummary) {
	pkg, opfDir, err := parseOpfFromZip(files)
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
	s.ChapterCount = len(pkg.Spine.Itemrefs)
	for _, item := range pkg.Manifest.Items {
		if strings.Contains(item.Properties, "cover-image") || strings.Contains(strings.ToLower(item.ID), "cover") && strings.HasPrefix(item.MediaType, "image/") {
			if opfDir != "" {
				s.CoverHref = path.Join(opfDir, item.Href)
			} else {
				s.CoverHref = item.Href
			}
			break
		}
	}
}

func (l *BookLibrary) LoadManifest(book *BookSummary) (*BookManifest, error) {
	zr, err := l.openEpubReader(book)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	pkg, opfDir, err := parseOpfFromZip(zr.File)
	if err != nil {
		return nil, err
	}

	itemByID := make(map[string]string, len(pkg.Manifest.Items))
	for _, it := range pkg.Manifest.Items {
		href := it.Href
		if opfDir != "" {
			href = path.Join(opfDir, href)
		}
		itemByID[it.ID] = href
	}

	spine := make([]SpineItem, 0, len(pkg.Spine.Itemrefs))
	for idx, ref := range pkg.Spine.Itemrefs {
		href := itemByID[ref.IDRef]
		if href == "" {
			continue
		}
		spine = append(spine, SpineItem{
			Index: idx,
			ID:    ref.IDRef,
			Href:  href,
			Title: fmt.Sprintf("Chapter %d", idx+1),
		})
	}

	summaryCopy := *book
	fillOpfSummary(zr.File, &summaryCopy)
	return &BookManifest{
		BookSummary: summaryCopy,
		OpfDir:      opfDir,
		Spine:       spine,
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

// ReadBundleFile extracts a companion file (like audiobook/sync.json or audiobook/track_000.m4a)
// into tmpDir on demand and returns the file path so http.ServeFile can support HTTP 206 Byte-Ranges with zero RAM bloat.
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
