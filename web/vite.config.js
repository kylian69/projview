import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  plugins: [svelte()],
  build: {
    // ECharts (≈ 190 ko compressés) est un morceau à part, chargé seulement par la page Session.
    chunkSizeWarningLimit: 700,
  },
  server: {
    // En développement, l'API est servie par projview-server lancé en local.
    proxy: { '/api': 'http://127.0.0.1:8090' },
  },
  test: {
    environment: 'node',
    include: ['src/**/*.test.js'],
  },
});
