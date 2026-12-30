import { defineConfig } from 'vite'
import config from './vite.config.js'

// 将所有管理页面及依赖打包到受保护的目录，禁止向公开目录输出异步分块。
export default defineConfig(env => ({
  ...config(env),
  build: {
    outDir: 'private-dist',
    assetsInlineLimit: Number.MAX_SAFE_INTEGER,
    cssCodeSplit: false,
    rollupOptions: {
      input: 'src/main.js',
      output: { inlineDynamicImports: true, entryFileNames: 'app.js', assetFileNames: 'app[extname]' }
    }
  }
}))
