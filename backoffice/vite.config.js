import { defineConfig, loadEnv } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), 'API_PROXY');
  const cookie = process.env.API_PROXY_COOKIE || loadEnv(mode, process.cwd(), 'API_PROXY_COOKIE').API_PROXY_COOKIE;
  const token = process.env.CF_ACCESS_TOKEN;
  const proxy = { '/api': { target: process.env.API_PROXY || env.API_PROXY || 'http://127.0.0.1:8080', changeOrigin: true, ...((token || cookie) && { headers: token ? { 'cf-access-token': token } : { Cookie: cookie } }) } };
  return {
    plugins: [svelte()],
    base: process.env.VITE_BASE_PATH || '/',
    server: {
      proxy,
      watch: {
        usePolling: process.env.VITE_USE_POLLING === 'true',
        interval: 300,
      },
      hmr: process.env.HMR_CLIENT_PORT
        ? { clientPort: Number(process.env.HMR_CLIENT_PORT) }
        : undefined,
    },
    preview: { proxy },
  };
});
