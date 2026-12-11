import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  plugins: [svelte()],
  server: {
    // En développement, l'API est servie par projview-server lancé en local.
    proxy: { '/api': 'http://127.0.0.1:8090' },
  },
  test: {
    environment: 'node',
    include: ['src/**/*.test.js'],
  },
});
