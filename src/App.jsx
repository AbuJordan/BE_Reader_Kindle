import React, { useState, useEffect } from 'react';
import ProbeView from './components/ProbeView';
import Library from './components/Library';
import Reader from './components/Reader';
import WordHistory from './components/WordHistory';
import AccountModal, { formatCreditUsd } from './components/AccountModal';
import DictionaryManagerModal from './components/DictionaryManagerModal';
import { getDefaultReaderSettings } from './reader/constants';
import {
  configureKindleChrome,
  exitKindleApp,
  isKindleMesquite,
  fetchHealth,
  fetchBooks,
  fetchAuthStatus,
  loadState,
  saveState,
} from './services/KindleBridge';

function getInitialTab() {
  try {
    if (typeof location !== 'undefined' && location.search && location.search.indexOf('probe=1') !== -1) {
      return 'probe';
    }
  } catch (_) {}
  return 'library';
}

function applyDisplayClasses(darkMode) {
  if (typeof document === 'undefined' || !document.body) return;
  var w = typeof window !== 'undefined' ? window.innerWidth : 800;
  var classes = [];
  if (w >= 1600) {
    classes.push('ppi-scribe', 'ppi-high');
  } else if (w >= 960) {
    classes.push('ppi-high');
  }
  if (darkMode) {
    classes.push('dark-mode');
  }
  document.body.className = classes.join(' ');
}

