import React, { useState, useEffect } from 'react';
import {
  fetchDictCatalog,
  downloadOfflineDict,
  setActiveOfflineDict,
  removeOfflineDict,
} from '../services/KindleBridge';
import { getLangName } from '../reader/languageUtils';

function normLang(code) {
  var c = String(code || '').toLowerCase().trim().split(/[-_]/)[0];
  if (c === 'ara') return 'ar';
  if (c === 'eng') return 'en';
  if (c === 'deu' || c === 'ger') return 'de';
  if (c === 'fra' || c === 'fre') return 'fr';
  if (c === 'spa') return 'es';
  if (c === 'cmn' || c === 'zho') return 'zh';
  if (c === 'heb' || c === 'iw') return 'he';
  if (c === 'ita') return 'it';
  if (c === 'por') return 'pt';
  if (c === 'rus') return 'ru';
  if (c === 'jpn') return 'ja';
  if (c === 'tur') return 'tr';
  return c || '';
}

function fmtSize(bytes) {
  var n = Number(bytes) || 0;
  if (n < 1024) return n + ' B';
  if (n < 1024 * 1024) return Math.round(n / 1024) + ' KB';
  return (n / (1024 * 1024)).toFixed(1) + ' MB';
}

export default function DictionaryManagerModal(props) {
  var isOpen = Boolean(props.isOpen);
  var srcLang = normLang(props.srcLang || '');
  var tgtLang = normLang(props.tgtLang || 'en');
  var pairKey = srcLang && tgtLang && srcLang !== tgtLang ? (srcLang + '-' + tgtLang) : '';
  var onClose = props.onClose;
  var onDictChanged = props.onDictChanged;

  var _loading = useState(false);
  var loading = _loading[0];
  var setLoading = _loading[1];

  var _packs = useState([]);
  var packs = _packs[0];
  var setPacks = _packs[1];

  var _installed = useState([]);
  var installed = _installed[0];
  var setInstalled = _installed[1];

  var _activeByPair = useState({});
  var activeByPair = _activeByPair[0];
  var setActiveByPair = _activeByPair[1];

  var _showAll = useState(!pairKey);
  var showAll = _showAll[0];
  var setShowAll = _showAll[1];

  var _filterText = useState('');
  var filterText = _filterText[0];
  var setFilterText = _filterText[1];

  var _busyId = useState('');
  var busyId = _busyId[0];
  var setBusyId = _busyId[1];

  var _notice = useState('');
  var notice = _notice[0];
  var setNotice = _notice[1];

  var _error = useState('');
  var error = _error[0];
  var setError = _error[1];

  function loadCatalog(forceRefresh) {
    setLoading(true);
    setError('');
    fetchDictCatalog(Boolean(forceRefresh))
      .then(function (res) {
        setLoading(false);
        if (!res || !res.ok) {
          setError((res && res.error) || 'Could not load offline dictionary catalog.');
          return;
        }
        setPacks(res.packs || []);
        setInstalled(res.installed || []);
        setActiveByPair(res.activeByPair || {});
      })
      .catch(function (err) {
        setLoading(false);
        setError(String(err.message || err) + ' (Make sure Kindle Wi-Fi is on to browse downloadable packs.)');
      });
  }

  useEffect(function () {
    if (!isOpen) return;
    setShowAll(!pairKey);
    setFilterText('');
    setNotice('');
    setError('');
    loadCatalog(false);
  }, [isOpen, pairKey]);

  if (!isOpen) return null;

  var installedMap = {};
  for (var i = 0; i < installed.length; i++) {
    installedMap[installed[i].id] = installed[i];
  }

  var qLower = String(filterText || '').toLowerCase().trim();
  var filteredPacks = [];
  for (var j = 0; j < packs.length; j++) {
    var pk = packs[j];
    if (!showAll && pairKey && pk.pairKey !== pairKey) continue;
    if (qLower) {
      var hay = (String(pk.name || '') + ' ' + String(pk.pairKey || '') + ' ' + String(pk.source || '')).toLowerCase();
      if (hay.indexOf(qLower) === -1) continue;
    }
    filteredPacks.push(pk);
  }

  function handleDownload(pack) {
    if (busyId) return;
    setBusyId(pack.id);
    setError('');
    setNotice('Downloading ' + pack.name + ' (' + fmtSize(pack.sizeBytes) + ')...');
    downloadOfflineDict(pack)
      .then(function (res) {
        setBusyId('');
        if (!res || !res.ok) {
          setError((res && res.error) || 'Download failed.');
          setNotice('');
          return;
        }
        setInstalled(res.installed || []);
        setActiveByPair(res.activeByPair || {});
        setNotice('Installed & activated: ' + pack.name);
        if (onDictChanged) onDictChanged();
      })
      .catch(function (err) {
        setBusyId('');
        setNotice('');
        setError(String(err.message || err));
      });
  }

  function handleSetActive(d) {
    if (busyId) return;
    setBusyId(d.id);
    setError('');
    setActiveOfflineDict(d.id, d.src, d.tgt)
      .then(function (res) {
        setBusyId('');
        if (res && res.ok) {
          setInstalled(res.installed || []);
          setActiveByPair(res.activeByPair || {});
          setNotice('Active dictionary: ' + d.name);
          if (onDictChanged) onDictChanged();
        }
      })
      .catch(function (err) {
        setBusyId('');
        setError(String(err.message || err));
      });
  }

  function handleRemove(d) {
    if (busyId) return;
    setBusyId(d.id);
    setError('');
    removeOfflineDict(d.id)
      .then(function (res) {
        setBusyId('');
        if (res && res.ok) {
          setInstalled(res.installed || []);
          setActiveByPair(res.activeByPair || {});
          setNotice('Removed: ' + d.name);
          if (onDictChanged) onDictChanged();
        }
      })
      .catch(function (err) {
        setBusyId('');
        setError(String(err.message || err));
      });
  }

  var pairTitle = pairKey ? (getLangName(srcLang) + ' → ' + getLangName(tgtLang)) : 'All Languages';

  return (
    <div
      className="be-modal-overlay"
      onClick={function (e) {
        if (e.target === e.currentTarget && onClose) onClose();
      }}
    >
      <div className="be-modal-panel" onClick={function (e) { e.stopPropagation(); }}>
        <div className="be-modal-header">
          <button type="button" className="eink-btn eink-btn-sm" onClick={onClose}>
            Close
          </button>
          <div className="be-modal-title">
            Offline Dictionaries
          </div>
        </div>

        <div className="be-modal-scroll">
          {notice && (
            <div className="status-banner" style={{ marginBottom: '12px' }}>
              {notice}
            </div>
          )}
          {error && (
            <div className="code-block" style={{ marginBottom: '12px' }}>
              {error}
            </div>
          )}

          {/* Installed Dictionaries */}
          <div className="card" style={{ marginBottom: '14px' }}>
            <div className="card-title">Installed on Kindle ({installed.length})</div>
            {installed.length === 0 ? (
              <div>No offline dictionaries downloaded yet. Download one below for instant offline lookups.</div>
            ) : (
              installed.map(function (d) {
                var isActive = activeByPair[d.pairKey] === d.id;
                return (
                  <div key={d.id} className="be-example-row">
                    <div style={{ fontWeight: 'bold' }}>
                      {d.name}{' '}
                      <span className="badge">{d.pairKey}</span>
                      {isActive && <span className="badge" style={{ marginLeft: '6px' }}>ACTIVE</span>}
                    </div>
                    <div style={{ fontSize: '0.85em', margin: '4px 0 8px 0' }}>
                      {d.entryCount ? d.entryCount + ' entries · ' : ''}{fmtSize(d.sizeBytes)}
                      {d.source ? ' · ' + d.source : ''}
                    </div>
                    <div>
                      {!isActive && (
                        <button
                          type="button"
                          className="eink-btn-sm"
                          style={{ marginLeft: 0, marginRight: '8px' }}
                          disabled={Boolean(busyId)}
                          onClick={function () { handleSetActive(d); }}
                        >
                          Set Active
                        </button>
                      )}
                      <button
                        type="button"
                        className="eink-btn-sm"
                        style={{ marginLeft: 0 }}
                        disabled={Boolean(busyId)}
                        onClick={function () { handleRemove(d); }}
                      >
                        {busyId === d.id ? '...' : 'Remove'}
                      </button>
                    </div>
                  </div>
                );
              })
            )}
          </div>

          {/* Downloadable Catalog (same bilingual-dicts.pages.dev CDN as Android) */}
          <div className="card">
            <div className="card-title">
              Downloadable Packs ({showAll ? 'All Languages' : pairTitle})
            </div>

            <div style={{ marginBottom: '10px' }}>
              {pairKey && (
                <button
                  type="button"
                  className={'eink-btn-sm' + (!showAll ? ' primary' : '')}
                  style={{ marginLeft: 0, marginRight: '8px', marginBottom: '6px' }}
                  onClick={function () { setShowAll(false); }}
                >
                  Book Pair ({pairKey})
                </button>
              )}
              <button
                type="button"
                className={'eink-btn-sm' + (showAll ? ' primary' : '')}
                style={{ marginLeft: 0, marginRight: '8px', marginBottom: '6px' }}
                onClick={function () { setShowAll(true); }}
              >
                All Packs ({packs.length})
              </button>
              <button
                type="button"
                className="eink-btn-sm"
                style={{ marginLeft: 0, marginBottom: '6px' }}
                disabled={loading}
                onClick={function () { loadCatalog(true); }}
              >
                {loading ? 'Loading...' : 'Refresh'}
              </button>
            </div>

            {showAll && (
              <div style={{ marginBottom: '10px' }}>
                <input
                  type="text"
                  className="be-eink-input"
                  placeholder="Filter (e.g. ar-en, Arabic, German, French)..."
                  value={filterText}
                  onInput={function (e) { setFilterText(e.target.value); }}
                  onChange={function (e) { setFilterText(e.target.value); }}
                />
              </div>
            )}

            {loading ? (
              <div>Loading dictionary catalog...</div>
            ) : filteredPacks.length === 0 ? (
              <div>No downloadable dictionary packs match this filter.</div>
            ) : (
              filteredPacks.slice(0, 40).map(function (p) {
                var isInst = Boolean(installedMap[p.id]);
                var isDownloading = busyId === p.id;
                return (
                  <div key={p.id} className="be-example-row">
                    <div style={{ fontWeight: 'bold' }}>
                      {p.name}{' '}
                      <span className="badge">{p.pairKey}</span>
                    </div>
                    <div style={{ fontSize: '0.85em', margin: '4px 0 8px 0' }}>
                      {p.entryCount ? p.entryCount + ' entries · ' : ''}{fmtSize(p.sizeBytes)}
                      {p.source ? ' · ' + p.source : ''}
                    </div>
                    <div>
                      <button
                        type="button"
                        className="eink-btn-sm"
                        style={{ marginLeft: 0 }}
                        disabled={Boolean(busyId) || isInst}
                        onClick={function () { handleDownload(p); }}
                      >
                        {isDownloading ? 'Downloading...' : (isInst ? 'Installed' : 'Download')}
                      </button>
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
