import react from '@vitejs/plugin-react';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';
import { localApiProxy } from './dev/localapi-proxy.ts';

// The message catalogue lives at the root of the repository (i18n/) and is
// imported by relative path: the dev server may read the whole repository.
const repoRoot = fileURLToPath(new URL('../..', import.meta.url));

export default defineConfig(({ command }) => ({
  // The browser mode proxies the local API of the Daemon (dev server only;
  // never under Vitest, never in a build).
  plugins: [react(), ...(command === 'serve' && !process.env.VITEST ? [localApiProxy()] : [])],
  clearScreen: false,
  server: {
    port: 5173,
    strictPort: true,
    fs: { allow: [repoRoot] },
    // The Rust build output is no source of the page.
    watch: { ignored: ['**/src-tauri/**'] },
  },
  optimizeDeps: { entries: ['index.html'] },
  build: {
    outDir: 'dist',
    target: 'es2022',
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}', 'dev/**/*.test.ts'],
  },
}));
