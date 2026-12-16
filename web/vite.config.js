import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig(({ command }) => ({
  plugins: [
    svelte({
      // À la compilation (et donc en CI), un avertissement de Svelte fait échouer
      // la construction : il signale souvent un vrai défaut (revue du 16/12/2026).
      onwarn(warning, defaultHandler) {
        defaultHandler(warning);
        if (command === 'build') {
          throw new Error(`avertissement Svelte ${warning.code} : ${warning.filename ?? ''}`);
        }
      },
    }),
  ],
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
}));
