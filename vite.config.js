import { writeFileSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const path = (p) => fileURLToPath(new URL(p, import.meta.url))

// emptyOutDir erases .gitkeep, and without it the web package does not compile in a clean copy of the repository
const keepOutDir = (outDir) => ({
  name: 'keep-out-dir',
  apply: 'build',
  closeBundle: () => writeFileSync(`${outDir}/.gitkeep`, ''),
})

// Two variants of the interface from one code base (see src/api/README.md):
// the regular one talks to the hub and gets into its binary via go:embed (web/embed.go);
// demo mode (--mode demo, .env.demo) works on data in the browser.
export default defineConfig(({ mode }) => {
  const demo = mode === 'demo'
  const outDir = path(demo ? './dist-demo' : './web/dist')
  return {
    plugins: [vue(), ...(demo ? [] : [keepOutDir(outDir)])],
    build: { outDir, emptyOutDir: true },
    resolve: {
      alias: {
        '@backend': path(demo ? './src/api/mock' : './src/api/hub'),
        '@': path('./src'),
        '@styles': path('./styles'),
      },
    },
    // npm run dev:hub: requests go to a hub running alongside. Its KAZAMI_PUBLIC_URL is the URL of this server
    server: demo ? {} : { proxy: Object.fromEntries(['/api', '/auth/oidc', '/auth/saml'].map((p) => [p, process.env.KAZAMI_HUB_URL ?? 'http://localhost:18080'])) },
  }
})
