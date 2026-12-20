/**
 * ES5 / Safari 5.0 (AppleWebKit 534.26+) safe language detection and DOM helpers
 * ported from bilingual-reader/src/reader/languageUtils.js.
 */

import { LANGUAGE_NAMES, RTL_LANGUAGES } from './constants';

export function isRtlLanguageCode(code) {
  if (!code) return false;
  var shortCode = String(code).toLowerCase().trim().slice(0, 2);
  for (var i = 0; i < RTL_LANGUAGES.length; i++) {
    if (RTL_LANGUAGES[i] === shortCode) return true;
  }
  return false;
}

export function getLangName(code) {
  var key = String(code || '').toLowerCase().trim();
  return LANGUAGE_NAMES[key] || (key ? key.toUpperCase() : '');
}

export function detectTextLanguage(text) {
  if (!text) return 'en';
  if (/[\u0590-\u05FF]/.test(text)) return 'he';
  if (/[\u0600-\u06FF\u0750-\u077F\u08A0-\u08FF]/.test(text)) return 'ar';
  if (/[\u3040-\u309F\u30A0-\u30FF]/.test(text)) return 'ja';
  if (/[\uAC00-\uD7AF\u1100-\u11FF]/.test(text)) return 'ko';
  if (/[\u4E00-\u9FFF]/.test(text)) return 'zh';
  if (/[\u0400-\u04FF]/.test(text)) return 'ru';
  if (/[\u0370-\u03FF]/.test(text)) return 'el';
  if (/[\u0E00-\u0E7F]/.test(text)) return 'th';
  if (/[\u0900-\u097F]/.test(text)) return 'hi';
  return 'en';
}

export function cleanWordToken(word) {
  if (!word) return '';
  return String(word)
    .replace(/^[\s.,;:!?()[\]{}"'«»„“”‘’—–\-]+/, '')
    .replace(/[\s.,;:!?()[\]{}"'«»„“”‘’—–\-]+$/, '')
    .trim();
}

export function escapeHtml(str) {
  return String(str || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

/**
 * Safari 5.0 safe DOM ancestor lookup (replaces Element.prototype.closest).
 */
export function findAncestor(el, stopAt, predicate) {
  var cur = el;
  while (cur && cur !== stopAt && cur !== document) {
    if (cur.nodeType === 1 && predicate(cur)) {
      return cur;
    }
    cur = cur.parentNode;
  }
  return null;
}

export function hasClass(el, className) {
  if (!el || !el.className) return false;
  var cls = ' ' + String(el.className) + ' ';
  return cls.indexOf(' ' + className + ' ') !== -1;
}

/**
 * Renders a target translation span's inner HTML with aligned <w id="t_..."> tokens
 * highlighted in high-contrast monochrome style for E-Ink.
 */
export function buildHighlightedTranslationHtml(trgEl, alignedIdList) {
  if (!trgEl) return '';
  var alignedMap = {};
  if (alignedIdList && alignedIdList.length) {
    for (var i = 0; i < alignedIdList.length; i++) {
      alignedMap[alignedIdList[i]] = true;
    }
  }
  var clone = trgEl.cloneNode(true);
  var wNodes = clone.getElementsByTagName('w');
  for (var j = 0; j < wNodes.length; j++) {
    var wn = wNodes[j];
    if (wn.id && alignedMap[wn.id]) {
      wn.className = (wn.className ? wn.className + ' ' : '') + 'be-hl-word';
    }
  }
  return clone.innerHTML || escapeHtml(clone.textContent || '');
}
