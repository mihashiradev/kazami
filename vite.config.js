import { writeFileSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// The build gets into the hub binary via go:embed (web/embed.go)
const outDir = fileURLToPath(new URL('./web/dist', import.meta.url))

// emptyOutDir erases .gitkeep, and without it the web package does not compile in a clean copy of the repository
const keepOutDir = {
  name: 'keep-out-dir',
  apply: 'build',
  closeBundle: () => writeFileSync(`${outDir}/.gitkeep`, ''),
}

export default defineConfig({
  plugins: [vue(), keepOutDir],
  build: { outDir, emptyOutDir: true },
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      '@styles': fileURLToPath(new URL('./styles', import.meta.url)),
    },
  },
})
