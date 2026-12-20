import React, { useState, useEffect } from 'react';
import ProbeView from './components/ProbeView';
import {
  configureKindleChrome,
  exitKindleApp,
  isKindleMesquite,
  fetchHealth,
  fetchBooks,
  fetchBookManifest,
  fetchChapterHtml,
  queryWordAlign,
} from './services/KindleBridge';

function getInitialMode() {
  try {
    if (typeof location !== 'undefined' && location.search && location.search.indexOf('probe=1') !== -1) {
      return 'probe';
    }
  } catch (_) {}
  return 'library';
}

function formatBytes(bytes) {
  if (!bytes) return '0 B';
  if (bytes < 1024 * 1024) return Math.round(bytes / 1024) + ' KB';
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
}

export default function App() {
  var _mode = useState(getInitialMode);
  var mode = _mode[0];
  var setMode = _mode[1];

  var _books = useState([]);
  var books = _books[0];
  var setBooks = _books[1];

  var _booksDir = useState('');
  var booksDir = _booksDir[0];
  var setBooksDir = _booksDir[1];

  var _loading = useState(false);
  var loading = _loading[0];
  var setLoading = _loading[1];

  var _error = useState('');
  var error = _error[0];
  var setError = _error[1];

  var _activeBook = useState(null);
  var activeBook = _activeBook[0];
  var setActiveBook = _activeBook[1];

  var _chapterHtml = useState('');
  var chapterHtml = _chapterHtml[0];
  var setChapterHtml = _chapterHtml[1];

  var _popup = useState(null);
  var popup = _popup[0];
  var setPopup = _popup[1];

  function loadLibrary() {
    setLoading(true);
    setError('');
    fetchBooks()
      .then(function (res) {
        setBooks((res && res.books) || []);
        setBooksDir((res && res.booksDir) || '');
        setLoading(false);
      })
      .catch(function (err) {
        setError(String(err));
        setLoading(false);
      });
  }

  useEffect(function () {
    fetchHealth()
      .then(function (h) {
        if (h && h.initialMode === 'probe') {
          setMode('probe');
        }
      })
      .catch(function () {});
  }, []);

  useEffect(function () {
    configureKindleChrome(mode === 'probe' ? 'Capability Probe' : 'Library');
    if (mode === 'library') {
      loadLibrary();
    }
  }, [mode]);

  function openBookPreview(book) {
    setLoading(true);
    setError('');
    setPopup(null);
    fetchBookManifest(book.id)
      .then(function (manifest) {
        setActiveBook(manifest);
        return fetchChapterHtml(book.id, 0);
      })
      .then(function (html) {
        setChapterHtml(html || '');
        setLoading(false);
      })
      .catch(function (err) {
        setError(String(err));
        setLoading(false);
      });
  }

  function handlePreviewClick(e) {
    var target = e.target;
    if (!target || !activeBook) return;

    // Walk up to find <w> or span.src
    var wordEl = null;
    var srcEl = null;
    var cur = target;
    while (cur && cur !== e.currentTarget) {
      var tag = cur.tagName ? cur.tagName.toLowerCase() : '';
      if (!wordEl && tag === 'w') {
        wordEl = cur;
      }
      if (!srcEl && cur.className && String(cur.className).indexOf('src') !== -1 && cur.id && cur.id.indexOf('src_') === 0) {
        srcEl = cur;
        break;
      }
      cur = cur.parentNode;
    }

    if (!srcEl) return;
    var trgId = 'trg_' + srcEl.id.slice(4);
    var trgEl = document.getElementById(trgId);
    var transText = trgEl ? (trgEl.textContent || '') : '(No inline translation found)';
    var wordId = wordEl ? wordEl.id : '';
    var wordText = wordEl ? (wordEl.textContent || '') : '';

    setPopup({
      source: srcEl.textContent || '',
      translation: transText,
      wordText: wordText,
      wordId: wordId,
      alignedIds: [],
    });

    if (wordId) {
      queryWordAlign(activeBook.id, wordId)
        .then(function (res) {
          setPopup(function (prev) {
            if (!prev || prev.wordId !== wordId) return prev;
            return {
              source: prev.source,
              translation: prev.translation,
              wordText: prev.wordText,
              wordId: prev.wordId,
              alignedIds: (res && res.matches) || [],
            };
          });
        })
        .catch(function () {});
    }
  }

  return (
    <div className="app-shell">
      <div className="top-bar">
        <div className="top-bar-title">
          Bilingual Edition Reader — Kindle v{typeof __APP_VERSION__ !== 'undefined' ? __APP_VERSION__ : '0.1.0'}
        </div>
        <div className="top-bar-nav">
          <button
            type="button"
            className={'eink-btn' + (mode === 'library' ? ' active' : '')}
            onClick={function () {
              setActiveBook(null);
              setMode('library');
            }}
          >
            Library
          </button>
          <button
            type="button"
            className={'eink-btn' + (mode === 'probe' ? ' active' : '')}
            onClick={function () { setMode('probe'); }}
          >
            Capability Probe
          </button>
          {isKindleMesquite() && (
            <button type="button" className="eink-btn" onClick={exitKindleApp}>
              Exit to Kindle
            </button>
          )}
        </div>
      </div>

      <div className="main-content">
        {mode === 'probe' ? (
          <ProbeView />
        ) : activeBook ? (
          <div>
            <button
              type="button"
              className="eink-btn"
              onClick={function () {
                setActiveBook(null);
                setChapterHtml('');
                setPopup(null);
              }}
            >
              Back to Library
            </button>
            <div className="status-banner">
              {activeBook.title} — Chapter 1 of {activeBook.spine ? activeBook.spine.length : 0} (Phase 1 Stream Preview)
            </div>
            {popup && (
              <div className="card">
                <div className="card-title">
                  Translation Popup {popup.wordText ? '— "' + popup.wordText + '"' : ''}
                </div>
                <div>{popup.translation}</div>
                {popup.alignedIds && popup.alignedIds.length > 0 && (
                  <div className="code-block">Aligned target tokens: {popup.alignedIds.join(', ')}</div>
                )}
              </div>
            )}
            <div
              className="chapter-preview"
              onClick={handlePreviewClick}
              dangerouslySetInnerHTML={{ __html: chapterHtml }}
            />
          </div>
        ) : (
          <div>
            <div className="status-banner">
              Books folder: {booksDir || '(connecting...)'}
            </div>
            <button type="button" className="eink-btn" onClick={loadLibrary} disabled={loading}>
              {loading ? 'Scanning...' : 'Refresh Books'}
            </button>
            {error && <div className="code-block">{error}</div>}
            {!loading && books.length === 0 && (
              <div className="card">
                <div className="card-title">No Books Found Yet</div>
                <p>
                  Copy any <code>.be</code> or <code>.epub</code> book into{' '}
                  <code>{booksDir || '/mnt/us/documents/BilingualEditions'}</code> over USB, then tap{' '}
                  <strong>Refresh Books</strong>.
                </p>
              </div>
            )}
            {books.map(function (book) {
              return (
                <div key={book.id} className="book-row">
                  <div className="book-row-title">{book.title}</div>
                  <div className="book-row-meta">
                    {book.author ? book.author + ' — ' : ''}
                    {formatBytes(book.sizeBytes)}
                  </div>
                  <div style={{ marginBottom: '10px' }}>
                    <span className="badge">{book.format}</span>
                    {book.language && <span className="badge">{book.language}</span>}
                    {book.hasWordMappings && <span className="badge">Word DB</span>}
                    {book.hasAudiobook && <span className="badge">Audiobook</span>}
                    {book.hasTtsCache && <span className="badge">TTS Cache</span>}
                  </div>
                  <button
                    type="button"
                    className="eink-btn primary"
                    onClick={function () { openBookPreview(book); }}
                  >
                    Open Preview
                  </button>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
