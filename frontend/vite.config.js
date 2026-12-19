import path from 'node:path'
import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import viteSvgIcons from 'vite-plugin-svg-icons'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const backend = env.VITE_DEV_PROXY_TARGET || 'http://127.0.0.1:8080'
  return {
    base: env.VITE_BASE_PATH || '/',
    plugins: [vue(), viteSvgIcons({ iconDirs: [path.resolve(process.cwd(), 'src/icons/svg')], symbolId: 'icon-[name]' })],
    resolve: { alias: { '@': path.resolve(process.cwd(), 'src') }, extensions: ['.js', '.ts', '.jsx', '.tsx', '.json', '.vue', '.mjs'] },
    define: { __VUE_I18N_FULL_INSTALL__: true, __VUE_I18N_LEGACY_API__: true, __INTLIFY_PROD_DEVTOOLS__: false },
    server: { host: '127.0.0.1', port: 5173, strictPort: true, proxy: { '/api': { target: backend, changeOrigin: true, ws: true } } },
    preview: { host: '127.0.0.1', port: 4173, strictPort: true },
    build: { assetsDir: 'static', minify: 'terser' }
  }
})
