/**
 * KindleBridge.js
 * Unified platform bridge for Kindle Mesquite (WAF) WebKit + local Go companion server.
 * Uses XMLHttpRequest directly for 100% compatibility with AppleWebKit/534.26+ (Safari 5.0).
 */

var API_BASE = '';

export function apiRequest(method, path, body, options) {
  return new Promise(function (resolve, reject) {
    var xhr = new XMLHttpRequest();
    var url = API_BASE + path;
    xhr.open(method, url, true);
    var opts = options || {};

    if (opts.responseType) {
      try {
        xhr.responseType = opts.responseType;
      } catch (_) {}
    }
    if (body !== undefined && body !== null && typeof body !== 'string') {
      xhr.setRequestHeader('Content-Type', 'application/json; charset=utf-8');
    }

    xhr.onreadystatechange = function () {
      if (xhr.readyState !== 4) return;
      if (xhr.status >= 200 && xhr.status < 300) {
        if (opts.rawText) {
          resolve(xhr.responseText);
          return;
        }
        try {
          resolve(JSON.parse(xhr.responseText || '{}'));
        } catch (parseErr) {
          resolve({ raw: xhr.responseText });
        }
      } else {
        reject(new Error('HTTP ' + xhr.status + ': ' + (xhr.responseText || xhr.statusText || 'Request failed')));
      }
    };

    xhr.onerror = function () {
      reject(new Error('Network error reaching companion server (' + url + ')'));
    };

    try {
      if (body === undefined || body === null) {
        xhr.send();
      } else if (typeof body === 'string') {
        xhr.send(body);
      } else {
        xhr.send(JSON.stringify(body));
      }
    } catch (sendErr) {
      reject(sendErr);
    }
  });
}

export function getKindleObject() {
  if (typeof window === 'undefined') return null;
  return window.kindle || null;
}

export function isKindleMesquite() {
  return Boolean(getKindleObject());
}

export function supportsHtml5Audio() {
  try {
    var el = document.createElement('audio');
    return Boolean(el && typeof el.canPlayType === 'function');
  } catch (_) {
    return false;
  }
}

export function introspectKindleBridge() {
  var k = getKindleObject();
  if (!k) {
    return { present: false, namespaces: {} };
  }
  var namespaces = {};
  var keys = [];
  try {
    for (var prop in k) {
      keys.push(prop);
    }
  } catch (_) {}

  for (var i = 0; i < keys.length; i++) {
    var ns = keys[i];
    try {
      var val = k[ns];
      if (val && typeof val === 'object') {
        var subKeys = [];
        for (var sp in val) {
          subKeys.push(sp + ':' + typeof val[sp]);
        }
        namespaces[ns] = subKeys;
      } else {
        namespaces[ns] = typeof val;
      }
    } catch (e) {
      namespaces[ns] = 'error:' + String(e);
    }
  }
  return { present: true, namespaces: namespaces };
}

export function configureKindleChrome(title) {
  var k = getKindleObject();
  if (!k) return false;
  try {
    if (k.chrome && typeof k.chrome.setTitleBar === 'function') {
      k.chrome.setTitleBar('Bilingual Edition', title || 'Reader');
      return true;
    }
  } catch (_) {}
  return false;
}

export function exitKindleApp(stopServerToo) {
  if (stopServerToo) {
    try {
      apiRequest('POST', '/api/system/stop', {}).catch(function () {});
    } catch (_) {}
  }
  var k = getKindleObject();
  try {
    if (k && k.appmgr && typeof k.appmgr.back === 'function') {
      k.appmgr.back();
      return true;
    }
  } catch (_) {}
  try {
    if (k && k.chrome && typeof k.chrome.close === 'function') {
      k.chrome.close();
      return true;
    }
  } catch (_) {}
  return false;
}

// Companion server APIs
export function fetchHealth() {
  return apiRequest('GET', '/api/health');
}

export function fetchSystemProbe() {
  return apiRequest('GET', '/api/probe/system');
}

export function saveProbeReport(webkitPayload) {
  return apiRequest('POST', '/api/probe/report', webkitPayload);
}

export function testNativeAudio() {
  return apiRequest('POST', '/api/probe/audio-native', {});
}

export function fetchBooks() {
  return apiRequest('GET', '/api/books');
}

export function fetchBookManifest(bookId) {
  return apiRequest('GET', '/api/books/' + encodeURIComponent(bookId) + '/manifest');
}

