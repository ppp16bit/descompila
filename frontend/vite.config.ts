import { defineConfig, loadEnv } from 'vite';

export default defineConfig(({ mode }) => ({
  server: {
    proxy: {
      '/api': {
        target: loadEnv(mode, '.', 'CAMINHO_API_TARGET').CAMINHO_API_TARGET || 'http://127.0.0.1:8080',
        // The API compares the browser's Origin with the request's Host.
        changeOrigin: false,
        ws: true,
      },
    },
  },
}));
