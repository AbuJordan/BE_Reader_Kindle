import React from 'react';

export default function WordHistory(props) {
  var items = props.items || [];

  return (
    <div>
      <div className="status-banner">
        Saved Vocabulary ({items.length} words)
      </div>

      {items.length === 0 ? (
        <div className="card">
          <div className="card-title">No Saved Words Yet</div>
          <p style={{ margin: 0 }}>
            Tap any word while reading a bilingual book and tap <strong>Save Word</strong> to build your offline Kindle vocabulary list.
          </p>
        </div>
      ) : (
        items.map(function (item) {
          return (
            <div key={item.id} className="card">
              <div className="be-word-header">
                <span className="be-word-term">{item.word}</span>
                {item.lemma && item.lemma !== item.word && (
                  <span className="be-word-lemma"> ({item.lemma})</span>
                )}
                <button
                  type="button"
                  className="eink-btn-sm"
                  style={{ float: 'right' }}
                  onClick={function () { props.onRemoveItem(item.id); }}
                >
                  Remove
                </button>
              </div>
              {item.definition && (
                <div className="be-word-def"><strong>Def:</strong> {item.definition}</div>
              )}
              {item.sentence && (
                <div className="be-word-ctx">{item.sentence}</div>
              )}
              {item.translation && (
                <div className="be-word-trans">{item.translation}</div>
              )}
              <div className="book-row-meta" style={{ marginTop: '6px', marginBottom: 0 }}>
                {item.bookTitle || ''}{item.chapterTitle ? ' · ' + item.chapterTitle : ''}
              </div>
            </div>
          );
        })
      )}
    </div>
  );
}
