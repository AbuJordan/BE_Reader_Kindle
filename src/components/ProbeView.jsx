import React, { useState, useEffect, useRef } from 'react';
import {
  introspectKindleBridge,
  fetchSystemProbe,
  fetchHealth,
  saveProbeReport,
  testNativeAudio,
} from '../services/KindleBridge';

function collectWebkitCapabilities() {
  var audioEl = null;
  var audioSupport = { supported: false };
  try {
    audioEl = document.createElement('audio');
    if (audioEl && typeof audioEl.canPlayType === 'function') {
      audioSupport = {
        supported: true,
        wav: audioEl.canPlayType('audio/wav'),
        mp3: audioEl.canPlayType('audio/mpeg'),
        m4a: audioEl.canPlayType('audio/mp4'),
        ogg: audioEl.canPlayType('audio/ogg'),
      };
    }
  } catch (e) {
    audioSupport = { supported: false, error: String(e) };
  }

  var localStorageOk = false;
  try {
    localStorage.setItem('be_probe_test', 'ok');
    localStorageOk = localStorage.getItem('be_probe_test') === 'ok';
    localStorage.removeItem('be_probe_test');
  } catch (_) {}

  var cssSupports = {};
  try {
    if (window.CSS && typeof window.CSS.supports === 'function') {
      cssSupports.flex = window.CSS.supports('display', 'flex');
      cssSupports.gap = window.CSS.supports('gap', '8px');
      cssSupports.translateY = window.CSS.supports('transform', 'translateY(-100px)');
      cssSupports.webkitTransform = window.CSS.supports('-webkit-transform', 'translateY(-100px)');
    } else {
      cssSupports.apiAvailable = false;
    }
  } catch (_) {}

  return {
    userAgent: typeof navigator !== 'undefined' ? navigator.userAgent : '',
    platform: typeof navigator !== 'undefined' ? navigator.platform : '',
    language: typeof navigator !== 'undefined' ? navigator.language : '',
    innerWidth: typeof window !== 'undefined' ? window.innerWidth : 0,
    innerHeight: typeof window !== 'undefined' ? window.innerHeight : 0,
    devicePixelRatio: typeof window !== 'undefined' ? window.devicePixelRatio || 1 : 1,
    screenWidth: typeof screen !== 'undefined' ? screen.width : 0,
    screenHeight: typeof screen !== 'undefined' ? screen.height : 0,
    colorDepth: typeof screen !== 'undefined' ? screen.colorDepth : 0,
    locationHref: typeof location !== 'undefined' ? location.href : '',
    jsFeatures: {
      Promise: typeof Promise !== 'undefined',
      fetch: typeof fetch !== 'undefined',
      XMLHttpRequest: typeof XMLHttpRequest !== 'undefined',
      Map: typeof Map !== 'undefined',
      Set: typeof Set !== 'undefined',
      Symbol: typeof Symbol !== 'undefined',
      WebAssembly: typeof WebAssembly !== 'undefined',
      indexedDB: typeof indexedDB !== 'undefined',
      localStorage: localStorageOk,
      touchEvents: 'ontouchstart' in window,
    },
    cssSupports: cssSupports,
    html5Audio: audioSupport,
    kindleBridge: introspectKindleBridge(),
  };
}

