import { defineConfig } from 'vite';
import preact from '@preact/preset-vite';
import legacy from '@vitejs/plugin-legacy';
import fs from 'node:fs';
import path from 'node:path';

function readAppVersion() {
  try {
    const pkg = JSON.parse(fs.readFileSync(path.resolve(__dirname, 'package.json'), 'utf8'));
    if (pkg.version) return pkg.version;
  } catch (_) {}
  return '0.1.0';
}

export default defineConfig({
  base: '/',
  plugins: [
    preact(),
    legacy({
      // Kindle Mesquite uses AppleWebKit/534.26+ (Safari 5.0) even on 2024 KT6 fw 5.20.3!
      // Target IE9 / Safari 5 so core-js polyfills Object.assign, Promise, Symbol, Map, etc.
      targets: ['ie >= 9', 'safari >= 5'],
      renderModernChunks: true,
      renderLegacyChunks: true,
      additionalLegacyPolyfills: ['regenerator-runtime/runtime'],
    }),
  ],
  define: {
    __APP_VERSION__: JSON.stringify(readAppVersion()),
  },
  resolve: {
    alias: {
      react: 'preact/compat',
      'react-dom/test-utils': 'preact/test-utils',
      'react-dom': 'preact/compat',
      'react/jsx-runtime': 'preact/jsx-runtime',
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    sourcemap: false,
    cssTarget: ['safari9', 'chrome49'],
  },
  server: {
    host: '127.0.0.1',
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8787',
        changeOrigin: true,
      },
    },
  },
});
