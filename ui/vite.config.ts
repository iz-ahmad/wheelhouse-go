import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  // The panel's path is only known at run time.
  base: './',
  publicDir: false,
  plugins: [react(), tailwindcss()],
  build: {
    outDir: '../dist',
    emptyOutDir: true,
    // The Content Security Policy refuses a font in a data: URL.
    assetsInlineLimit: 0,
    manifest: 'manifest.json',
    sourcemap: false,
    rolldownOptions: { input: 'src/main.tsx' },
  },
})
