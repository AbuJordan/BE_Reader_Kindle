import React from 'react';
import { getLangName } from '../reader/languageUtils';

function formatBytes(bytes) {
  if (!bytes) return '0 B';
  if (bytes < 1024 * 1024) return Math.round(bytes / 1024) + ' KB';
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
}

export default function Library(props) {
  var books = props.books || [];
  var progressMap = props.progressMap || {};
  var booksDir = props.booksDir || '/mnt/us/documents/BilingualEditions';
  var loading = Boolean(props.loading);
  var error = props.error || '';

  return (
    <div>
      <div className="status-banner">
        Books folder: {booksDir}
      </div>

      <div style={{ marginBottom: '12px' }}>
        <button type="button" className="eink-btn" onClick={props.onRefresh} disabled={loading}>
          {loading ? 'Scanning...' : 'Refresh Books'}
        </button>
      </div>

      {error && <div className="code-block">{error}</div>}

      {!loading && books.length === 0 && (
        <div className="card">
          <div className="card-title">No Books Found Yet</div>
          <p style={{ margin: '0 0 8px 0' }}>
            Drop any <code>.be</code> bilingual bundle or DRM-free <code>.epub</code> into:
          </p>
          <div className="code-block">{booksDir}</div>
          <p style={{ margin: '10px 0 0 0' }}>
            Then tap <strong>Refresh Books</strong> above.
          </p>
        </div>
      )}

      {books.map(function (book) {
        var prog = progressMap[book.id];
        var progText = '';
        if (prog && typeof prog.chapterIndex === 'number') {
          progText = 'Ch ' + (prog.chapterIndex + 1) + ', p.' + ((prog.page || 0) + 1);
        }

        return (
          <div
            key={book.id}
            className="book-row"
            onClick={function () { props.onOpenBook(book); }}
          >
            <table className="be-book-card-table">
              <tbody>
                <tr>
                  {book.hasCover && (
                    <td className="be-book-cover-cell">
                      <img
                        src={'/api/books/' + encodeURIComponent(book.id) + '/cover'}
                        alt=""
                        className="be-book-cover-img"
                      />
                    </td>
                  )}
                  <td style={{ verticalAlign: 'top' }}>
                    <div className="book-row-title">{book.title}</div>
                    <div className="book-row-meta">
                      {book.author ? book.author + ' · ' : ''}
                      {formatBytes(book.sizeBytes)}
                      {book.chapterCount ? ' · ' + book.chapterCount + ' sections' : ''}
                      {progText ? ' · Resume: ' + progText : ''}
                    </div>
                    <div className="be-badge-strip">
                      <span className="badge">{book.format}</span>
                      {book.language && <span className="badge">{getLangName(book.language)}</span>}
                      {book.translationType === 'machine' && <span className="badge">AI</span>}
                      {book.hasWordMappings && <span className="badge">Word DB</span>}
                      {book.hasAudiobook && <span className="badge">Audiobook</span>}
                      {book.hasTtsCache && <span className="badge">TTS</span>}
                    </div>
                    <button
                      type="button"
                      className="eink-btn primary"
                      onClick={function (e) {
                        e.stopPropagation();
                        props.onOpenBook(book);
                      }}
                    >
                      {progText ? 'Continue Reading' : 'Read Book'}
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        );
      })}
    </div>
  );
}
