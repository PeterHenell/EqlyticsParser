import { svelte } from '@sveltejs/vite-plugin-svelte'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vite'

// The Go server embeds the build output (internal/server/web/dist).
// `npm run dev` proxies the API to a running `eqlytics serve`.
export default defineConfig({
  plugins: [svelte(), tailwindcss()],
  build: {
    outDir: '../internal/server/web/dist',
    emptyOutDir: false, // keep .gitkeep
    chunkSizeWarningLimit: 800,
  },
  server: {
    proxy: { '/api': 'http://127.0.0.1:7070' },
  },
})
