import React from 'react';

export default function TocDrawer(props) {
  if (!props.isOpen) return null;
  var toc = props.toc || [];
  var currentIdx = props.currentChapterIndex;

  return (
    <div className="be-modal-overlay" onClick={props.onClose}>
      <div
        className="be-modal-panel"
        onClick={function (e) {
          e.stopPropagation();
        }}
      >
        <div className="be-modal-header">
          <span className="be-modal-title">Table of Contents</span>
          <button type="button" className="eink-btn-sm" onClick={props.onClose}>
            Close
          </button>
        </div>

        <div className="be-modal-scroll">
          {toc.length === 0 ? (
            <div className="be-empty-msg">No chapters found.</div>
          ) : (
            toc.map(function (item, idx) {
              var isCurrent = item.spineIndex === currentIdx;
              var indentPx = Math.min(item.level || 0, 3) * 20;
              return (
                <button
                  key={idx}
                  type="button"
                  className={'be-toc-row' + (isCurrent ? ' active' : '')}
                  style={{ paddingLeft: (16 + indentPx) + 'px' }}
                  onClick={function () {
                    props.onSelectChapter(item.spineIndex);
                    props.onClose();
                  }}
                >
                  {isCurrent ? '> ' : ''}{item.title}
                </button>
              );
            })
          )}
        </div>
      </div>
    </div>
  );
}
