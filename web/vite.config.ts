import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import { optimizeComponents, optimizeCss, optimizeImports } from 'carbon-preprocess-svelte'

export default defineConfig({
  plugins: [
    optimizeComponents(),
    svelte({ preprocess: [optimizeImports()] }),
    optimizeCss(),
  ],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/api': process.env.VITE_API_TARGET || 'http://127.0.0.1:8080',
      '/healthz': process.env.VITE_API_TARGET || 'http://127.0.0.1:8080',
      '/branding/logo': process.env.VITE_API_TARGET || 'http://127.0.0.1:8080',
      '/branding/favicon': process.env.VITE_API_TARGET || 'http://127.0.0.1:8080',
    },
  },
})
