import React from 'react';
import { FONT_CHOICES } from '../reader/constants';
import { formatCreditUsd } from './AccountModal';

export default function ReaderSettingsModal(props) {
  if (!props.isOpen) return null;
  var s = props.settings;
  var update = props.onUpdateSetting;

  function stepNum(key, delta, minVal, maxVal, precision) {
    var next = Math.max(minVal, Math.min(maxVal, (Number(s[key]) || minVal) + delta));
    if (precision) {
      next = Math.round(next * precision) / precision;
    }
    update(key, next);
  }

  return (
    <div className="be-modal-overlay" onClick={props.onClose}>
      <div
        className="be-modal-panel"
        onClick={function (e) {
          e.stopPropagation();
        }}
      >
        <div className="be-modal-header">
          <span className="be-modal-title">Reader Settings</span>
          <button type="button" className="eink-btn-sm" onClick={props.onClose}>
            Done
          </button>
        </div>

        <div className="be-modal-scroll">
          {/* Account & AI Credit */}
          {props.onOpenAccount && (
            <div className="be-setting-block">
              <div className="be-setting-label">
                Account:{' '}
                {props.authStatus && props.authStatus.authenticated && props.authStatus.user
                  ? props.authStatus.user.email +
                    (props.authStatus.aiCredit ? ' (' + formatCreditUsd(props.authStatus.aiCredit.balance_usd) + ' AI Credit)' : '')
                  : 'Not signed in'}
              </div>
              <button
                type="button"
                className="eink-btn primary"
                onClick={props.onOpenAccount}
              >
                {props.authStatus && props.authStatus.authenticated ? 'Manage Account & Credits' : 'Sign In via Phone QR'}
              </button>
            </div>
          )}

          {/* Font Size Arrow Stepper */}
          <div className="be-setting-block">
            <div className="be-setting-label">Font Size ({s.fontSizePx} px)</div>
            <div className="be-stepper-row">
              <button
                type="button"
                className="eink-btn"
                onClick={function () { stepNum('fontSizePx', -2, 16, 56); }}
              >
                Smaller (-)
              </button>
              <button
                type="button"
                className="eink-btn"
                onClick={function () { stepNum('fontSizePx', 2, 16, 56); }}
              >
                Larger (+)
              </button>
            </div>
          </div>

          {/* Line Height Stepper */}
          <div className="be-setting-block">
            <div className="be-setting-label">Line Spacing ({s.lineHeight})</div>
            <div className="be-stepper-row">
              <button
                type="button"
                className="eink-btn"
                onClick={function () { stepNum('lineHeight', -0.1, 1.2, 2.2, 10); }}
              >
                Tighter (-)
              </button>
              <button
                type="button"
                className="eink-btn"
                onClick={function () { stepNum('lineHeight', 0.1, 1.2, 2.2, 10); }}
              >
                Wider (+)
              </button>
            </div>
          </div>

          {/* Page Margins Stepper */}
          <div className="be-setting-block">
            <div className="be-setting-label">Side Margins ({s.marginPx} px)</div>
            <div className="be-stepper-row">
              <button
                type="button"
                className="eink-btn"
                onClick={function () { stepNum('marginPx', -8, 12, 96); }}
              >
                Narrower (-)
              </button>
              <button
                type="button"
                className="eink-btn"
                onClick={function () { stepNum('marginPx', 8, 12, 96); }}
              >
                Wider (+)
              </button>
            </div>
          </div>

          {/* Font Family */}
          <div className="be-setting-block">
            <div className="be-setting-label">Typeface</div>
            <div>
              {FONT_CHOICES.map(function (fc) {
                return (
                  <button
                    key={fc.id}
                    type="button"
                    className={'eink-btn' + (s.fontId === fc.id ? ' active' : '')}
                    onClick={function () { update('fontId', fc.id); }}
                  >
                    {fc.label}
                  </button>
                );
              })}
            </div>
          </div>

          {/* Display Toggles */}
          <div className="be-setting-block">
            <div className="be-setting-label">Reading Mode</div>
            <div>
              <button
                type="button"
                className={'eink-btn' + (s.interlinear ? ' active' : '')}
                onClick={function () { update('interlinear', !s.interlinear); }}
              >
                Interlinear Translations: {s.interlinear ? 'ON' : 'OFF'}
              </button>
              <button
                type="button"
                className={'eink-btn' + (s.darkMode ? ' active' : '')}
                onClick={function () { update('darkMode', !s.darkMode); }}
              >
                Dark Mode: {s.darkMode ? 'ON' : 'OFF'}
              </button>
            </div>
          </div>

          {/* Text Direction Override */}
          <div className="be-setting-block">
            <div className="be-setting-label">Reading Direction</div>
            <div>
              {['auto', 'ltr', 'rtl'].map(function (dirOpt) {
                return (
                  <button
                    key={dirOpt}
                    type="button"
                    className={'eink-btn' + (s.rtlOverride === dirOpt ? ' active' : '')}
                    onClick={function () { update('rtlOverride', dirOpt); }}
                  >
                    {dirOpt.toUpperCase()}
                  </button>
                );
              })}
            </div>
          </div>

          {/* E-Ink Ghosting Full Refresh */}
          <div className="be-setting-block">
            <div className="be-setting-label">Clear E-Ink Ghosting</div>
            <div>
              {[0, 6, 10].map(function (n) {
                return (
                  <button
                    key={n}
                    type="button"
                    className={'eink-btn' + (s.fullRefreshEvery === n ? ' active' : '')}
                    onClick={function () { update('fullRefreshEvery', n); }}
                  >
                    {n === 0 ? 'Off' : 'Every ' + n + ' pages'}
                  </button>
                );
              })}
              <button
                type="button"
                className="eink-btn"
                onClick={function () {
                  props.onManualRefresh();
                  props.onClose();
                }}
              >
                Refresh Screen Now
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
