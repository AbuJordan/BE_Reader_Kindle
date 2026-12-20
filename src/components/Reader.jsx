import React, { useState, useEffect, useRef } from 'react';
import {
  FONT_CHOICES,
  getDefaultReaderSettings,
} from '../reader/constants';
import {
  isRtlLanguageCode,
  cleanWordToken,
  escapeHtml,
  findAncestor,
  hasClass,
  buildHighlightedTranslationHtml,
} from '../reader/languageUtils';
import {
  configureKindleChrome,
  fetchBookManifest,
  fetchChapterData,
  queryWordAlign,
  fetchAudiobookSync,
  fetchTtsManifest,
  requestAiTranslate,
  playNativeAudio,
  stopNativeAudio,
  getNativeAudioStatus,
  supportsHtml5Audio,
  loadState,
  saveState,
} from '../services/KindleBridge';
import FloatingTranslationCard from './FloatingTranslationCard';
import WordAnalysisPane from './WordAnalysisPane';
import TocDrawer from './TocDrawer';
import ReaderSettingsModal from './ReaderSettingsModal';
import TtsAudioBar from './TtsAudioBar';

function getFontCss(fontId, isRtl) {
  for (var i = 0; i < FONT_CHOICES.length; i++) {
    if (FONT_CHOICES[i].id === fontId) {
      return FONT_CHOICES[i].css;
    }
  }
  return isRtl ? FONT_CHOICES[3].css : FONT_CHOICES[0].css;
}

/**
 * Mirrors bilingual-reader/src/services/TtsAudioCacheService.js buildAudioClipKey()
 * so real .be audiobook/sync.json keys ("<chapterSlug>__<sentenceId>") resolve 100%.
 */
function normalizeChapterSlug(href) {
  if (!href) return '';
  var base = String(href).split('#')[0].split('?')[0].split('/').pop() || '';
  return base.toLowerCase().replace(/[^a-z0-9._-]+/g, '_');
}

function buildAudioClipKey(chapterHref, sentenceId) {
  var sid = String(sentenceId || '').replace(/[^a-zA-Z0-9._-]+/g, '_');
  var slug = normalizeChapterSlug(chapterHref);
  if (slug && sid) return slug + '__' + sid;
  return sid || slug || '';
}

function enrichAudiobookSync(sync) {
  if (!sync || !sync.sentences) return sync;
  var bySentenceId = {};
  var keys = Object.keys(sync.sentences);
  for (var i = 0; i < keys.length; i++) {
    var k = keys[i];
    var sep = k.indexOf('__');
    var sid = sep >= 0 ? k.slice(sep + 2) : k;
    if (sid && !bySentenceId[sid]) {
      bySentenceId[sid] = sync.sentences[k];
    }
  }
  sync.bySentenceId = bySentenceId;
  return sync;
}

function removeClassFromEl(el, cls) {
  if (!el || !el.className) return;
  var re = new RegExp('\\b' + cls + '\\b', 'g');
  el.className = String(el.className).replace(re, '').replace(/\s+/g, ' ').trim();
}

function addClassToEl(el, cls) {
  if (!el) return;
  if (!hasClass(el, cls)) {
    el.className = (el.className ? el.className + ' ' : '') + cls;
  }
}

