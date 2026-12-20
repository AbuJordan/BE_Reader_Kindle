import React, { useState, useEffect } from 'react';
import {
  lookupDictionary,
  lookupDictionaryExamples,
  requestAiExplain,
  requestAiForms,
  requestAiFollowUp,
  fetchConcordance,
} from '../services/KindleBridge';

/**
 * Full 5-Tab E-Ink Word Analysis Pane (ported from bilingual-reader's WordAnalysisPanel):
 * - AI: Contextual word & grammar analysis + multi-turn Follow-Up Questions (OpenRouter)
 * - Examples: Parallel example sentences from edge dictionary (Tatoeba / GTX)
 * - Forms: Word forms, conjugations, declensions & root breakdown
 * - Dict: Offline SQLite + online dictionary glosses
 * - Concordance: Other occurrences of the word/lemma in the current book with chapter jump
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

  var _exState = useState({ loading: false, list: null, error: '' });
  var exState = _exState[0];
  var setExState = _exState[1];

  var _ai = useState({ loading: false, text: '', error: '' });
  var ai = _ai[0];
  var setAi = _ai[1];

  var _followUps = useState([]);
  var followUps = _followUps[0];
  var setFollowUps = _followUps[1];

  var _qInput = useState('');
  var questionInput = _qInput[0];
  var setQuestionInput = _qInput[1];

  var _qSending = useState(false);
  var isAskingFollowUp = _qSending[0];
  var setIsAskingFollowUp = _qSending[1];

  var _forms = useState({ loading: false, text: '', error: '' });
  var forms = _forms[0];
  var setForms = _forms[1];

  var _conc = useState({ loading: false, hits: null, error: '' });
  var conc = _conc[0];
  var setConc = _conc[1];

  useEffect(function () {
    setActiveTab(props.initialTab || 'ai');
    setDict({ loading: false, data: null, error: '' });
    setExState({ loading: false, list: null, error: '' });
    setAi({ loading: false, text: '', error: '' });
    setFollowUps([]);
    setQuestionInput('');
    setIsAskingFollowUp(false);
    setForms({ loading: false, text: '', error: '' });
    setConc({ loading: false, hits: null, error: '' });
  }, [target.word, target.lemma, target.srcId, props.initialTab]);

  // Re-run dict lookup immediately if user downloads/switches an offline dictionary
  useEffect(function () {
    setDict({ loading: false, data: null, error: '' });
  }, [props.dictVersion]);

  // Lazy-load data for the selected tab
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
    } else if (activeTab === 'examples' && !exState.list && !exState.loading && !exState.error) {
      setExState({ loading: true, list: null, error: '' });
      lookupDictionaryExamples(target.word, target.lemma, target.srcLang, target.trgLang)
        .then(function (res) {
          var arr = (res && Array.isArray(res.examples)) ? res.examples : [];
          setExState({ loading: false, list: arr, error: '' });
        })
        .catch(function (err) {
          setExState({ loading: false, list: [], error: String(err) });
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
    } else if (activeTab === 'forms' && !forms.text && !forms.loading && !forms.error) {
      setForms({ loading: true, text: '', error: '' });
      requestAiForms({
        word: target.word,
        lemma: target.lemma,
        sentence: target.sentence,
        srcLang: target.srcLang,
        tgtLang: target.trgLang,
      })
        .then(function (res) {
          if (res && res.ok) {
            setForms({ loading: false, text: res.forms || '', error: '' });
          } else {
            setForms({ loading: false, text: '', error: (res && res.error) || 'Forms lookup failed' });
          }
        })
        .catch(function (err) {
          setForms({ loading: false, text: '', error: String(err) });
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

  function submitFollowUp(customPrompt) {
    var q = String(customPrompt !== undefined ? customPrompt : questionInput).trim();
    if (!q || isAskingFollowUp) return;

    var turnId = Date.now();
    var prevHistory = followUps.filter(function (f) { return !f.loading && f.answer; });
    setFollowUps(function (prev) {
      return prev.concat([{ id: turnId, question: q, answer: '', loading: true, error: '' }]);
    });
    if (customPrompt === undefined) {
      setQuestionInput('');
    }
    setIsAskingFollowUp(true);

    requestAiFollowUp({
      word: target.word,
      lemma: target.lemma,
      sentence: target.sentence,
      translation: target.translation,
      srcLang: target.srcLang,
      tgtLang: target.trgLang,
      initialAnalysis: ai.text || '',
      history: prevHistory,
      question: q,
    })
      .then(function (res) {
        setIsAskingFollowUp(false);
        setFollowUps(function (prev) {
          return prev.map(function (item) {
            if (item.id !== turnId) return item;
            if (res && res.ok) {
              return { id: item.id, question: item.question, answer: res.answer || '', loading: false, error: '' };
            }
            return { id: item.id, question: item.question, answer: '', loading: false, error: (res && res.error) || 'AI error' };
          });
        });
      })
      .catch(function (err) {
        setIsAskingFollowUp(false);
        setFollowUps(function (prev) {
          return prev.map(function (item) {
            if (item.id !== turnId) return item;
            return { id: item.id, question: item.question, answer: '', loading: false, error: String(err) };
          });
        });
      });
  }

  var dictDef = '';
  var examplesList = [];
  if (dict.data) {
    dictDef = dict.data.definition ||
      (dict.data.translations && dict.data.translations.length ? dict.data.translations.join(', ') : '') ||
      dict.data.gloss ||
      'No dictionary entry found.';
    if (Array.isArray(dict.data.examples)) {
      examplesList = dict.data.examples;
    }
  }

  var tabs = [
    { id: 'ai', label: 'AI' },
    { id: 'examples', label: 'Examples' },
    { id: 'forms', label: 'Forms' },
    { id: 'dict', label: 'Dict' },
    { id: 'concordance', label: 'Concordance' },
  ];

  function renderAiErrorBlock(errMsg) {
    var msg = String(errMsg || '');
    var isAuth = msg.indexOf('AUTH_REQUIRED') !== -1;
    var isExhausted = msg.indexOf('AI_CREDIT_EXHAUSTED') !== -1;
    if (!isAuth && !isExhausted) {
      return <div className="code-block">{msg}</div>;
    }
    return (
      <div>
        <div style={{ fontWeight: 'bold', marginBottom: '6px' }}>
          {isExhausted ? 'AI Credit Balance Exhausted ($0.00)' : 'Sign In Required for AI Analysis'}
        </div>
        <div style={{ marginBottom: '10px', lineHeight: 1.45 }}>
          {isExhausted
            ? 'Top up your Bilingual Edition AI credits on your phone, or paste your own OpenRouter API key.'
            : 'Sign in with your phone (QR code) to use your Bilingual Edition AI credits, or paste your own OpenRouter API key in Settings.'}
        </div>
        {props.onOpenAccount && (
          <div>
            <button
              type="button"
              className="eink-btn primary"
              style={{ marginRight: '8px', marginBottom: '6px' }}
              onClick={function () { props.onOpenAccount('qr'); }}
            >
              {isExhausted ? 'Account / Top-Up QR' : 'Sign In via Phone QR'}
            </button>
            <button
              type="button"
              className="eink-btn"
              style={{ marginBottom: '6px' }}
              onClick={function () { props.onOpenAccount('byok'); }}
            >
              Paste OpenRouter Key
            </button>
          </div>
        )}
      </div>
    );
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
          <div style={{ marginBottom: '10px' }}>
            {tabs.map(function (t) {
              return (
                <button
                  key={t.id}
                  type="button"
                  className={'eink-btn' + (activeTab === t.id ? ' active' : '')}
                  onClick={function () { setActiveTab(t.id); }}
                >
                  {t.label}
                </button>
              );
            })}
            <button
              type="button"
              className={'eink-btn' + (props.isStarred ? ' primary' : '')}
              onClick={props.onToggleStar}
            >
              {props.isStarred ? 'Saved' : 'Save'}
            </button>
          </div>

          <div className="status-banner" style={{ fontWeight: 400 }}>
            <strong>Context:</strong> {target.sentence}
          </div>

          {activeTab === 'ai' && (
            <div>
              <div className="card">
                <div className="card-title">AI Word &amp; Grammar Analysis</div>
                {ai.loading ? (
                  <div>Analyzing word in context...</div>
                ) : ai.error ? (
                  renderAiErrorBlock(ai.error)
                ) : (
                  <div style={{ whiteSpace: 'pre-wrap' }}>{ai.text}</div>
                )}
              </div>

              {/* Multi-turn AI Follow-Up Thread */}
              {followUps.map(function (turn) {
                return (
                  <div key={turn.id} className="card">
                    <div className="be-followup-q">Q: {turn.question}</div>
                    {turn.loading ? (
                      <div>Thinking...</div>
                    ) : turn.error ? (
                      renderAiErrorBlock(turn.error)
                    ) : (
                      <div className="be-followup-a" style={{ whiteSpace: 'pre-wrap' }}>{turn.answer}</div>
                    )}
                  </div>
                );
              })}

              {/* Follow-Up Question Form + Quick Prompts */}
              <div className="card">
                <div className="card-title">Ask a Follow-Up Question</div>
                <div style={{ marginBottom: '10px' }}>
                  <button
                    type="button"
                    className="eink-btn-sm"
                    style={{ marginLeft: 0, marginRight: '8px', marginBottom: '8px' }}
                    disabled={isAskingFollowUp}
                    onClick={function () { submitFollowUp('Give 2 more example sentences using this word.'); }}
                  >
                    More Examples
                  </button>
                  <button
                    type="button"
                    className="eink-btn-sm"
                    style={{ marginLeft: 0, marginRight: '8px', marginBottom: '8px' }}
                    disabled={isAskingFollowUp}
                    onClick={function () { submitFollowUp('Explain the exact grammar, root, and any prefixes/suffixes on this word.'); }}
                  >
                    Grammar &amp; Root
                  </button>
                  <button
                    type="button"
                    className="eink-btn-sm"
                    style={{ marginLeft: 0, marginBottom: '8px' }}
                    disabled={isAskingFollowUp}
                    onClick={function () { submitFollowUp('What are common synonyms or nuances of this word?'); }}
                  >
                    Nuance
                  </button>
                </div>
                <table className="be-followup-form-table">
                  <tbody>
                    <tr>
                      <td>
                        <input
                          type="text"
                          className="be-eink-input"
                          placeholder="Type a follow-up question..."
                          value={questionInput}
                          onInput={function (e) { setQuestionInput(e.target.value); }}
                          onChange={function (e) { setQuestionInput(e.target.value); }}
                          onKeyDown={function (e) {
                            if (e.key === 'Enter' || e.keyCode === 13) {
                              e.preventDefault();
                              submitFollowUp();
                            }
                          }}
                        />
                      </td>
                      <td style={{ width: '1%', whiteSpace: 'nowrap', paddingLeft: '10px' }}>
                        <button
                          type="button"
                          className="eink-btn primary"
                          style={{ margin: 0 }}
                          disabled={isAskingFollowUp || !String(questionInput).trim()}
                          onClick={function () { submitFollowUp(); }}
                        >
                          {isAskingFollowUp ? '...' : 'Ask'}
                        </button>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {activeTab === 'examples' && (
            <div className="card">
              <div className="card-title">
                Example Sentences ({exState.list ? exState.list.length : 0})
              </div>
              {exState.loading ? (
                <div>Fetching example sentences...</div>
              ) : exState.error ? (
                <div className="code-block">{exState.error}</div>
              ) : !exState.list || exState.list.length === 0 ? (
                <div>
                  <p style={{ marginTop: 0 }}>No corpus example sentences found for this form.</p>
                  <button
                    type="button"
                    className="eink-btn"
                    onClick={function () {
                      setActiveTab('ai');
                      submitFollowUp('Give 3 natural example sentences using "' + target.word + '" with ' + (target.trgLang || 'English') + ' translations.');
                    }}
                  >
                    Generate Examples with AI
                  </button>
                </div>
              ) : (
                exState.list.slice(0, 12).map(function (ex, idx) {
                  return (
                    <div key={idx} className="be-example-row">
                      <div
                        className="be-example-src"
                        dangerouslySetInnerHTML={{ __html: ex.source || '' }}
                      />
                      <div
                        className="be-example-trg"
                        dangerouslySetInnerHTML={{ __html: ex.target || '' }}
                      />
                    </div>
                  );
                })
              )}
            </div>
          )}

          {activeTab === 'forms' && (
            <div className="card">
              <div className="card-title">Word Forms &amp; Inflections</div>
              {forms.loading ? (
                <div>Loading grammatical forms &amp; conjugations...</div>
              ) : forms.error ? (
                renderAiErrorBlock(forms.error)
              ) : (
                <div style={{ whiteSpace: 'pre-wrap' }}>{forms.text}</div>
              )}
            </div>
          )}

          {activeTab === 'dict' && (
            <div className="card">
              <div className="card-title">
                {dict.data && dict.data.source === 'offline-pack' && dict.data.dictName
                  ? 'Offline: ' + dict.data.dictName
                  : ('Dictionary' + (dict.data && dict.data.source ? ' (' + dict.data.source + ')' : ''))}
              </div>
              {dict.loading ? (
                <div>Searching dictionary...</div>
              ) : dict.error ? (
                <div className="code-block">{dict.error}</div>
              ) : dict.data && dict.data.source === 'offline-pack' && Array.isArray(dict.data.senses) && dict.data.senses.length > 0 ? (
                <div>
                  <div style={{ marginBottom: '10px', fontSize: '1.08em' }}>
                    <strong>{dict.data.headword || target.word}</strong>
                    {dict.data.ipa ? '  ' + dict.data.ipa : ''}
                  </div>
                  {dict.data.senses.map(function (s, idx) {
                    return (
                      <div key={idx} className="be-example-row">
                        {s.pos && <span className="badge" style={{ marginRight: '8px' }}>{s.pos}</span>}
                        <span>{Array.isArray(s.glosses) ? s.glosses.join('; ') : ''}</span>
                      </div>
                    );
                  })}
                </div>
              ) : (
                <div>
                  <div style={{ marginBottom: '10px' }}><strong>{dictDef}</strong></div>
                  {dict.data && Array.isArray(dict.data.translations) && dict.data.translations.length > 0 && (
                    <div style={{ marginTop: '8px' }}>
                      {dict.data.translations.map(function (tr, i) {
                        return <span key={i} className="badge">{tr}</span>;
                      })}
                    </div>
                  )}
                </div>
              )}

              {props.onOpenDictionaries && (
                <div style={{ marginTop: '14px', paddingTop: '10px', borderTop: '1px solid #999999' }}>
                  <button
                    type="button"
                    className="eink-btn"
                    onClick={function () {
                      props.onOpenDictionaries(target.srcLang, target.trgLang);
                    }}
                  >
                    {dict.data && dict.data.hasOfflineForPair
                      ? 'Switch / Manage Offline Dictionaries'
                      : 'Download Offline Dictionary'}
                  </button>
                </div>
              )}
            </div>
          )}

          {activeTab === 'concordance' && (
            <div className="card">
              <div className="card-title">
                In-Book Concordance ({conc.hits ? conc.hits.length : 0})
              </div>
              {conc.loading ? (
                <div>Scanning all chapters of this book...</div>
              ) : conc.error ? (
                <div className="code-block">{conc.error}</div>
              ) : !conc.hits || conc.hits.length === 0 ? (
                <div>No matching occurrences found in this book.</div>
              ) : (
                conc.hits.map(function (hit, idx) {
                  return (
                    <div key={idx} className="be-example-row">
                      <div className="book-row-meta" style={{ marginBottom: '4px', overflow: 'hidden' }}>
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
                      <div className="be-example-src">{hit.srcText}</div>
                      {hit.trgText && <div className="be-example-trg">{hit.trgText}</div>}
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
