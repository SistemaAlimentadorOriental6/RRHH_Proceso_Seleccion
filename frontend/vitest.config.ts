import { defineConfig } from 'vitest/config';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  plugins: [svelte({ hot: false })],
  // Fuerza el runtime cliente de Svelte 5 para ejecutar runas y montar componentes en jsdom.
  resolve: {
    conditions: ['browser']
  },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.ts'],
    setupFiles: ['src/pruebas/configuracionVitest.ts'],
    restoreMocks: true
  }
});
