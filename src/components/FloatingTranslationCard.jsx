import React from 'react';

/**
 * High-contrast monochrome E-Ink Translation / Footnote / Word-Define Popup Card.
 * Positioned as a clean bottom sheet so it never clips off narrow or 300-PPI Kindle screens
 * and never triggers awkward scroll jumps in AppleWebKit/534.26+.
 */
export default function FloatingTranslationCard(props) {
  var card = props.card;
  if (!card) return null;

  var isFootnote = card.mode === 'footnote';
  var isAi = Boolean(card.isAi);
  var dictState = props.dictState;
  var isStarred = Boolean(props.isStarred);

  return (
    <div
      className="be-popup-backdrop"
      onClick={function (e) {
        e.stopPropagation();
        props.onClose();
      }}
    >
      <div
        className="be-popup-card"
        onClick={function (e) {
          e.stopPropagation();
        }}
      >
        <div className="be-popup-header">
          <span className="be-popup-label">
            {isFootnote
              ? 'Footnote'
              : (card.wordText ? '"' + card.wordText + '"' : 'Translation')}
          </span>
          <span className="be-popup-badges">
            {!isFootnote && (
              <span className="badge">
                {isAi ? 'AI Fallback' : 'Human Translation'}
              </span>
            )}
            <button
              type="button"
              className="eink-btn-sm"
              onClick={props.onClose}
            >
              Close
            </button>
          </span>
        </div>

        <div
          className="be-popup-body"
          dir={card.targetRtl ? 'rtl' : 'ltr'}
          dangerouslySetInnerHTML={{ __html: card.html || '' }}
        />

        {!isFootnote && card.wordText && (
          <div className="be-popup-actions">
            <button
              type="button"
              className={'eink-btn-sm' + (isStarred ? ' primary' : '')}
              onClick={props.onToggleStar}
            >
              {isStarred ? 'Saved in Words' : 'Save Word'}
            </button>
            <button
              type="button"
              className="eink-btn-sm"
              onClick={props.onDefineWord}
              disabled={dictState && dictState.loading}
            >
              {dictState && dictState.loading ? 'Looking up...' : 'Define Word'}
            </button>
          </div>
        )}

        {dictState && (dictState.definition || dictState.error) && (
          <div className="be-popup-dict">
            <div className="be-popup-dict-title">
              Dictionary ({dictState.source || 'lookup'})
            </div>
            {dictState.error ? (
              <div>{dictState.error}</div>
            ) : (
              <div>{dictState.definition}</div>
            )}
            {dictState.examples && dictState.examples.length > 0 && (
              <div className="be-popup-examples">
                {dictState.examples.slice(0, 3).map(function (ex, idx) {
                  return (
                    <div key={idx} className="be-popup-ex-item">
                      <div><strong>{ex.source || ''}</strong></div>
                      <div>{ex.target || ''}</div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
