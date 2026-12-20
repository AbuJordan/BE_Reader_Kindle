import React, { useState, useEffect, useRef } from 'react';
import {
  fetchAuthStatus,
  startDeviceAuth,
  pollDeviceAuth,
  loginWithEmail,
  logoutAccount,
} from '../services/KindleBridge';

export function formatCreditUsd(amount) {
  var num = Number(amount);
  if (!isFinite(num) || num <= 0) return '$0.00';
  if (num < 0.01 && num >= 0.0005) {
    return '$' + num.toFixed(3);
  }
  return '$' + num.toFixed(2);
}

export default function AccountModal(props) {
  var isOpen = Boolean(props.isOpen);
  var authStatus = props.authStatus || null;
  var settings = props.settings || {};
  var onUpdateSetting = props.onUpdateSetting;
  var onAuthChanged = props.onAuthChanged;
  var onClose = props.onClose;
  var initialMode = props.initialMode || 'qr';

  var _mode = useState(initialMode); // 'qr' | 'email' | 'byok'
  var mode = _mode[0];
  var setMode = _mode[1];

  var _byokDraft = useState('');
  var byokDraft = _byokDraft[0];
  var setByokDraft = _byokDraft[1];

  var _byokMsg = useState('');
  var byokMsg = _byokMsg[0];
  var setByokMsg = _byokMsg[1];

  var _pairing = useState(null); // { user_code, verify_url, qr_url, interval }
  var pairing = _pairing[0];
  var setPairing = _pairing[1];

  var _qrLoading = useState(false);
  var qrLoading = _qrLoading[0];
  var setQrLoading = _qrLoading[1];

  var _qrStatusText = useState('');
  var qrStatusText = _qrStatusText[0];
  var setQrStatusText = _qrStatusText[1];

  var _error = useState('');
  var error = _error[0];
  var setError = _error[1];

  var _email = useState('');
  var email = _email[0];
  var setEmail = _email[1];

  var _password = useState('');
  var password = _password[0];
  var setPassword = _password[1];

  var _submitting = useState(false);
  var submitting = _submitting[0];
  var setSubmitting = _submitting[1];

  var _refreshingBal = useState(false);
  var refreshingBal = _refreshingBal[0];
  var setRefreshingBal = _refreshingBal[1];

  var _showTopUpQr = useState(false);
  var showTopUpQr = _showTopUpQr[0];
  var setShowTopUpQr = _showTopUpQr[1];

  var pollTimerRef = useRef(null);
  var isAuthenticated = Boolean(authStatus && authStatus.authenticated && authStatus.user);

  function clearPollTimer() {
    if (pollTimerRef.current) {
      clearInterval(pollTimerRef.current);
      pollTimerRef.current = null;
    }
  }

  function beginQrPairing() {
    clearPollTimer();
    setQrLoading(true);
    setError('');
    setPairing(null);
    setQrStatusText('Contacting Bilingual Edition server...');
    startDeviceAuth()
      .then(function (res) {
        setQrLoading(false);
        if (!res || !res.ok || !res.user_code) {
          setError((res && res.error) || 'Could not start QR sign-in. Check Wi-Fi.');
          setQrStatusText('');
          return;
        }
        setPairing(res);
        setQrStatusText('Waiting for approval on your phone...');
        var intervalMs = Math.max(2500, (res.interval || 3) * 1000);
        pollTimerRef.current = setInterval(function () {
          pollDeviceAuth()
            .then(function (p) {
              if (!p) return;
              if (p.status === 'approved') {
                clearPollTimer();
                setPairing(null);
                setQrStatusText('Signed in!');
                fetchAuthStatus(true)
                  .then(function (fresh) {
                    if (onAuthChanged) onAuthChanged(fresh);
                  })
                  .catch(function () {});
              } else if (p.status === 'expired') {
                clearPollTimer();
                setQrStatusText('Code expired. Tap Refresh Code below.');
              }
            })
            .catch(function () {});
        }, intervalMs);
      })
      .catch(function (err) {
        setQrLoading(false);
        setError(String(err.message || err) + ' (Make sure Kindle Wi-Fi is turned on.)');
        setQrStatusText('');
      });
  }

  useEffect(function () {
    if (isOpen) {
      setMode(initialMode || 'qr');
      setByokDraft('');
      setByokMsg('');
    }
  }, [isOpen, initialMode]);

  useEffect(function () {
    if (!isOpen) {
      clearPollTimer();
      setShowTopUpQr(false);
      return;
    }
    setError('');
    if (isAuthenticated) {
      clearPollTimer();
      // Silently refresh balance when opening account sheet
      setRefreshingBal(true);
      fetchAuthStatus(true)
        .then(function (fresh) {
          setRefreshingBal(false);
          if (onAuthChanged) onAuthChanged(fresh);
        })
        .catch(function () {
          setRefreshingBal(false);
        });
    } else if (mode === 'qr') {
      beginQrPairing();
    } else {
      clearPollTimer();
    }
    return function () {
      clearPollTimer();
    };
  }, [isOpen, isAuthenticated, mode]);

  if (!isOpen) return null;

  var savedByokKey = String(settings.openRouterApiKey || '').trim();
  var byokMaskedLabel = savedByokKey
    ? (savedByokKey.length <= 10 ? 'Saved' : savedByokKey.slice(0, 6) + '...' + savedByokKey.slice(savedByokKey.length - 4))
    : ((authStatus && authStatus.byokMasked) || '');

  function handleSaveByokKey(e) {
    if (e && e.preventDefault) e.preventDefault();
    var trimmed = String(byokDraft || '').trim();
    if (!trimmed) {
      setByokMsg('Paste an OpenRouter API key (sk-or-v1-...) first.');
      return;
    }
    if (onUpdateSetting) onUpdateSetting('openRouterApiKey', trimmed);
    setByokDraft('');
    setByokMsg('Saved! AI features will now use your OpenRouter API key.');
    setTimeout(function () {
      fetchAuthStatus(false)
        .then(function (fresh) {
          if (onAuthChanged) onAuthChanged(fresh);
        })
        .catch(function () {});
    }, 300);
  }

  function handleClearByokKey() {
    if (onUpdateSetting) onUpdateSetting('openRouterApiKey', '');
    setByokDraft('');
    setByokMsg('Cleared custom OpenRouter key.');
    setTimeout(function () {
      fetchAuthStatus(false)
        .then(function (fresh) {
          if (onAuthChanged) onAuthChanged(fresh);
        })
        .catch(function () {});
    }, 300);
  }

  function handleEmailLogin(e) {
    if (e && e.preventDefault) e.preventDefault();
    if (!email.trim() || !password) {
      setError('Enter both email and password.');
      return;
    }
    setSubmitting(true);
    setError('');
    loginWithEmail(email.trim(), password)
      .then(function (res) {
        setSubmitting(false);
        if (!res || !res.ok) {
          setError((res && res.error) || 'Sign-in failed.');
          return;
        }
        setPassword('');
        fetchAuthStatus(true)
          .then(function (fresh) {
            if (onAuthChanged) onAuthChanged(fresh);
          })
          .catch(function () {});
      })
      .catch(function (err) {
        setSubmitting(false);
        setError(String(err.message || err));
      });
  }

  function handleRefreshBalance() {
    setRefreshingBal(true);
    setError('');
    fetchAuthStatus(true)
      .then(function (fresh) {
        setRefreshingBal(false);
        if (onAuthChanged) onAuthChanged(fresh);
      })
      .catch(function (err) {
        setRefreshingBal(false);
        setError(String(err.message || err));
      });
  }

  function handleLogout() {
    setSubmitting(true);
    logoutAccount()
      .then(function () {
        setSubmitting(false);
        setShowTopUpQr(false);
        fetchAuthStatus(false)
          .then(function (fresh) {
            if (onAuthChanged) onAuthChanged(fresh);
          })
          .catch(function () {});
      })
      .catch(function () {
        setSubmitting(false);
      });
  }

  var credit = authStatus && authStatus.aiCredit;
  var balanceLabel = credit ? formatCreditUsd(credit.balance_usd) : (refreshingBal ? 'Checking...' : '—');

  return (
    <div
      className="be-modal-overlay"
      onClick={function (e) {
        if (e.target === e.currentTarget && onClose) onClose();
      }}
    >
      <div className="be-modal-panel">
        <div className="be-modal-header">
          <button type="button" className="eink-btn eink-btn-sm" onClick={onClose}>
            Close
          </button>
          <div className="be-modal-title">
            {isAuthenticated ? 'Account' : 'Sign In'}
          </div>
        </div>

        <div className="be-modal-scroll">
          {isAuthenticated ? (
            <div>
              <div className="card" style={{ marginBottom: '12px' }}>
                <div style={{ fontWeight: 'bold', fontSize: '1.05em' }}>
                  {(authStatus.user && authStatus.user.full_name) || 'Signed-In Member'}
                </div>
                <div style={{ marginTop: '4px', fontSize: '0.9em' }}>
                  {authStatus.user && authStatus.user.email}
                </div>
              </div>

              <div className="card" style={{ marginBottom: '12px' }}>
                <table style={{ width: '100%', borderCollapse: 'collapse' }}>
                  <tbody>
                    <tr>
                      <td>
                        <div style={{ fontSize: '0.85em', fontWeight: 'bold' }}>AI CREDIT BALANCE</div>
                        <div style={{ fontSize: '1.35em', fontWeight: 'bold', marginTop: '4px' }}>
                          {balanceLabel}
                        </div>
                      </td>
                      <td style={{ textAlign: 'right', verticalAlign: 'middle' }}>
                        <button
                          type="button"
                          className="eink-btn"
                          disabled={refreshingBal}
                          onClick={handleRefreshBalance}
                        >
                          {refreshingBal ? 'Checking...' : 'Refresh'}
                        </button>
                      </td>
                    </tr>
                  </tbody>
                </table>
                <div style={{ marginTop: '8px', fontSize: '0.85em' }}>
                  Word Analysis (AI, Examples, Forms &amp; Follow-up Q&amp;A) uses your Bilingual Edition account credit.
                </div>
                {credit && credit.exhausted && (
                  <div style={{ marginTop: '8px', fontWeight: 'bold' }}>
                    Balance is $0.00. Scan the Top-Up QR below on your phone to add AI Credit.
                  </div>
                )}
              </div>

              {showTopUpQr && (
                <div className="be-qr-box" style={{ marginBottom: '12px' }}>
                  <img
                    src="/api/auth/qr.png?url=https%3A%2F%2Freader.bilingualedition.com"
                    alt="Top up QR"
                    className="be-qr-img"
                  />
                  <div style={{ marginTop: '6px', fontSize: '0.85em' }}>
                    Scan on your phone to open <strong>reader.bilingualedition.com</strong> and add AI credits, then tap <strong>Refresh</strong> above.
                  </div>
                </div>
              )}

              {error && <div className="code-block" style={{ marginBottom: '10px' }}>{error}</div>}

              <div>
                <button
                  type="button"
                  className="eink-btn"
                  style={{ marginRight: '8px' }}
                  onClick={function () { setShowTopUpQr(!showTopUpQr); }}
                >
                  {showTopUpQr ? 'Hide Top-Up QR' : 'Add Credits (Phone QR)'}
                </button>
                <button
                  type="button"
                  className="eink-btn"
                  disabled={submitting}
                  onClick={handleLogout}
                >
                  {submitting ? 'Signing Out...' : 'Sign Out'}
                </button>
              </div>
            </div>
          ) : (
            <div>
              <div style={{ marginBottom: '12px' }}>
                <button
                  type="button"
                  className={'eink-btn' + (mode === 'qr' ? ' active' : '')}
                  style={{ marginRight: '8px', marginBottom: '6px' }}
                  onClick={function () { setMode('qr'); setError(''); }}
                >
                  Scan QR (Google)
                </button>
                <button
                  type="button"
                  className={'eink-btn' + (mode === 'email' ? ' active' : '')}
                  style={{ marginRight: '8px', marginBottom: '6px' }}
                  onClick={function () { clearPollTimer(); setMode('email'); setError(''); }}
                >
                  Email
                </button>
                <button
                  type="button"
                  className={'eink-btn' + (mode === 'byok' ? ' active' : '')}
                  style={{ marginBottom: '6px' }}
                  onClick={function () { clearPollTimer(); setMode('byok'); setError(''); }}
                >
                  OpenRouter Key
                </button>
              </div>

              {error && <div className="code-block" style={{ marginBottom: '10px' }}>{error}</div>}

              {mode === 'qr' ? (
                <div>
                  <div className="be-qr-box">
                    {qrLoading ? (
                      <div style={{ padding: '40px 10px', fontWeight: 'bold' }}>Generating QR code...</div>
                    ) : pairing ? (
                      <div>
                        <img src={pairing.qr_url} alt="Kindle Sign-In QR Code" className="be-qr-img" />
                        <div className="be-qr-code-text">{pairing.user_code}</div>
                        <div style={{ fontSize: '0.88em', marginTop: '6px' }}>
                          Scan with your phone camera, or visit:<br />
                          <strong>reader.bilingualedition.com/link</strong>
                        </div>
                        <div style={{ fontSize: '0.84em', marginTop: '6px' }}>
                          Sign in with Google on your phone (or enter this code in the Bilingual Edition app under Account → Link a Kindle) and tap <strong>Approve</strong>.
                        </div>
                      </div>
                    ) : (
                      <div style={{ padding: '20px 10px' }}>Could not load QR code.</div>
                    )}
                  </div>

                  {qrStatusText && (
                    <div style={{ marginTop: '10px', fontWeight: 'bold', textAlign: 'center', fontSize: '0.9em' }}>
                      {qrStatusText}
                    </div>
                  )}

                  <div style={{ marginTop: '10px', textAlign: 'center' }}>
                    <button
                      type="button"
                      className="eink-btn"
                      disabled={qrLoading}
                      onClick={beginQrPairing}
                    >
                      Refresh Code
                    </button>
                  </div>
                </div>
              ) : mode === 'byok' ? (
                <form onSubmit={handleSaveByokKey}>
                  <div className="card" style={{ marginBottom: '12px' }}>
                    <div className="card-title">Bring Your Own OpenRouter API Key</div>
                    <div style={{ fontSize: '0.88em', marginBottom: '10px' }}>
                      {byokMaskedLabel
                        ? 'Saved key: ' + byokMaskedLabel
                        : 'Optional: paste your own OpenRouter key (sk-or-v1-...) to power AI Word Analysis, Forms, and Follow-up Q&A directly without signing in.'}
                    </div>
                    <input
                      type="text"
                      className="be-eink-input"
                      value={byokDraft}
                      onInput={function (e) { setByokDraft(e.target.value); setByokMsg(''); }}
                      onChange={function (e) { setByokDraft(e.target.value); setByokMsg(''); }}
                      placeholder="sk-or-v1-..."
                    />
                    <div style={{ marginTop: '10px' }}>
                      <button type="submit" className="eink-btn primary" style={{ marginRight: '8px' }}>
                        Save Key
                      </button>
                      {savedByokKey && (
                        <button type="button" className="eink-btn" onClick={handleClearByokKey}>
                          Clear Key
                        </button>
                      )}
                    </div>
                    {byokMsg && (
                      <div style={{ marginTop: '10px', fontWeight: 'bold', fontSize: '0.9em' }}>
                        {byokMsg}
                      </div>
                    )}
                  </div>
                </form>
              ) : (
                <form onSubmit={handleEmailLogin}>
                  <div style={{ marginBottom: '10px' }}>
                    <div style={{ fontWeight: 'bold', fontSize: '0.88em', marginBottom: '4px' }}>Email</div>
                    <input
                      type="text"
                      className="be-eink-input"
                      value={email}
                      onInput={function (e) { setEmail(e.target.value); }}
                      onChange={function (e) { setEmail(e.target.value); }}
                      placeholder="you@example.com"
                    />
                  </div>
                  <div style={{ marginBottom: '12px' }}>
                    <div style={{ fontWeight: 'bold', fontSize: '0.88em', marginBottom: '4px' }}>Password</div>
                    <input
                      type="password"
                      className="be-eink-input"
                      value={password}
                      onInput={function (e) { setPassword(e.target.value); }}
                      onChange={function (e) { setPassword(e.target.value); }}
                      placeholder="Password"
                    />
                  </div>
                  <button type="submit" className="eink-btn primary" disabled={submitting}>
                    {submitting ? 'Signing In...' : 'Sign In'}
                  </button>
                </form>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
