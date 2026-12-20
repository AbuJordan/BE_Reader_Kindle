import React, { useState, useEffect } from 'react';
import {
  lookupDictionary,
  requestAiExplain,
  fetchConcordance,
} from '../services/KindleBridge';

/**
 * Full E-Ink Word Analysis Pane (ported from bilingual-reader's WordAnalysisPanel):
 * - Tab 1: Dictionary & Parallel Examples (offline SQLite + edge dictionary)
 * - Tab 2: AI Analysis (OpenRouter via companion server TLS 1.3 proxy)
 * - Tab 3: In-Book Concordance (other occurrences of the word/lemma in this book)
 */
export default function WordAnalysisPane(props) {
  var target = props.target;
  if (!target) return null;

  var _tab = useState(props.initialTab || 'ai');
  var activeTab = _tab[0];
  var setActiveTab = _tab[1];

  var _dict = useState({ loading: false, data: null, error: '' });
  var dict = _dict[0];
  var setDict = _dict[1];

  var _ai = useState({ loading: false, text: '', error: '' });
  var ai = _ai[0];
  var setAi = _ai[1];

  var _conc = useState({ loading: false, hits: null, error: '' });
  var conc = _conc[0];
  var setConc = _conc[1];

  useEffect(function () {
    setActiveTab(props.initialTab || 'ai');
    setDict({ loading: false, data: null, error: '' });
    setAi({ loading: false, text: '', error: '' });
    setConc({ loading: false, hits: null, error: '' });
  }, [target.word, target.lemma, target.srcId, props.initialTab]);

  // Lazy-load the active tab's data
  useEffect(function () {
    if (!target) return;

    if (activeTab === 'dict' && !dict.data && !dict.loading && !dict.error) {
      setDict({ loading: true, data: null, error: '' });
      lookupDictionary(target.word, target.lemma, target.srcLang, target.trgLang)
        .then(function (res) {
          setDict({ loading: false, data: res || {}, error: '' });
        })
        .catch(function (err) {
          setDict({ loading: false, data: null, error: String(err) });
        });
    } else if (activeTab === 'ai' && !ai.text && !ai.loading && !ai.error) {
      setAi({ loading: true, text: '', error: '' });
      requestAiExplain({
        word: target.word,
        lemma: target.lemma,
        sentence: target.sentence,
        translation: target.translation,
        srcLang: target.srcLang,
        tgtLang: target.trgLang,
      })
        .then(function (res) {
          if (res && res.ok) {
            setAi({ loading: false, text: res.analysis || '', error: '' });
          } else {
            setAi({ loading: false, text: '', error: (res && res.error) || 'AI request failed' });
          }
        })
        .catch(function (err) {
          setAi({ loading: false, text: '', error: String(err) });
        });
    } else if (activeTab === 'concordance' && !conc.hits && !conc.loading && !conc.error) {
      setConc({ loading: true, hits: null, error: '' });
      fetchConcordance(target.bookId, target.word, target.lemma)
        .then(function (res) {
          setConc({ loading: false, hits: (res && res.hits) || [], error: '' });
        })
        .catch(function (err) {
          setConc({ loading: false, hits: [], error: String(err) });
        });
    }
  }, [activeTab, target]);

  var dictDef = '';
  if (dict.data) {
    dictDef = dict.data.definition ||
      (dict.data.translations && dict.data.translations.length ? dict.data.translations.join(', ') : '') ||
      dict.data.gloss ||
      'No dictionary entry found.';
  }

  return (
    <div className="be-modal-overlay" onClick={props.onClose}>
      <div
        className="be-modal-panel"
        onClick={function (e) { e.stopPropagation(); }}
      >
        <div className="be-modal-header">
          <span className="be-modal-title">
            {target.word}
            {target.lemma && target.lemma !== target.word ? ' (' + target.lemma + ')' : ''}
          </span>
          <button type="button" className="eink-btn-sm" onClick={props.onClose}>
            Close
          </button>
        </div>

        <div className="be-modal-scroll">
          <div style={{ marginBottom: '12px' }}>
            <button
              type="button"
              className={'eink-btn' + (activeTab === 'ai' ? ' active' : '')}
              onClick={function () { setActiveTab('ai'); }}
            >
              AI Analysis
            </button>
            <button
              type="button"
              className={'eink-btn' + (activeTab === 'dict' ? ' active' : '')}
              onClick={function () { setActiveTab('dict'); }}
            >
              Dictionary
            </button>
            <button
              type="button"
              className={'eink-btn' + (activeTab === 'concordance' ? ' active' : '')}
              onClick={function () { setActiveTab('concordance'); }}
            >
              Concordance
            </button>
            <button
              type="button"
              className={'eink-btn' + (props.isStarred ? ' primary' : '')}
              onClick={props.onToggleStar}
            >
              {props.isStarred ? 'Saved' : 'Save Word'}
            </button>
          </div>

          <div className="status-banner" style={{ fontWeight: 400 }}>
            <strong>Context:</strong> {target.sentence}
          </div>

          {activeTab === 'ai' && (
            <div className="card">
              <div className="card-title">AI Word &amp; Grammar Analysis (OpenRouter)</div>
              {ai.loading ? (
                <div>Analyzing word in context...</div>
              ) : ai.error ? (
                <div className="code-block">{ai.error}</div>
              ) : (
                <div style={{ whiteSpace: 'pre-wrap' }}>{ai.text}</div>
              )}
            </div>
          )}

          {activeTab === 'dict' && (
            <div className="card">
              <div className="card-title">
                Dictionary {dict.data && dict.data.source ? '(' + dict.data.source + ')' : ''}
              </div>
              {dict.loading ? (
                <div>Searching dictionary...</div>
              ) : dict.error ? (
                <div className="code-block">{dict.error}</div>
              ) : (
                <div>
                  <div style={{ marginBottom: '10px' }}><strong>{dictDef}</strong></div>
                  {dict.data && dict.data.examples && dict.data.examples.length > 0 && (
                    <div className="be-popup-examples">
                      {dict.data.examples.slice(0, 6).map(function (ex, idx) {
                        return (
                          <div key={idx} className="be-popup-ex-item">
                            <div><strong>{ex.source || ''}</strong></div>
                            <div>{ex.target || ''}</div>
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              )}
            </div>
          )}

          {activeTab === 'concordance' && (
            <div className="card">
              <div className="card-title">
                Occurrences in This Book ({conc.hits ? conc.hits.length : 0})
              </div>
              {conc.loading ? (
                <div>Scanning book chapters...</div>
              ) : conc.error ? (
                <div className="code-block">{conc.error}</div>
              ) : !conc.hits || conc.hits.length === 0 ? (
                <div>No other occurrences found in this book.</div>
              ) : (
                conc.hits.map(function (hit, idx) {
                  return (
                    <div key={idx} className="be-popup-ex-item" style={{ paddingBottom: '10px', borderBottom: '1px solid #888' }}>
                      <div className="book-row-meta" style={{ marginBottom: '4px' }}>
                        <strong>{hit.chapterTitle}</strong>
                        <button
                          type="button"
                          className="eink-btn-sm"
                          style={{ float: 'right' }}
                          onClick={function () {
                            props.onJumpToChapter(hit.chapterIndex);
                            props.onClose();
                          }}
                        >
                          Jump
                        </button>
                      </div>
                      <div>{hit.srcText}</div>
                      {hit.trgText && <div className="be-word-trans">{hit.trgText}</div>}
                    </div>
                  );
                })
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