export default function Reader(props) {
  var bookSummary = props.book;
  var settings = props.settings || getDefaultReaderSettings();
  var onUpdateSetting = props.onUpdateSetting;
  var onBackToLibrary = props.onBackToLibrary;
  var onOpenWordHistory = props.onOpenWordHistory;
  var wordHistory = props.wordHistory || [];
  var onSaveWordItem = props.onSaveWordItem;

  var _manifest = useState(null);
  var manifest = _manifest[0];
  var setManifest = _manifest[1];

  var _chIndex = useState(0);
  var chapterIndex = _chIndex[0];
  var setChapterIndex = _chIndex[1];

  var _chapter = useState(null);
  var chapter = _chapter[0];
  var setChapter = _chapter[1];

  var _loading = useState(true);
  var loading = _loading[0];
  var setLoading = _loading[1];

  var _err = useState('');
  var error = _err[0];
  var setError = _err[1];

  var _page = useState(0);
  var currentPage = _page[0];
  var setCurrentPage = _page[1];

  var _totalPages = useState(1);
  var totalPages = _totalPages[0];
  var setTotalPages = _totalPages[1];

  var _stepH = useState(600);
  var stepHeight = _stepH[0];
  var setStepHeight = _stepH[1];

  var _tocOpen = useState(false);
  var isTocOpen = _tocOpen[0];
  var setIsTocOpen = _tocOpen[1];

  var _settingsOpen = useState(false);
  var isSettingsOpen = _settingsOpen[0];
  var setIsSettingsOpen = _settingsOpen[1];

  var _card = useState(null);
  var card = _card[0];
  var setCard = _card[1];

  var _selectedWordId = useState('');
  var selectedWordId = _selectedWordId[0];
  var setSelectedWordId = _selectedWordId[1];

  var _aiLit = useState(null);
  var aiLiteral = _aiLit[0];
  var setAiLiteral = _aiLit[1];

  var _waTarget = useState(null);
  var wordAnalysisTarget = _waTarget[0];
  var setWordAnalysisTarget = _waTarget[1];

  var _waTab = useState('ai');
  var wordAnalysisTab = _waTab[0];
  var setWordAnalysisTab = _waTab[1];

  var _flash = useState(false);
  var isFlashing = _flash[0];
  var setIsFlashing = _flash[1];

  // Audio / TTS state
  var _audioSync = useState(null);
  var audiobookSync = _audioSync[0];
  var setAudiobookSync = _audioSync[1];

  var _ttsMan = useState(null);
  var ttsManifest = _ttsMan[0];
  var setTtsManifest = _ttsMan[1];

  var _audioState = useState('idle');
  var audioState = _audioState[0];
  var setAudioState = _audioState[1];

  var _audioLabel = useState('');
  var audioLabel = _audioLabel[0];
  var setAudioLabel = _audioLabel[1];

  var _activeSentId = useState('');
  var activeSentenceId = _activeSentId[0];
  var setActiveSentenceId = _activeSentId[1];

  var viewportRef = useRef(null);
  var contentRef = useRef(null);
  var htmlAudioRef = useRef(null);
  var pollTimerRef = useRef(null);
  var lastTurnTsRef = useRef(0);
  var turnCounterRef = useRef(0);
  var pendingEndJumpRef = useRef(false);
  var restoredProgressRef = useRef(null);
  var allProgressRef = useRef({});
  var audiobookSyncRef = useRef(null);
  var chapterRef = useRef(null);
  var chapterIndexRef = useRef(0);
  var manifestRef = useRef(null);
  var currentPageRef = useRef(0);
  var totalPagesRef = useRef(1);
  var stepHeightRef = useRef(600);
  var chapterSentencesRef = useRef([]);
  var activeSentIdxRef = useRef(-1);
  var activeTrackIdRef = useRef(null);
  var lastTappedSentIdRef = useRef('');
  var autoContinueAudioRef = useRef(false);
  var audioStateRef = useRef('idle');
  var ttsClipIdxRef = useRef(0);

  audiobookSyncRef.current = audiobookSync;
  chapterRef.current = chapter;
  chapterIndexRef.current = chapterIndex;
  manifestRef.current = manifest;
  currentPageRef.current = currentPage;
  totalPagesRef.current = totalPages;
  stepHeightRef.current = stepHeight;
  audioStateRef.current = audioState;

  var isRtl = settings.rtlOverride === 'rtl'
    ? true
    : settings.rtlOverride === 'ltr'
      ? false
      : Boolean(chapter && chapter.isRtl);

  var hasAudiobook = Boolean(audiobookSync && audiobookSync.tracks && audiobookSync.tracks.length > 0);
  var hasTtsCache = Boolean(ttsManifest && ttsManifest.clips && ttsManifest.clips.length > 0);
  var hasAudio = hasAudiobook || hasTtsCache;
  var audioMode = hasAudiobook ? 'audiobook' : (hasTtsCache ? 'tts' : 'none');

  function getTimingForSentenceId(sentId) {
    var ab = audiobookSyncRef.current;
    if (!ab || !ab.sentences || !sentId) return null;
    var chHref = (chapterRef.current && chapterRef.current.href) || '';
    var fullKey = buildAudioClipKey(chHref, sentId);
    if (ab.sentences[fullKey]) return ab.sentences[fullKey];
    if (ab.sentences[sentId]) return ab.sentences[sentId];
    if (ab.bySentenceId && ab.bySentenceId[sentId]) return ab.bySentenceId[sentId];
    return null;
  }

  function findTrackById(trackId) {
    var ab = audiobookSyncRef.current;
    if (!ab || !ab.tracks) return null;
    for (var i = 0; i < ab.tracks.length; i++) {
      if (Number(ab.tracks[i].id) === Number(trackId)) {
        return ab.tracks[i];
      }
    }
    return ab.tracks[Number(trackId)] || ab.tracks[0] || null;
  }

  function collectChapterSentences() {
    var ct = contentRef.current;
    if (!ct) {
      chapterSentencesRef.current = [];
      return [];
    }
    var spans = ct.getElementsByTagName('span');
    var list = [];
    for (var i = 0; i < spans.length; i++) {
      var sp = spans[i];
      if (hasClass(sp, 'src') && sp.id && sp.id.indexOf('src_') === 0) {
        list.push({ id: sp.id, el: sp });
      }
    }
    chapterSentencesRef.current = list;
    return list;
  }

  function triggerGhostClearFlash() {
    setIsFlashing(true);
    setTimeout(function () {
      setIsFlashing(false);
    }, 110);
  }

  function persistProgress(chIdx, pageIdx, pagesCount) {
    if (!bookSummary || !bookSummary.id) return;
    var map = allProgressRef.current || {};
    map[bookSummary.id] = {
      chapterIndex: chIdx,
      page: pageIdx,
      totalPages: Math.max(1, pagesCount || 1),
      updatedAt: Date.now(),
    };
    allProgressRef.current = map;
    saveState('progress', map).catch(function () {});
  }

  function recalcPagination(goToEnd) {
    var vp = viewportRef.current;
    var ct = contentRef.current;
    if (!vp || !ct) return;
    var vpH = vp.clientHeight || 600;
    var overlap = Math.round((settings.fontSizePx || 28) * (settings.lineHeight || 1.55) * 1.15);
    var nextStep = Math.max(180, vpH - overlap);
    var contentH = ct.scrollHeight || vpH;
    var pages = Math.max(1, Math.ceil(contentH / nextStep));
    setStepHeight(nextStep);
    setTotalPages(pages);
    stepHeightRef.current = nextStep;
    totalPagesRef.current = pages;

    if (goToEnd) {
      setCurrentPage(pages - 1);
      persistProgress(chapterIndexRef.current, pages - 1, pages);
    } else if (restoredProgressRef.current && restoredProgressRef.current.chapterIndex === chapterIndexRef.current) {
      var rp = Math.min(pages - 1, Math.max(0, restoredProgressRef.current.page || 0));
      restoredProgressRef.current = null;
      setCurrentPage(rp);
    } else {
      setCurrentPage(function (prev) {
        return Math.min(prev, pages - 1);
      });
    }
  }

  // Initial book load
  useEffect(function () {
    var cancelled = false;
    setLoading(true);
    setError('');
    configureKindleChrome(bookSummary.title || 'Reader');

    Promise.all([
      fetchBookManifest(bookSummary.id),
      loadState('progress').catch(function () { return {}; }),
    ])
      .then(function (results) {
        if (cancelled) return;
        var man = results[0];
        var progMap = results[1] || {};
        allProgressRef.current = progMap;
        setManifest(man);

        var saved = progMap[bookSummary.id];
        var startCh = 0;
        if (saved && typeof saved.chapterIndex === 'number' && man && man.spine && saved.chapterIndex < man.spine.length) {
          startCh = Math.max(0, saved.chapterIndex);
          restoredProgressRef.current = saved;
        }
        setChapterIndex(startCh);

        if (man && man.hasAudiobook) {
          fetchAudiobookSync(bookSummary.id)
            .then(function (sync) {
              if (!cancelled && sync && sync.tracks) {
                setAudiobookSync(enrichAudiobookSync(sync));
              }
            })
            .catch(function () {});
        }
        if (man && man.hasTtsCache) {
          fetchTtsManifest(bookSummary.id)
            .then(function (tm) {
              if (!cancelled && tm) setTtsManifest(tm);
            })
            .catch(function () {});
        }
      })
      .catch(function (err) {
        if (!cancelled) {
          setError(String(err));
          setLoading(false);
        }
      });

    return function () {
      cancelled = true;
      stopAllAudio();
    };
  }, [bookSummary.id]);

  // Load active chapter
  useEffect(function () {
    if (!manifest) return;
    var cancelled = false;
    setLoading(true);
    setError('');
    setCard(null);
    setSelectedWordId('');
    setAiLiteral(null);
    lastTappedSentIdRef.current = '';

    fetchChapterData(bookSummary.id, chapterIndex)
      .then(function (data) {
        if (cancelled) return;
        setChapter(data);
        setCurrentPage(0);
        setLoading(false);
        setTimeout(function () {
          recalcPagination(pendingEndJumpRef.current);
          pendingEndJumpRef.current = false;
          var sents = collectChapterSentences();
          if (autoContinueAudioRef.current) {
            autoContinueAudioRef.current = false;
            if (sents.length > 0) {
              playAudiobookAtSentenceIndex(0);
            } else {
              stopAllAudio();
            }
          }
        }, 70);
      })
      .catch(function (err) {
        if (!cancelled) {
          setError(String(err));
          setLoading(false);
        }
      });

    return function () {
      cancelled = true;
    };
  }, [manifest, chapterIndex]);

  // Recalculate pages when typography/layout settings change
  useEffect(function () {
    if (!chapter) return;
    var t = setTimeout(function () {
      recalcPagination(false);
      collectChapterSentences();
    }, 60);
    return function () {
      clearTimeout(t);
    };
  }, [
    settings.fontSizePx,
    settings.lineHeight,
    settings.marginPx,
    settings.fontId,
    settings.interlinear,
    hasAudio,
  ]);

  // Apply crisp monochrome highlight to the tapped <w> word
  useEffect(function () {
    var ct = contentRef.current;
    if (!ct) return;
    var wNodes = ct.getElementsByTagName('w');
    for (var i = 0; i < wNodes.length; i++) {
      if (hasClass(wNodes[i], 'be-selected-word')) {
        removeClassFromEl(wNodes[i], 'be-selected-word');
      }
    }
    if (selectedWordId) {
      var targetW = document.getElementById(selectedWordId);
      if (targetW) addClassToEl(targetW, 'be-selected-word');
    }
  }, [selectedWordId, chapter]);

  // Apply crisp monochrome highlight to the active spoken sentence & auto-turn page
  useEffect(function () {
    var ct = contentRef.current;
    if (!ct) return;
    var spans = ct.getElementsByTagName('span');
    for (var i = 0; i < spans.length; i++) {
      if (hasClass(spans[i], 'reading-active')) {
        removeClassFromEl(spans[i], 'reading-active');
      }
    }
    if (!activeSentenceId) return;
    var targetEl = document.getElementById(activeSentenceId);
    if (targetEl) {
      addClassToEl(targetEl, 'reading-active');
      var offsetTop = targetEl.offsetTop || 0;
      var sh = Math.max(1, stepHeightRef.current);
      var tp = Math.max(1, totalPagesRef.current);
      var targetPage = Math.max(0, Math.min(tp - 1, Math.floor(offsetTop / sh)));
      if (targetPage !== currentPageRef.current) {
        setCurrentPage(targetPage);
        persistProgress(chapterIndexRef.current, targetPage, tp);
      }
    }
  }, [activeSentenceId]);

  function maybeAutoRefresh() {
    turnCounterRef.current += 1;
    var every = settings.fullRefreshEvery || 0;
    if (every > 0 && turnCounterRef.current % every === 0) {
      triggerGhostClearFlash();
    }
  }

  function handleNextPage() {
    var now = Date.now();
    if (now - lastTurnTsRef.current < 280) return;
    lastTurnTsRef.current = now;
    setCard(null);
    setSelectedWordId('');
    setAiLiteral(null);

    if (currentPage + 1 < totalPages) {
      var nextP = currentPage + 1;
      setCurrentPage(nextP);
      persistProgress(chapterIndex, nextP, totalPages);
      maybeAutoRefresh();
    } else if (manifest && manifest.spine && chapterIndex + 1 < manifest.spine.length) {
      var nextCh = chapterIndex + 1;
      pendingEndJumpRef.current = false;
      setChapterIndex(nextCh);
      persistProgress(nextCh, 0, 1);
      maybeAutoRefresh();
    }
  }

  function handlePrevPage() {
    var now = Date.now();
    if (now - lastTurnTsRef.current < 280) return;
    lastTurnTsRef.current = now;
    setCard(null);
    setSelectedWordId('');
    setAiLiteral(null);

    if (currentPage > 0) {
      var prevP = currentPage - 1;
      setCurrentPage(prevP);
      persistProgress(chapterIndex, prevP, totalPages);
      maybeAutoRefresh();
    } else if (chapterIndex > 0) {
      var prevCh = chapterIndex - 1;
      pendingEndJumpRef.current = true;
      setChapterIndex(prevCh);
      maybeAutoRefresh();
    }
  }

  function stopAllAudio() {
    if (pollTimerRef.current) {
      clearInterval(pollTimerRef.current);
      pollTimerRef.current = null;
    }
    if (htmlAudioRef.current) {
      try {
        htmlAudioRef.current.pause();
        htmlAudioRef.current.currentTime = 0;
      } catch (_) {}
    }
    stopNativeAudio().catch(function () {});
    setAudioState('idle');
    setAudioLabel('');
    setActiveSentenceId('');
    activeSentIdxRef.current = -1;
    activeTrackIdRef.current = null;
  }

  /**
   * Mirrors bilingual-reader's startAudiobookSyncLoop:
   * advances sentence highlight in real time as elapsedSec crosses each sentence's `s` timestamp,
   * switches tracks seamlessly, and auto-advances chapters at chapter end.
   */
  function handleAudioTick(elapsedSec) {
    var sentences = chapterSentencesRef.current;
    if (!sentences || sentences.length === 0) return;
    var curIdx = activeSentIdxRef.current;
    var curTrack = activeTrackIdRef.current;
    if (curIdx < 0 || curIdx >= sentences.length) return;

    var curSent = sentences[curIdx];
    var curTiming = curSent ? getTimingForSentenceId(curSent.id) : null;

    // 1. Advance to the latest sentence whose start time `s` we have reached on this track
    var bestIdx = curIdx;
    for (var j = curIdx + 1; j < sentences.length; j++) {
      var tj = getTimingForSentenceId(sentences[j].id);
      if (!tj) continue;
      if (Number(tj.t) !== Number(curTrack)) break;
      if (elapsedSec >= Number(tj.s) - 0.12) {
        bestIdx = j;
      } else {
        break;
      }
    }

    if (bestIdx !== curIdx) {
      activeSentIdxRef.current = bestIdx;
      setActiveSentenceId(sentences[bestIdx].id);
      setAudioLabel('Sent ' + (bestIdx + 1) + '/' + sentences.length);
      return;
    }

    // 2. If current sentence ended and next sentence is on a different track, switch tracks
    if (curTiming && elapsedSec >= Number(curTiming.e) + 0.15) {
      var nextSyncedIdx = -1;
      for (var k = curIdx + 1; k < sentences.length; k++) {
        if (getTimingForSentenceId(sentences[k].id)) {
          nextSyncedIdx = k;
          break;
        }
      }
      if (nextSyncedIdx !== -1) {
        var nextTiming = getTimingForSentenceId(sentences[nextSyncedIdx].id);
        if (nextTiming && Number(nextTiming.t) !== Number(curTrack)) {
          playAudiobookAtSentenceIndex(nextSyncedIdx);
          return;
        }
      } else if (elapsedSec >= Number(curTiming.e) + 0.45) {
        // 3. Reached the end of this chapter's audio -> seamlessly advance chapter
        var man = manifestRef.current;
        if (man && man.spine && chapterIndexRef.current + 1 < man.spine.length) {
          stopAllAudio();
          autoContinueAudioRef.current = true;
          var nextCh = chapterIndexRef.current + 1;
          setChapterIndex(nextCh);
          persistProgress(nextCh, 0, 1);
        } else {
          stopAllAudio();
        }
      }
    }
  }

  function playTrackFile(bundlePath, label, trackIdForSync, startSec) {
    if (pollTimerRef.current) {
      clearInterval(pollTimerRef.current);
      pollTimerRef.current = null;
    }
    if (htmlAudioRef.current) {
      try { htmlAudioRef.current.pause(); } catch (_) {}
    }
    setAudioState('loading');
    setAudioLabel(label || 'Playing...');
    var seekSec = Math.max(0, Number(startSec || 0));

    if (supportsHtml5Audio() && htmlAudioRef.current) {
      var el = htmlAudioRef.current;
      el.src = '/api/books/' + encodeURIComponent(bookSummary.id) + '/bundle/' + bundlePath;
      el.onloadedmetadata = function () {
        if (seekSec > 0) {
          try { el.currentTime = seekSec; } catch (_) {}
        }
      };
      el.ontimeupdate = function () {
        if (trackIdForSync !== null && trackIdForSync !== undefined) {
          handleAudioTick(el.currentTime || 0);
        }
      };
      el.onended = function () {
        setAudioState('idle');
      };
      el.onerror = function () {
        setAudioState('idle');
        setAudioLabel('Audio error');
      };
      var p = el.play();
      setAudioState('playing');
      if (p && typeof p.catch === 'function') {
        p.catch(function (err) {
          setAudioState('idle');
          setAudioLabel(String(err));
        });
      }
      return;
    }

    // Kindle native pure-Go MP3 -> GStreamer 1.0 mixersink
    playNativeAudio(bookSummary.id, bundlePath, trackIdForSync, seekSec)
      .then(function (res) {
        if (!res || !res.ok) {
          setAudioState('idle');
          setAudioLabel((res && res.error) || 'Connect Bluetooth audio');
          return;
        }
        setAudioState('playing');
        pollTimerRef.current = setInterval(function () {
          getNativeAudioStatus()
            .then(function (st) {
              if (!st) return;
              if (st.playing) {
                if (trackIdForSync !== null && trackIdForSync !== undefined) {
                  // Slight 0.25s preroll compensation for GStreamer + Bluetooth A2DP buffer
                  var adjElapsed = Math.max(seekSec, (st.elapsed || 0) - 0.25);
                  handleAudioTick(adjElapsed);
                }
              } else {
                clearInterval(pollTimerRef.current);
                pollTimerRef.current = null;
                setAudioState('idle');
                setAudioLabel(st.error ? 'Audio: ' + st.error : '');
              }
            })
            .catch(function () {});
        }, 350);
      })
      .catch(function (err) {
        setAudioState('idle');
        setAudioLabel(String(err));
      });
  }

  function findStartSentenceIndexForCurrentPage() {
    var sentences = chapterSentencesRef.current;
    if (!sentences || sentences.length === 0) {
      sentences = collectChapterSentences();
    }
    if (!sentences || sentences.length === 0) return -1;

    // 1. If user tapped a specific sentence recently, start there
    if (lastTappedSentIdRef.current) {
      for (var t = 0; t < sentences.length; t++) {
        if (sentences[t].id === lastTappedSentIdRef.current && getTimingForSentenceId(sentences[t].id)) {
          return t;
        }
      }
    }

    // 2. Otherwise start from the first synced sentence visible on the current E-Ink page
    var pageTopY = currentPageRef.current * stepHeightRef.current - 30;
    for (var i = 0; i < sentences.length; i++) {
      var el = sentences[i].el;
      var top = el ? (el.offsetTop || 0) : 0;
      if (top >= pageTopY && getTimingForSentenceId(sentences[i].id)) {
        return i;
      }
    }

    // 3. Fallback: first synced sentence in this chapter
    for (var k = 0; k < sentences.length; k++) {
      if (getTimingForSentenceId(sentences[k].id)) return k;
    }
    return -1;
  }

  function playAudiobookAtSentenceIndex(startIdx) {
    var sentences = chapterSentencesRef.current;
    if (!sentences || sentences.length === 0) {
      sentences = collectChapterSentences();
    }
    if (!sentences || sentences.length === 0) {
      setAudioLabel('No sentences in chapter');
      return;
    }

    // Find nearest synced sentence at or after startIdx
    var targetIdx = -1;
    var timing = null;
    for (var i = Math.max(0, startIdx); i < sentences.length; i++) {
      var cand = getTimingForSentenceId(sentences[i].id);
      if (cand) {
        targetIdx = i;
        timing = cand;
        break;
      }
    }

    if (targetIdx === -1 || !timing) {
      setAudioLabel('No synced audio for this chapter');
      return;
    }

    var track = findTrackById(timing.t);
    if (!track || !track.file) {
      setAudioLabel('Audio track not found');
      return;
    }

    activeSentIdxRef.current = targetIdx;
    activeTrackIdRef.current = timing.t;
    setActiveSentenceId(sentences[targetIdx].id);
    playTrackFile(
      track.file,
      'Sent ' + (targetIdx + 1) + '/' + sentences.length,
      timing.t,
      Number(timing.s || 0)
    );
  }

  function handleAudioPlayPause() {
    if (audioState === 'playing' || audioState === 'loading') {
      stopAllAudio();
      return;
    }
    if (hasAudiobook) {
      var idx = findStartSentenceIndexForCurrentPage();
      if (idx >= 0) {
        playAudiobookAtSentenceIndex(idx);
      } else {
        setAudioLabel('No synced sentences in this chapter');
      }
    } else if (hasTtsCache) {
      var clips = ttsManifest.clips;
      var cIdx = Math.max(0, Math.min(clips.length - 1, ttsClipIdxRef.current));
      var clip = clips[cIdx];
      if (clip && clip.file) {
        if (clip.sentenceId) setActiveSentenceId(clip.sentenceId);
        playTrackFile('audio/' + clip.file, 'TTS ' + (cIdx + 1) + '/' + clips.length, null, 0);
      }
    }
  }

  function handleAudioStep(delta) {
    if (hasAudiobook) {
      var sentences = chapterSentencesRef.current;
      if (!sentences || sentences.length === 0) sentences = collectChapterSentences();
      var baseIdx = activeSentIdxRef.current >= 0 ? activeSentIdxRef.current : findStartSentenceIndexForCurrentPage();
      var nextIdx = Math.max(0, Math.min(sentences.length - 1, baseIdx + delta));
      // Walk in direction of delta if that sentence isn't synced
      while (nextIdx >= 0 && nextIdx < sentences.length && !getTimingForSentenceId(sentences[nextIdx].id)) {
        nextIdx += (delta >= 0 ? 1 : -1);
      }
      if (nextIdx >= 0 && nextIdx < sentences.length) {
        playAudiobookAtSentenceIndex(nextIdx);
      }
    } else if (hasTtsCache) {
      var clips = ttsManifest.clips;
      ttsClipIdxRef.current = Math.max(0, Math.min(clips.length - 1, ttsClipIdxRef.current + delta));
      var clip = clips[ttsClipIdxRef.current];
      if (clip && clip.file) {
        if (clip.sentenceId) setActiveSentenceId(clip.sentenceId);
        playTrackFile('audio/' + clip.file, 'TTS ' + (ttsClipIdxRef.current + 1) + '/' + clips.length, null, 0);
      }
    }
  }

  function handleViewportClick(e) {
    var target = e.target;
    var root = contentRef.current;
    if (!target || !root) return;

    // 1. In-situ Footnote link click
    var fnLink = findAncestor(target, root, function (el) {
      if (el.tagName && el.tagName.toLowerCase() === 'a') {
        if (el.getAttribute('data-footnote') || hasClass(el, 'footnote-ref') || hasClass(el, '_idFootnoteLink')) {
          return true;
        }
      }
      return false;
    });
    if (fnLink) {
      e.preventDefault();
      e.stopPropagation();
      var fnText = fnLink.getAttribute('data-footnote') || '';
      if (!fnText) {
        var href = fnLink.getAttribute('href') || '';
        var hashIdx = href.indexOf('#');
        if (hashIdx !== -1) {
          var fnTarget = document.getElementById(href.slice(hashIdx + 1));
          if (fnTarget) fnText = fnTarget.textContent || '';
        }
      }
      setAiLiteral(null);
      setSelectedWordId('');
      setCard({
        mode: 'footnote',
        html: escapeHtml(fnText || '(Footnote content not found)').replace(/\n/g, '<br/>'),
        isAi: false,
        targetRtl: isRtl,
      });
      return;
    }

    // 2. Bilingual sentence / word tap (<w> or span.src)
    var wordEl = findAncestor(target, root, function (el) {
      return el.tagName && el.tagName.toLowerCase() === 'w';
    });
    var srcEl = findAncestor(target, root, function (el) {
      return hasClass(el, 'src') && el.id && el.id.indexOf('src_') === 0;
    });

    if (srcEl) {
      e.stopPropagation();
      lastTappedSentIdRef.current = srcEl.id;
      var trgId = 'trg_' + srcEl.id.slice(4);
      var trgEl = document.getElementById(trgId);
      var isAi = Boolean(
        trgEl && (trgEl.getAttribute('data-translation-type') === 'ai' || hasClass(trgEl, 'ai-trans'))
      );
      var trgLang = (trgEl && trgEl.getAttribute('lang')) || (chapter && chapter.targetLang) || 'en';
      var wordText = wordEl ? cleanWordToken(wordEl.textContent || '') : '';
      var wordId = wordEl ? (wordEl.id || '') : '';
      var wordLemma = wordEl ? (wordEl.getAttribute('data-l') || '') : '';
      var initialHtml = trgEl
        ? buildHighlightedTranslationHtml(trgEl, [])
        : escapeHtml('(No inline translation found for this sentence)');

      setSelectedWordId(wordId);
      setAiLiteral(null);
      setCard({
        mode: 'translation',
        srcId: srcEl.id,
        sourceText: (srcEl.textContent || '').trim(),
        translationText: trgEl ? (trgEl.textContent || '').trim() : '',
        html: initialHtml,
        isAi: isAi,
        targetRtl: isRtlLanguageCode(trgLang),
        wordText: wordText,
        wordId: wordId,
        wordLemma: wordLemma,
        srcLang: (srcEl.getAttribute('lang')) || (chapter && chapter.sourceLang) || 'de',
        trgLang: trgLang,
      });

      if (wordId && manifest && manifest.hasWordMappings && trgEl) {
        queryWordAlign(bookSummary.id, wordId)
          .then(function (res) {
            var matches = (res && res.matches) || [];
            if (matches.length > 0) {
              var hlHtml = buildHighlightedTranslationHtml(trgEl, matches);
              setCard(function (prev) {
                if (!prev || prev.wordId !== wordId) return prev;
                var next = {};
                for (var k in prev) next[k] = prev[k];
                next.html = hlHtml;
                return next;
              });
            }
          })
          .catch(function () {});
      }
      return;
    }

    // 3. Margin tap zones for quick page turning
    var vp = viewportRef.current;
    if (vp) {
      var rect = vp.getBoundingClientRect();
      var relX = (e.clientX - rect.left) / Math.max(1, rect.width);
      if (relX < 0.28) {
        if (isRtl) handleNextPage(); else handlePrevPage();
      } else if (relX > 0.72) {
        if (isRtl) handlePrevPage(); else handleNextPage();
      }
    }
  }

  function isCurrentWordStarred() {
    var activeWord = (wordAnalysisTarget && wordAnalysisTarget.word) || (card && card.wordText);
    if (!activeWord) return false;
    var key = activeWord.toLowerCase();
    for (var i = 0; i < wordHistory.length; i++) {
      if (wordHistory[i].wordLower === key && wordHistory[i].bookId === bookSummary.id) {
        return true;
      }
    }
    return false;
  }

  function handleToggleStar() {
    var activeWord = (wordAnalysisTarget && wordAnalysisTarget.word) || (card && card.wordText);
    if (!activeWord || !onSaveWordItem) return;
    onSaveWordItem({
      id: bookSummary.id + '_' + activeWord.toLowerCase(),
      bookId: bookSummary.id,
      bookTitle: bookSummary.title,
      chapterTitle: (chapter && chapter.title) || '',
      word: activeWord,
      wordLower: activeWord.toLowerCase(),
      lemma: (wordAnalysisTarget && wordAnalysisTarget.lemma) || (card && card.wordLemma) || '',
      sentence: (wordAnalysisTarget && wordAnalysisTarget.sentence) || (card && card.sourceText) || '',
      translation: (wordAnalysisTarget && wordAnalysisTarget.translation) || (card && card.translationText) || '',
      definition: '',
      srcLang: (wordAnalysisTarget && wordAnalysisTarget.srcLang) || (card && card.srcLang) || '',
      trgLang: (wordAnalysisTarget && wordAnalysisTarget.trgLang) || (card && card.trgLang) || '',
      createdAt: Date.now(),
    });
  }

  function handleOpenWordAnalysis(initialTab) {
    if (!card || !card.wordText) return;
    setWordAnalysisTab(initialTab || 'ai');
    setWordAnalysisTarget({
      bookId: bookSummary.id,
      srcId: card.srcId || '',
      word: card.wordText,
      lemma: card.wordLemma || '',
      sentence: card.sourceText || '',
      translation: card.translationText || '',
      srcLang: card.srcLang || 'de',
      trgLang: card.trgLang || 'en',
    });
  }

  function handleRequestAiLiteral() {
    if (!card || !card.sourceText) return;
    setAiLiteral({ loading: true, text: '', error: '' });
    requestAiTranslate({
      sentence: card.sourceText,
      word: card.wordText || '',
      srcLang: card.srcLang || '',
      tgtLang: card.trgLang || 'en',
    })
      .then(function (res) {
        if (res && res.ok) {
          setAiLiteral({ loading: false, text: res.translation || '', error: '' });
        } else {
          setAiLiteral({ loading: false, text: '', error: (res && res.error) || 'AI translation failed' });
        }
      })
      .catch(function (err) {
        setAiLiteral({ loading: false, text: '', error: String(err) });
      });
  }

  var fontCss = getFontCss(settings.fontId, isRtl);
  var translateYpx = currentPage * stepHeight;

  return (
    <div className={'be-reader-root' + (settings.interlinear ? ' be-interlinear' : '')}>
      {isFlashing && <div className="be-eink-flash-overlay" />}

      {/* Compact Top Bar */}
      <div className="be-reader-topbar">
        <table className="be-topbar-table">
          <tbody>
            <tr>
              <td style={{ width: '24%', textAlign: 'left' }}>
                <button
                  type="button"
                  className="eink-btn-sm"
                  onClick={function () {
                    stopAllAudio();
                    onBackToLibrary();
                  }}
                >
                  &lt; Library
                </button>
              </td>
              <td style={{ width: '40%', textAlign: 'center' }} className="be-reader-chtitle">
                {(chapter && chapter.title) || (manifest && manifest.title) || bookSummary.title}
              </td>
              <td style={{ width: '36%', textAlign: 'right' }}>
                <button type="button" className="eink-btn-sm" onClick={function () { setIsTocOpen(true); }}>
                  TOC
                </button>
                <button type="button" className="eink-btn-sm" onClick={function () { setIsSettingsOpen(true); }}>
                  Settings
                </button>
                <button type="button" className="eink-btn-sm" onClick={onOpenWordHistory}>
                  Words
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      {/* Discrete Paginated Chapter Viewport */}
      <div
        ref={viewportRef}
        className={'be-reader-viewport' + (hasAudio ? ' has-audio-strip' : '')}
        onClick={handleViewportClick}
      >
        {loading ? (
          <div className="be-loading-msg">Loading chapter...</div>
        ) : error ? (
          <div className="be-loading-msg">Error: {error}</div>
        ) : (
          <div
            ref={contentRef}
            className="be-reader-content"
            dir={isRtl ? 'rtl' : 'ltr'}
            style={{
              fontFamily: fontCss,
              fontSize: settings.fontSizePx + 'px',
              lineHeight: settings.lineHeight,
              paddingLeft: settings.marginPx + 'px',
              paddingRight: settings.marginPx + 'px',
              transform: 'translateY(-' + translateYpx + 'px)',
              WebkitTransform: 'translateY(-' + translateYpx + 'px)',
            }}
            dangerouslySetInnerHTML={{ __html: (chapter && chapter.bodyHtml) || '' }}
          />
        )}
      </div>

      <audio ref={htmlAudioRef} preload="none" style={{ display: 'none' }} />

      {/* Persistent Bottom Navigation + Synced Audiobook/TTS Bar */}
      <TtsAudioBar
        isRtl={isRtl}
        currentPage={currentPage}
        totalPages={totalPages}
        chapterIndex={chapterIndex}
        totalChapters={(manifest && manifest.spine && manifest.spine.length) || 1}
        onPrevPage={handlePrevPage}
        onNextPage={handleNextPage}
        hasAudio={hasAudio}
        audioMode={audioMode}
        audioState={audioState}
        audioLabel={audioLabel}
        onAudioPlayPause={handleAudioPlayPause}
        onAudioStop={stopAllAudio}
        onAudioPrev={function () { handleAudioStep(-1); }}
        onAudioNext={function () { handleAudioStep(1); }}
      />

      {/* Floating Translation / Footnote Card */}
      <FloatingTranslationCard
        card={card}
        aiLiteral={aiLiteral}
        isStarred={isCurrentWordStarred()}
        onOpenAccount={props.onOpenAccount}
        onClose={function () {
          setCard(null);
          setAiLiteral(null);
          if (!wordAnalysisTarget) setSelectedWordId('');
        }}
        onToggleStar={handleToggleStar}
        onOpenWordAnalysis={handleOpenWordAnalysis}
        onRequestAiLiteral={handleRequestAiLiteral}
      />

      {/* Full 5-Tab Word Analysis Pane */}
      <WordAnalysisPane
        target={wordAnalysisTarget}
        initialTab={wordAnalysisTab}
        isStarred={isCurrentWordStarred()}
        dictVersion={props.dictVersion}
        onToggleStar={handleToggleStar}
        onOpenAccount={props.onOpenAccount}
        onOpenDictionaries={props.onOpenDictionaries}
        onClose={function () {
          setWordAnalysisTarget(null);
          if (!card) setSelectedWordId('');
        }}
        onJumpToChapter={function (idx) {
          pendingEndJumpRef.current = false;
          setChapterIndex(idx);
          persistProgress(idx, 0, 1);
        }}
      />

      {/* TOC Drawer */}
      <TocDrawer
        isOpen={isTocOpen}
        toc={(manifest && manifest.toc) || []}
        currentChapterIndex={chapterIndex}
        onClose={function () { setIsTocOpen(false); }}
        onSelectChapter={function (idx) {
          pendingEndJumpRef.current = false;
          setChapterIndex(idx);
          persistProgress(idx, 0, 1);
        }}
      />

      {/* Reader Settings Modal */}
      <ReaderSettingsModal
        isOpen={isSettingsOpen}
        settings={settings}
        authStatus={props.authStatus}
        onOpenAccount={function () {
          setIsSettingsOpen(false);
          if (props.onOpenAccount) props.onOpenAccount();
        }}
        onOpenDictionaries={function () {
          setIsSettingsOpen(false);
          if (props.onOpenDictionaries) {
            props.onOpenDictionaries(
              (manifest && manifest.language) || bookSummary.language || '',
              'en'
            );
          }
        }}
        onClose={function () { setIsSettingsOpen(false); }}
        onUpdateSetting={onUpdateSetting}
        onManualRefresh={triggerGhostClearFlash}
      />
    </div>
  );
}
