import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'path';

// Vite configuration for modernized BETTING-3-R client
export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: [
      { find: /^~/, replacement: '' },
      { find: 'src', replacement: path.resolve(__dirname, 'src') },
      { find: 'assets', replacement: path.resolve(__dirname, 'src/assets') },
      { find: 'contexts', replacement: path.resolve(__dirname, 'src/contexts') },
      { find: 'hooks', replacement: path.resolve(__dirname, 'src/hooks') },
      { find: 'layout', replacement: path.resolve(__dirname, 'src/layout') },
      { find: 'navigation', replacement: path.resolve(__dirname, 'src/navigation') },
      { find: 'routes', replacement: path.resolve(__dirname, 'src/routes') },
      { find: 'store', replacement: path.resolve(__dirname, 'src/store') },
      { find: 'themes', replacement: path.resolve(__dirname, 'src/themes') },
      { find: 'types', replacement: path.resolve(__dirname, 'src/types') },
      { find: 'ui-component', replacement: path.resolve(__dirname, 'src/ui-component') },
      { find: 'utils', replacement: path.resolve(__dirname, 'src/utils') },
      { find: 'views', replacement: path.resolve(__dirname, 'src/views') },
      { find: 'config', replacement: path.resolve(__dirname, 'src/config.ts') },
      { find: 'App', replacement: path.resolve(__dirname, 'src/App.tsx') },
      { find: 'serviceWorker', replacement: path.resolve(__dirname, 'src/serviceWorker.tsx') },
      { find: 'reportWebVitals', replacement: path.resolve(__dirname, 'src/reportWebVitals.ts') },
      // Node.js browser polyfills for Web3 / Solana / Ethers
      { find: 'buffer', replacement: 'buffer' },
      { find: /^process$/, replacement: 'process/browser' },
      { find: 'stream', replacement: 'stream-browserify' },
      { find: 'crypto', replacement: 'crypto-browserify' },
      { find: 'http', replacement: 'stream-http' },
      { find: 'https', replacement: 'https-browserify' },
      { find: 'os', replacement: 'os-browserify/browser' },
      { find: 'path', replacement: 'path-browserify' },
      { find: 'util', replacement: 'util' },
      { find: 'events', replacement: 'events' },
      { find: 'assert', replacement: 'assert' },
      { find: 'url', replacement: 'url' },
    ],
  },
  server: {
    port: 3000,
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/ws': {
        target: 'ws://localhost:8080',
        ws: true,
      },
    },
  },
  define: {
    global: 'globalThis',
  },
});
