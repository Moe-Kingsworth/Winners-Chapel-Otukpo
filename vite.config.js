import { cpSync, mkdirSync } from 'node:fs';
import { resolve } from 'node:path';
import { defineConfig } from 'vite';

const projectRoot = import.meta.dirname;
const webRoot = resolve(projectRoot, 'web');
const outputRoot = resolve(projectRoot, 'internal/webassets/dist');

export default defineConfig({
  root: webRoot,
  publicDir: false,
  plugins: [
    {
      name: 'copy-admin-and-public-assets',
      closeBundle() {
        const assetsSource = resolve(webRoot, 'assets');
        const assetsDestination = resolve(outputRoot, 'assets');
        mkdirSync(assetsDestination, { recursive: true });
        cpSync(assetsSource, assetsDestination, { recursive: true });

        cpSync(resolve(projectRoot, 'admin'), resolve(outputRoot, 'admin'), {
          recursive: true,
          filter: (source) => !source.endsWith('.map'),
        });
      },
    },
  ],
  build: {
    outDir: outputRoot,
    emptyOutDir: true,
    rollupOptions: {
      input: resolve(webRoot, 'index.html'),
    },
  },
  server: {
    proxy: {
      '/api': {
        target: process.env.VITE_API_PROXY_TARGET || 'http://localhost:8080',
        changeOrigin: false,
      },
      '/media': {
        target: process.env.VITE_API_PROXY_TARGET || 'http://localhost:8080',
        changeOrigin: false,
      },
    },
  },
});