export function fetchChapterData(bookId, chapterIndex) {
  return apiRequest('GET', '/api/books/' + encodeURIComponent(bookId) + '/chapter/' + chapterIndex);
}

export function queryWordAlign(bookId, wordId) {
  return apiRequest('GET', '/api/books/' + encodeURIComponent(bookId) + '/align?wordId=' + encodeURIComponent(wordId));
}

export function fetchAudiobookSync(bookId) {
  return apiRequest('GET', '/api/books/' + encodeURIComponent(bookId) + '/audiobook/sync');
}

export function fetchTtsManifest(bookId) {
  return apiRequest('GET', '/api/books/' + encodeURIComponent(bookId) + '/tts/manifest');
}

export function lookupDictionary(word, lemma, srcLang, tgtLang) {
  var q = '?word=' + encodeURIComponent(word || '') +
    '&lemma=' + encodeURIComponent(lemma || '') +
    '&src=' + encodeURIComponent(srcLang || 'de') +
    '&tgt=' + encodeURIComponent(tgtLang || 'en');
  return apiRequest('GET', '/api/dict/lookup' + q);
}

export function lookupDictionaryExamples(word, lemma, srcLang, tgtLang) {
  var q = '?word=' + encodeURIComponent(word || '') +
    '&lemma=' + encodeURIComponent(lemma || '') +
    '&src=' + encodeURIComponent(srcLang || 'de') +
    '&tgt=' + encodeURIComponent(tgtLang || 'en') +
    '&examplesOnly=1';
  return apiRequest('GET', '/api/dict/lookup' + q);
}

export function fetchDictCatalog(refresh) {
  return apiRequest('GET', '/api/dict/catalog' + (refresh ? '?refresh=1' : ''));
}

export function fetchInstalledDicts() {
  return apiRequest('GET', '/api/dict/installed');
}

export function downloadOfflineDict(pack) {
  return apiRequest('POST', '/api/dict/download', pack);
}

export function setActiveOfflineDict(dictId, src, tgt) {
  return apiRequest('POST', '/api/dict/active', { dictId: dictId, src: src || '', tgt: tgt || '' });
}

export function removeOfflineDict(dictId) {
  return apiRequest('POST', '/api/dict/remove', { dictId: dictId });
}

export function fetchConcordance(bookId, word, lemma) {
  var q = '?word=' + encodeURIComponent(word || '') + '&lemma=' + encodeURIComponent(lemma || '');
  return apiRequest('GET', '/api/books/' + encodeURIComponent(bookId) + '/concordance' + q);
}

export function requestAiExplain(payload) {
  return apiRequest('POST', '/api/ai/explain', payload);
}

export function requestAiTranslate(payload) {
  return apiRequest('POST', '/api/ai/translate', payload);
}

export function requestAiForms(payload) {
  return apiRequest('POST', '/api/ai/forms', payload);
}

export function requestAiFollowUp(payload) {
  return apiRequest('POST', '/api/ai/followup', payload);
}

export function playNativeAudio(bookId, bundlePath, trackId, startSec) {
  return apiRequest('POST', '/api/audio/play', {
    bookId: bookId,
    bundlePath: bundlePath,
    trackId: String(trackId || ''),
    startSec: Number(startSec || 0),
  });
}

export function stopNativeAudio() {
  return apiRequest('POST', '/api/audio/stop', {});
}

export function getNativeAudioStatus() {
  return apiRequest('GET', '/api/audio/status');
}

export function loadState(key) {
  return apiRequest('GET', '/api/state/' + encodeURIComponent(key));
}

export function saveState(key, data) {
  return apiRequest('POST', '/api/state/' + encodeURIComponent(key), data);
}

export function fetchAuthStatus(refresh) {
  return apiRequest('GET', '/api/auth/status' + (refresh ? '?refresh=1' : ''));
}

export function startDeviceAuth() {
  return apiRequest('POST', '/api/auth/device/start', {});
}

export function pollDeviceAuth() {
  return apiRequest('POST', '/api/auth/device/poll', {});
}

export function loginWithEmail(email, password) {
  return apiRequest('POST', '/api/auth/login', {
    email: email || '',
    password: password || '',
  });
}

export function logoutAccount() {
  return apiRequest('POST', '/api/auth/logout', {});
}
