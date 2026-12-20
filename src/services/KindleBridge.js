/**
 * KindleBridge.js
 * Unified platform bridge for Kindle Mesquite (WAF) WebKit + local Go companion server.
 * Uses XMLHttpRequest directly for maximum compatibility with legacy WebKit engines.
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

/**
 * Safely enumerates available window.kindle namespaces and methods without throwing.
 */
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

export function exitKindleApp() {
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

// Companion server endpoints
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

export function fetchChapterHtml(bookId, chapterIndex) {
  return apiRequest('GET', '/api/books/' + encodeURIComponent(bookId) + '/chapter/' + chapterIndex, null, { rawText: true });
}

export function queryWordAlign(bookId, wordId) {
  return apiRequest('GET', '/api/books/' + encodeURIComponent(bookId) + '/align?wordId=' + encodeURIComponent(wordId));
}

export function loadState(key) {
  return apiRequest('GET', '/api/state/' + encodeURIComponent(key));
}

export function saveState(key, data) {
  return apiRequest('POST', '/api/state/' + encodeURIComponent(key), data);
}
