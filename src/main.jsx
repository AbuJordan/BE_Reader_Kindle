import React from 'react';
import { render } from 'preact';
import App from './App';
import './styles/eink.css';

/**
 * Kindle Mesquite (AppleWebKit/534.26+) Fast-Tap Click Synthesizer.
 * On 300-PPI E-Ink touchscreens, tiny 3-15px finger drift between mousedown and mouseup
 * often causes Safari 5.0 WebKit to silently swallow the native `click` event.
 * This synthesizes a reliable click when native click doesn't arrive within 45ms,
 * while deduplicating any late native click so buttons never double-fire.
 */
(function installKindleFastTap() {
  if (typeof document === 'undefined') return;
  var downState = null;
  var lastClickTs = 0;
  var lastSynthTs = 0;
  var pendingTimer = null;

  function isFormInput(el) {
    var cur = el;
    while (cur && cur !== document && cur !== document.body) {
      if (cur.nodeType === 1) {
        var tag = cur.tagName ? cur.tagName.toLowerCase() : '';
        if (tag === 'input' || tag === 'textarea' || tag === 'select' || tag === 'option') {
          return true;
        }
      }
      cur = cur.parentNode;
    }
    return false;
  }

  function findDisabledAncestor(el) {
    var cur = el;
    while (cur && cur !== document && cur !== document.body) {
      if (cur.nodeType === 1 && cur.disabled) return true;
      cur = cur.parentNode;
    }
    return false;
  }

  document.addEventListener('click', function (e) {
    var now = Date.now();
    if (!e._beSynthetic) {
      // Suppress a late native click if we just dispatched a synthetic click for the same tap
      if (lastSynthTs && (now - lastSynthTs < 400)) {
        e.preventDefault();
        e.stopPropagation();
        return;
      }
      lastClickTs = now;
      if (pendingTimer) {
        clearTimeout(pendingTimer);
        pendingTimer = null;
      }
    }
  }, true);

  document.addEventListener('mousedown', function (e) {
    if (e.button && e.button !== 0) return;
    lastSynthTs = 0; // New tap started; never suppress a click from this new tap
    var targetEl = e.target && e.target.nodeType === 3 ? e.target.parentNode : e.target;
    if (!targetEl || targetEl.nodeType !== 1 || isFormInput(targetEl)) {
      downState = null;
      return;
    }
    downState = {
      el: targetEl,
      x: e.clientX || 0,
      y: e.clientY || 0,
      ts: Date.now(),
    };
  }, true);

  document.addEventListener('mouseup', function (e) {
    if (!downState) return;
    var st = downState;
    downState = null;
    var dt = Date.now() - st.ts;
    var upClientX = typeof e.clientX === 'number' ? e.clientX : st.x;
    var upClientY = typeof e.clientY === 'number' ? e.clientY : st.y;
    var upScreenX = typeof e.screenX === 'number' ? e.screenX : 0;
    var upScreenY = typeof e.screenY === 'number' ? e.screenY : 0;
    var dx = Math.abs(upClientX - st.x);
    var dy = Math.abs(upClientY - st.y);
    if (dt > 800 || dx > 45 || dy > 45) return;

    var upTime = Date.now();
    if (pendingTimer) clearTimeout(pendingTimer);
    pendingTimer = setTimeout(function () {
      pendingTimer = null;
      if (lastClickTs >= upTime - 20) return; // native click already fired
      if (!st.el || !document.body.contains(st.el)) return;
      if (findDisabledAncestor(st.el)) return;
      try {
        lastSynthTs = Date.now();
        var evt = document.createEvent('MouseEvents');
        evt.initMouseEvent(
          'click', true, true, window, 1,
          upScreenX, upScreenY,
          upClientX, upClientY,
          false, false, false, false, 0, null
        );
        evt._beSynthetic = true;
        st.el.dispatchEvent(evt);
      } catch (_) {}
    }, 45);
  }, true);
})();

var rootEl = document.getElementById('root');
if (rootEl) {
  rootEl.innerHTML = '';
  render(<App />, rootEl);
}
