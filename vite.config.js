import { cpSync, mkdirSync } from 'node:fs';
import { resolve } from 'node:path';
import { defineConfig } from 'vite';

const projectRoot = import.meta.dirname;

export default defineConfig({
  root: projectRoot,
  publicDir: false,
  plugins: [
    {
      name: 'copy-church-public-assets',
      closeBundle() {
        const source = resolve(projectRoot, 'web/assets');
        const destination = resolve(projectRoot, 'dist/assets');
        mkdirSync(destination, { recursive: true });
        cpSync(source, destination, { recursive: true });
      },
    },
  ],
  build: {
    outDir: resolve(projectRoot, 'dist'),
    emptyOutDir: true,
    rollupOptions: {
      input: {
        main: resolve(projectRoot, 'web/index.html'),
        admin: resolve(projectRoot, 'admin/index.html'),
      },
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
