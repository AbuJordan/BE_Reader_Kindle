import React from 'react';
import { render } from 'preact';
import App from './App';
import './styles/eink.css';

var rootEl = document.getElementById('root');
if (rootEl) {
  rootEl.innerHTML = '';
  render(<App />, rootEl);
}