export default function ProbeView() {
  var _wk = useState(function () { return collectWebkitCapabilities(); });
  var webkitInfo = _wk[0];

  var _sys = useState(null);
  var sysInfo = _sys[0];
  var setSysInfo = _sys[1];

  var _xhr = useState({ status: 'idle', latencyMs: null, detail: '' });
  var xhrTest = _xhr[0];
  var setXhrTest = _xhr[1];

  var _hAudio = useState({ status: 'idle', detail: '' });
  var htmlAudioTest = _hAudio[0];
  var setHtmlAudioTest = _hAudio[1];

  var _nAudio = useState({ status: 'idle', detail: '', raw: null });
  var nativeAudioTest = _nAudio[0];
  var setNativeAudioTest = _nAudio[1];

  var _pageOffset = useState(0);
  var pageOffset = _pageOffset[0];
  var setPageOffset = _pageOffset[1];

  var _touchLog = useState('Tap the page-turn test button below to measure touch -> click latency.');
  var touchLog = _touchLog[0];
  var setTouchLog = _touchLog[1];
  var touchStartTsRef = useRef(0);

  var _saveState = useState({ status: 'idle', detail: '' });
  var saveState = _saveState[0];
  var setSaveState = _saveState[1];

  var audioRef = useRef(null);

  function buildFullClientReport(overrides) {
    var ov = overrides || {};
    return {
      capabilities: webkitInfo,
      tests: {
        loopbackXhr: ov.xhrTest || xhrTest,
        html5Audio: ov.htmlAudioTest || htmlAudioTest,
        nativeAudio: ov.nativeAudioTest || nativeAudioTest,
        touchTiming: ov.touchLog || touchLog,
      },
    };
  }

  function handleSaveReport(overrides) {
    setSaveState({ status: 'saving', detail: 'Writing report...' });
    saveProbeReport(buildFullClientReport(overrides))
      .then(function (res) {
        if (res && res.ok) {
          setSaveState({
            status: 'ok',
            detail: 'Saved ' + res.bytes + ' bytes to ' + res.reportFile,
          });
        } else {
          setSaveState({ status: 'error', detail: (res && res.error) || 'Unknown save error' });
        }
      })
      .catch(function (err) {
        setSaveState({ status: 'error', detail: String(err) });
      });
  }

  function runLoopbackTest(autoSaveAfter) {
    var t0 = Date.now();
    setXhrTest({ status: 'running', latencyMs: null, detail: 'Pinging /api/health...' });
    fetchHealth()
      .then(function (res) {
        var ms = Date.now() - t0;
        var nextXhr = {
          status: 'ok',
          latencyMs: ms,
          detail: 'OK in ' + ms + ' ms (server v' + res.version + ', ' + res.goos + '/' + res.goarch + ')',
        };
        setXhrTest(nextXhr);
        if (autoSaveAfter) {
          handleSaveReport({ xhrTest: nextXhr });
        }
      })
      .catch(function (err) {
        setXhrTest({ status: 'error', latencyMs: null, detail: String(err) });
      });
  }

  useEffect(function () {
    fetchSystemProbe()
      .then(function (data) {
        setSysInfo(data);
        runLoopbackTest(true);
      })
      .catch(function (err) {
        setSysInfo({ error: String(err) });
      });
  }, []);

  function runHtml5AudioTest() {
    setHtmlAudioTest({ status: 'running', detail: 'Loading /api/probe/tone.wav...' });
    try {
      var el = audioRef.current;
      if (!el) {
        setHtmlAudioTest({ status: 'error', detail: 'No <audio> element available.' });
        return;
      }
      el.src = '/api/probe/tone.wav?t=' + Date.now();
      el.onplaying = function () {
        setHtmlAudioTest({
          status: 'ok',
          detail: 'HTML5 <audio> fired "playing" event! Confirm whether you heard a 440Hz beep on Bluetooth.',
        });
      };
      el.onerror = function () {
        var code = el.error ? el.error.code : 'unknown';
        setHtmlAudioTest({ status: 'error', detail: 'HTML5 <audio> error code: ' + code });
      };
      var p = el.play();
      if (p && typeof p.catch === 'function') {
        p.catch(function (playErr) {
          setHtmlAudioTest({ status: 'error', detail: 'play() rejected: ' + String(playErr) });
        });
      }
    } catch (e) {
      setHtmlAudioTest({ status: 'error', detail: String(e) });
    }
  }

  function runNativeAudioProbe() {
    setNativeAudioTest({ status: 'running', detail: 'Running GStreamer / aplay test on Kindle Linux...', raw: null });
    testNativeAudio()
      .then(function (res) {
        if (res && res.ok) {
          setNativeAudioTest({
            status: 'ok',
            detail: 'SUCCESS via ' + res.backendUsed + ' (' + res.durationMs + ' ms). Confirm if heard on Bluetooth.',
            raw: res,
          });
        } else {
          setNativeAudioTest({
            status: 'error',
            detail: (res && res.error) || 'Native audio failed',
            raw: res,
          });
        }
      })
      .catch(function (err) {
        setNativeAudioTest({ status: 'error', detail: String(err), raw: null });
      });
  }

  function handleTouchStart() {
    touchStartTsRef.current = Date.now();
  }

  function handlePageTurnTest() {
    var delta = touchStartTsRef.current ? Date.now() - touchStartTsRef.current : -1;
    var nextOff = pageOffset >= 240 ? 0 : pageOffset + 120;
    setPageOffset(nextOff);
    setTouchLog('translateY(-' + nextOff + 'px) applied. touchstart->click delta: ' + (delta >= 0 ? delta + ' ms' : 'mouse/no touchstart'));
    touchStartTsRef.current = 0;
  }

  var toolsList = sysInfo && sysInfo.tools ? Object.keys(sysInfo.tools) : [];
  var kindleKeys = webkitInfo.kindleBridge.present ? Object.keys(webkitInfo.kindleBridge.namespaces) : [];

  return (
    <div>
      <div className="status-banner">
        Phase 0 KT6 Capability Probe — {saveState.detail || 'Collecting diagnostics...'}
      </div>

      <div className="card">
        <h2 className="card-title">1. Interactive Hardware Tests</h2>
        <div>
          <button type="button" className="eink-btn" onClick={function () { runLoopbackTest(false); }}>
            Ping 127.0.0.1 XHR
          </button>
          <button type="button" className="eink-btn" onClick={runHtml5AudioTest}>
            Test HTML5 &lt;audio&gt; (440Hz)
          </button>
          <button type="button" className="eink-btn" onClick={runNativeAudioProbe}>
            Test Native GStreamer Audio
          </button>
          <button type="button" className="eink-btn primary" onClick={function () { handleSaveReport(); }}>
            Save Report to USB
          </button>
        </div>

        <audio ref={audioRef} preload="none" style={{ display: 'none' }} />

        <table className="kv-table" style={{ marginTop: '10px' }}>
          <tbody>
            <tr>
              <td className="kv-key">Loopback XHR</td>
              <td>{xhrTest.detail || xhrTest.status}</td>
            </tr>
            <tr>
              <td className="kv-key">HTML5 &lt;audio&gt;</td>
              <td>{htmlAudioTest.detail || htmlAudioTest.status}</td>
            </tr>
            <tr>
              <td className="kv-key">Native Audio</td>
              <td>
                {nativeAudioTest.detail || nativeAudioTest.status}
                {nativeAudioTest.raw && nativeAudioTest.raw.tried && (
                  <div className="code-block">
                    {nativeAudioTest.raw.tried.join('\n')}
                    {nativeAudioTest.raw.output ? '\n' + nativeAudioTest.raw.output : ''}
                  </div>
                )}
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div className="card">
        <h2 className="card-title">2. Discrete E-Ink translateY Page Turn Test</h2>
        <button
          type="button"
          className="eink-btn"
          onTouchStart={handleTouchStart}
          onClick={handlePageTurnTest}
        >
          Turn Test Page (translateY)
        </button>
        <div className="probe-paging-box">
          <div
            className="probe-paging-inner"
            style={{
              transform: 'translateY(-' + pageOffset + 'px)',
              WebkitTransform: 'translateY(-' + pageOffset + 'px)',
            }}
          >
            <p><strong>Page 1:</strong> Il pleuvait doucement sur la ville. Tap the button above to test instant E-Ink discrete vertical paging with zero animation.</p>
            <p><strong>Page 2:</strong> It was raining softly over the city. Checking whether WebKit cleanly applies translateY without scroll inertia or ghosting.</p>
            <p><strong>Page 3:</strong> كان المطر يهطل بهدوء على المدينة. Verifying Arabic RTL glyph rendering and legibility on Carta 1300 300 PPI.</p>
          </div>
        </div>
        <div style={{ fontFamily: 'monospace', fontSize: '14px' }}>{touchLog}</div>
      </div>

      <div className="card">
        <h2 className="card-title">3. Kindle System &amp; Companion Server</h2>
        {!sysInfo ? (
          <div>Loading /api/probe/system...</div>
        ) : sysInfo.error ? (
          <div className="code-block">{sysInfo.error}</div>
        ) : (
          <table className="kv-table">
            <tbody>
              <tr><td className="kv-key">Detected ABI</td><td>{sysInfo.detectedABI}</td></tr>
              <tr><td className="kv-key">Firmware</td><td>{sysInfo.prettyVersion || '(not on Kindle)'}</td></tr>
              <tr><td className="kv-key">Kernel (uname)</td><td>{sysInfo.uname || 'n/a'}</td></tr>
              <tr><td className="kv-key">Memory</td><td>{sysInfo.memInfo || 'n/a'}</td></tr>
              <tr><td className="kv-key">Bluetooth (btfd)</td><td>{sysInfo.btStatus || 'n/a'}</td></tr>
              <tr><td className="kv-key">Books Folder</td><td>{sysInfo.booksDir} ({sysInfo.booksFoundCount} found)</td></tr>
              <tr>
                <td className="kv-key">System Tools</td>
                <td>
                  {toolsList.map(function (t) {
                    return t + '=' + (sysInfo.tools[t] ? 'YES' : 'no');
                  }).join(', ')}
                </td>
              </tr>
            </tbody>
          </table>
        )}
      </div>

      <div className="card">
        <h2 className="card-title">4. WebKit Engine &amp; window.kindle Bridge</h2>
        <table className="kv-table">
          <tbody>
            <tr><td className="kv-key">User-Agent</td><td>{webkitInfo.userAgent}</td></tr>
            <tr>
              <td className="kv-key">Viewport / DPR</td>
              <td>
                {webkitInfo.innerWidth} x {webkitInfo.innerHeight} (DPR {webkitInfo.devicePixelRatio}, colorDepth {webkitInfo.colorDepth})
              </td>
            </tr>
            <tr>
              <td className="kv-key">window.kindle</td>
              <td>
                {webkitInfo.kindleBridge.present
                  ? 'PRESENT (' + kindleKeys.join(', ') + ')'
                  : 'not present (desktop browser or non-Mesquite)'}
              </td>
            </tr>
            <tr>
              <td className="kv-key">JS Features</td>
              <td>
                {Object.keys(webkitInfo.jsFeatures).map(function (k) {
                  return k + ':' + (webkitInfo.jsFeatures[k] ? 'Y' : 'N');
                }).join(' | ')}
              </td>
            </tr>
            <tr>
              <td className="kv-key">Audio Codecs</td>
              <td>{JSON.stringify(webkitInfo.html5Audio)}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  );
}