export default function App() {
  var _tab = useState(getInitialTab);
  var activeTab = _tab[0];
  var setActiveTab = _tab[1];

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

  var _settings = useState(getDefaultReaderSettings);
  var settings = _settings[0];
  var setSettings = _settings[1];

  var _progressMap = useState({});
  var progressMap = _progressMap[0];
  var setProgressMap = _progressMap[1];

  var _words = useState([]);
  var wordHistory = _words[0];
  var setWordHistory = _words[1];

  var _authStatus = useState(null);
  var authStatus = _authStatus[0];
  var setAuthStatus = _authStatus[1];

  var _accountOpen = useState(false);
  var accountOpen = _accountOpen[0];
  var setAccountOpen = _accountOpen[1];

  var _accountMode = useState('qr');
  var accountMode = _accountMode[0];
  var setAccountMode = _accountMode[1];

  function openAccountModal(preferredMode) {
    setAccountMode(preferredMode || 'qr');
    setAccountOpen(true);
  }

  var _dictModal = useState({ open: false, src: '', tgt: 'en' });
  var dictModal = _dictModal[0];
  var setDictModal = _dictModal[1];

  var _dictVersion = useState(0);
  var dictVersion = _dictVersion[0];
  var setDictVersion = _dictVersion[1];

  function openDictModal(srcLang, tgtLang) {
    setDictModal({ open: true, src: srcLang || '', tgt: tgtLang || 'en' });
  }

  function loadLibrary() {
    setLoading(true);
    setError('');
    Promise.all([
      fetchBooks(),
      loadState('progress').catch(function () { return {}; }),
    ])
      .then(function (results) {
        var res = results[0] || {};
        setBooks(res.books || []);
        setBooksDir(res.booksDir || '');
        setProgressMap(results[1] || {});
        setLoading(false);
      })
      .catch(function (err) {
        setError(String(err));
        setLoading(false);
      });
  }

  // Boot: detect probe mode + restore persisted settings & word history
  useEffect(function () {
    applyDisplayClasses(settings.darkMode);

    fetchHealth()
      .then(function (h) {
        if (h && h.initialMode === 'probe') {
          setActiveTab('probe');
        }
      })
      .catch(function () {});

    loadState('settings')
      .then(function (saved) {
        if (saved && typeof saved === 'object' && Object.keys(saved).length > 0) {
          var merged = getDefaultReaderSettings();
          for (var k in saved) {
            if (Object.prototype.hasOwnProperty.call(saved, k)) {
              merged[k] = saved[k];
            }
          }
          setSettings(merged);
          applyDisplayClasses(merged.darkMode);
        }
      })
      .catch(function () {});

    loadState('word-history')
      .then(function (saved) {
        if (saved && Array.isArray(saved.items)) {
          setWordHistory(saved.items);
        }
      })
      .catch(function () {});

    fetchAuthStatus(false)
      .then(function (st) {
        if (st) setAuthStatus(st);
      })
      .catch(function () {});
  }, []);

  useEffect(function () {
    applyDisplayClasses(settings.darkMode);
  }, [settings.darkMode]);

  useEffect(function () {
    if (activeBook) return;
    configureKindleChrome(activeTab === 'probe' ? 'Capability Probe' : (activeTab === 'words' ? 'Words' : 'Library'));
    if (activeTab === 'library') {
      loadLibrary();
    }
  }, [activeTab, activeBook]);

  function handleUpdateSetting(key, val) {
    setSettings(function (prev) {
      var next = {};
      for (var k in prev) next[k] = prev[k];
      next[key] = val;
      saveState('settings', next)
        .then(function () {
          if (key === 'openRouterApiKey') {
            fetchAuthStatus(false)
              .then(function (st) { if (st) setAuthStatus(st); })
              .catch(function () {});
          }
        })
        .catch(function () {});
      return next;
    });
  }

  function handleToggleSaveWord(item) {
    setWordHistory(function (prev) {
      var existsIdx = -1;
      for (var i = 0; i < prev.length; i++) {
        if (prev[i].id === item.id) {
          existsIdx = i;
          break;
        }
      }
      var next;
      if (existsIdx !== -1) {
        next = prev.slice(0, existsIdx).concat(prev.slice(existsIdx + 1));
      } else {
        next = [item].concat(prev);
      }
      saveState('word-history', { items: next }).catch(function () {});
      return next;
    });
  }

  function handleRemoveWord(itemId) {
    setWordHistory(function (prev) {
      var next = [];
      for (var i = 0; i < prev.length; i++) {
        if (prev[i].id !== itemId) next.push(prev[i]);
      }
      saveState('word-history', { items: next }).catch(function () {});
      return next;
    });
  }

  var accountBtnLabel = 'Sign In';
  if (authStatus && authStatus.authenticated) {
    accountBtnLabel = authStatus.aiCredit
      ? 'Account (' + formatCreditUsd(authStatus.aiCredit.balance_usd) + ')'
      : 'Account';
  }

  // Full-screen Reader View when a book is open
  if (activeBook) {
    return (
      <div>
        <Reader
          book={activeBook}
          settings={settings}
          authStatus={authStatus}
          dictVersion={dictVersion}
          onOpenAccount={openAccountModal}
          onOpenDictionaries={openDictModal}
          onUpdateSetting={handleUpdateSetting}
          wordHistory={wordHistory}
          onSaveWordItem={handleToggleSaveWord}
          onBackToLibrary={function () {
            setActiveBook(null);
            setActiveTab('library');
          }}
          onOpenWordHistory={function () {
            setActiveBook(null);
            setActiveTab('words');
          }}
        />
        <AccountModal
          isOpen={accountOpen}
          initialMode={accountMode}
          authStatus={authStatus}
          settings={settings}
          onUpdateSetting={handleUpdateSetting}
          onAuthChanged={function (next) { setAuthStatus(next); }}
          onClose={function () { setAccountOpen(false); }}
        />
        <DictionaryManagerModal
          isOpen={dictModal.open}
          srcLang={dictModal.src}
          tgtLang={dictModal.tgt}
          onDictChanged={function () { setDictVersion(function (v) { return v + 1; }); }}
          onClose={function () { setDictModal({ open: false, src: '', tgt: 'en' }); }}
        />
      </div>
    );
  }

  return (
    <div className="app-shell">
      <div className="top-bar">
        <div className="top-bar-title">
          Bilingual Edition Reader — Kindle v{typeof __APP_VERSION__ !== 'undefined' ? __APP_VERSION__ : '0.2.0'}
        </div>
        <div className="top-bar-nav">
          <button
            type="button"
            className={'eink-btn' + (activeTab === 'library' ? ' active' : '')}
            onClick={function () { setActiveTab('library'); }}
          >
            Library
          </button>
          <button
            type="button"
            className={'eink-btn' + (activeTab === 'words' ? ' active' : '')}
            onClick={function () { setActiveTab('words'); }}
          >
            Words ({wordHistory.length})
          </button>
          <button
            type="button"
            className="eink-btn"
            onClick={function () { openDictModal('', 'en'); }}
          >
            Dictionaries
          </button>
          <button
            type="button"
            className={'eink-btn' + (authStatus && authStatus.authenticated ? ' primary' : '')}
            onClick={function () { openAccountModal('qr'); }}
          >
            {accountBtnLabel}
          </button>
          <button
            type="button"
            className={'eink-btn' + (activeTab === 'probe' ? ' active' : '')}
            onClick={function () { setActiveTab('probe'); }}
          >
            Probe
          </button>
          {isKindleMesquite() && (
            <button
              type="button"
              className="eink-btn"
              onClick={function () { exitKindleApp(true); }}
            >
              Exit
            </button>
          )}
        </div>
      </div>

      <div className="main-content">
        {activeTab === 'probe' ? (
          <ProbeView />
        ) : activeTab === 'words' ? (
          <WordHistory items={wordHistory} onRemoveItem={handleRemoveWord} />
        ) : (
          <Library
            books={books}
            booksDir={booksDir}
            progressMap={progressMap}
            loading={loading}
            error={error}
            onRefresh={loadLibrary}
            onOpenBook={function (b) { setActiveBook(b); }}
          />
        )}
      </div>

      <AccountModal
        isOpen={accountOpen}
        initialMode={accountMode}
        authStatus={authStatus}
        settings={settings}
        onUpdateSetting={handleUpdateSetting}
        onAuthChanged={function (next) { setAuthStatus(next); }}
        onClose={function () { setAccountOpen(false); }}
      />
      <DictionaryManagerModal
        isOpen={dictModal.open}
        srcLang={dictModal.src}
        tgtLang={dictModal.tgt}
        onDictChanged={function () { setDictVersion(function (v) { return v + 1; }); }}
        onClose={function () { setDictModal({ open: false, src: '', tgt: 'en' }); }}
      />
    </div>
  );
}
