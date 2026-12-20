import React from 'react';

/**
 * Persistent E-Ink Bottom Bar:
 * - Page navigation buttons (automatically flipped for RTL Arabic/Hebrew books)
 * - Page X / Y and Chapter N / M readout
 * - Synced Audiobook / Bundled TTS controls (GStreamer 1.0 on Kindle, HTML5 <audio> on Desktop)
 */
export default function TtsAudioBar(props) {
  var isRtl = Boolean(props.isRtl);
  var hasAudio = Boolean(props.hasAudio);
  var audioState = props.audioState || 'idle';
  var audioLabel = props.audioLabel || '';

  var leftLabel = isRtl ? 'Next >' : '< Prev';
  var rightLabel = isRtl ? '< Prev' : 'Next >';
  var onLeftClick = isRtl ? props.onNextPage : props.onPrevPage;
  var onRightClick = isRtl ? props.onPrevPage : props.onNextPage;

  return (
    <div className="be-bottom-bar">
      {hasAudio && (
        <div className="be-audio-strip">
          <span className="be-audio-tag">
            {props.audioMode === 'audiobook' ? 'AUDIOBOOK' : 'TTS'}
          </span>
          <button
            type="button"
            className="eink-btn-sm"
            onClick={props.onAudioPrev}
            disabled={audioState === 'loading'}
          >
            Prev
          </button>
          <button
            type="button"
            className={'eink-btn-sm' + (audioState === 'playing' ? ' primary' : '')}
            onClick={props.onAudioPlayPause}
          >
            {audioState === 'playing' ? 'Pause' : (audioState === 'loading' ? '...' : 'Play')}
          </button>
          <button
            type="button"
            className="eink-btn-sm"
            onClick={props.onAudioStop}
            disabled={audioState === 'idle'}
          >
            Stop
          </button>
          <button
            type="button"
            className="eink-btn-sm"
            onClick={props.onAudioNext}
            disabled={audioState === 'loading'}
          >
            Next
          </button>
          {audioLabel && <span className="be-audio-status">{audioLabel}</span>}
        </div>
      )}

      <table className="be-nav-table">
        <tbody>
          <tr>
            <td style={{ width: '28%', textAlign: 'left' }}>
              <button type="button" className="eink-btn-nav" onClick={onLeftClick}>
                {leftLabel}
              </button>
            </td>
            <td style={{ width: '44%', textAlign: 'center' }} className="be-page-counter">
              Page {props.currentPage + 1} / {Math.max(1, props.totalPages)}
              <span className="be-ch-sub">
                {' '}· Ch {props.chapterIndex + 1}/{Math.max(1, props.totalChapters)}
              </span>
            </td>
            <td style={{ width: '28%', textAlign: 'right' }}>
              <button type="button" className="eink-btn-nav" onClick={onRightClick}>
                {rightLabel}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  );
}
