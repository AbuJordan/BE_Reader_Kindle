import React from 'react';

/**
 * High-contrast monochrome E-Ink Translation / Footnote Bottom Sheet.
 * Includes direct one-tap buttons for the full Word Analysis Pane (AI / Dictionary / Concordance),
 * AI Literal Translation, and Save Word.
 */
export default function FloatingTranslationCard(props) {
  var card = props.card;
  if (!card) return null;

  var isFootnote = card.mode === 'footnote';
  var isAi = Boolean(card.isAi);
  var isStarred = Boolean(props.isStarred);
  var aiLiteral = props.aiLiteral;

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
                {isAi ? 'AI Fallback' : 'Human'}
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

        {aiLiteral && (aiLiteral.loading || aiLiteral.text || aiLiteral.error) && (
          <div className="be-popup-dict">
            <div className="be-popup-dict-title">AI Literal Translation (OpenRouter)</div>
            {aiLiteral.loading ? (
              <div>Translating...</div>
            ) : aiLiteral.error ? (
              <div>{aiLiteral.error}</div>
            ) : (
              <div>{aiLiteral.text}</div>
            )}
          </div>
        )}

        {!isFootnote && (
          <div className="be-popup-actions">
            {card.wordText && (
              <button
                type="button"
                className="eink-btn-sm primary"
                onClick={function () { props.onOpenWordAnalysis('ai'); }}
              >
                Word Analysis
              </button>
            )}
            {card.wordText && (
              <button
                type="button"
                className="eink-btn-sm"
                onClick={function () { props.onOpenWordAnalysis('dict'); }}
              >
                Dictionary
              </button>
            )}
            <button
              type="button"
              className="eink-btn-sm"
              onClick={props.onRequestAiLiteral}
              disabled={aiLiteral && aiLiteral.loading}
            >
              AI Literal
            </button>
            {card.wordText && (
              <button
                type="button"
                className={'eink-btn-sm' + (isStarred ? ' primary' : '')}
                onClick={props.onToggleStar}
              >
                {isStarred ? 'Saved' : 'Save Word'}
              </button>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
