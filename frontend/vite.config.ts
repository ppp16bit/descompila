import { fileURLToPath } from 'node:url';
import { defineConfig, loadEnv } from 'vite';

const projectRoot = fileURLToPath(new URL('../', import.meta.url));

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, projectRoot, [
    'CAMINHO_API_PORT', 'CAMINHO_FRONTEND_PORT', 'API_PORT', 'FRONTEND_PORT',
  ]);
  const apiPort = process.env.CAMINHO_API_PORT || process.env.API_PORT
    || env.CAMINHO_API_PORT || env.API_PORT || '8080';
  const frontendPort = process.env.CAMINHO_FRONTEND_PORT || process.env.FRONTEND_PORT
    || env.CAMINHO_FRONTEND_PORT || env.FRONTEND_PORT || '5173';
  const { CAMINHO_API_TARGET } = loadEnv(mode, '.', 'CAMINHO_API_TARGET');

  return {
    build: {
      rollupOptions: {
        output: {
          manualChunks(id) {
            if (/\/node_modules\/@(?:codemirror|lezer)\//.test(id.replaceAll('\\', '/'))) return 'codemirror';
          },
        },
      },
    },
    server: {
      port: Number(frontendPort),
      proxy: {
        '/api': {
          target: CAMINHO_API_TARGET || `http://127.0.0.1:${apiPort}`,
          // The API compares the browser's Origin with the request's Host.
          changeOrigin: false,
          ws: true,
        },
      },
    },
  };
});
