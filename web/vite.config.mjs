import { fileURLToPath } from 'node:url'
import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

const webDirectory = fileURLToPath(new URL('.', import.meta.url))

export default defineConfig(({ mode }) => {
  const { QUINTETO_BASE } = loadEnv(mode, webDirectory, 'QUINTETO_BASE')
  const configuredBase = QUINTETO_BASE?.trim() || '/'
  if (!configuredBase.startsWith('/') || configuredBase.startsWith('//') || /[?#\\]/.test(configuredBase)) {
    throw new Error('Defina QUINTETO_BASE como um caminho absoluto, por exemplo /quinteto/.')
  }
  const base = configuredBase.replace(/\/+$/, '') + '/'

  return {
    base,
    plugins: [react()],
    server: {
      proxy: {
        [`${base}api`]: {
          target: process.env.QUINTETO_API_ORIGIN ?? 'http://127.0.0.1:8080',
          rewrite: (path) => path.slice(base.length - 1),
        },
      },
    },
  }
})
