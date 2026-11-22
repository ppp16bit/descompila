import { fileURLToPath } from 'node:url';
import { defineConfig, loadEnv } from 'vite';

const projectRoot = fileURLToPath(new URL('../', import.meta.url));

export default defineConfig(({ mode }) => {
  const { API_PORT, FRONTEND_PORT } = loadEnv(mode, projectRoot, ['API_PORT', 'FRONTEND_PORT']);
  const { CAMINHO_API_TARGET } = loadEnv(mode, '.', 'CAMINHO_API_TARGET');

  return {
    server: {
      port: Number(FRONTEND_PORT || 5173),
      proxy: {
        '/api': {
          target: CAMINHO_API_TARGET || `http://127.0.0.1:${API_PORT || 8080}`,
          // The API compares the browser's Origin with the request's Host.
          changeOrigin: false,
          ws: true,
        },
      },
    },
  };
});
