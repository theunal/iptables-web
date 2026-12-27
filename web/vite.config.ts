import { defineConfig } from 'vite';
import solidPlugin from '@solidjs/vite-plugin';

export default defineConfig({
  base: '/',
  plugins: [solidPlugin()],
  build: {
    target: 'es2022',
    outDir: 'dist',
    emptyOutDir: true,
    assetsDir: 'assets',
    sourcemap: false,
    cssCodeSplit: false,
    rollupOptions: {
      output: {
        entryFileNames: 'assets/[name]-[hash].js',
        chunkFileNames: 'assets/[name]-[hash].js',
        assetFileNames: 'assets/[name]-[hash][extname]',
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/version': 'http://127.0.0.1:10001',
      '/config': 'http://127.0.0.1:10001',
      '/listRule': 'http://127.0.0.1:10001',
      '/listExec': 'http://127.0.0.1:10001',
      '/flushRule': 'http://127.0.0.1:10001',
      '/flushMetrics': 'http://127.0.0.1:10001',
      '/deleteRule': 'http://127.0.0.1:10001',
      '/getRuleInfo': 'http://127.0.0.1:10001',
      '/flushEmptyCustomChain': 'http://127.0.0.1:10001',
      '/export': 'http://127.0.0.1:10001',
      '/import': 'http://127.0.0.1:10001',
      '/exec': 'http://127.0.0.1:10001',
      '/insertRule': 'http://127.0.0.1:10001',
      '/appendRule': 'http://127.0.0.1:10001',
      '/replaceRule': 'http://127.0.0.1:10001',
      '/saveRules': 'http://127.0.0.1:10001',
      '/docs': 'http://127.0.0.1:10001',
    },
  },
});
