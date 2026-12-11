import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react-swc'
import tailwindcss from '@tailwindcss/vite'
import path from 'path'
import { wailsMockPlugin } from './mock/wails-mock'

export default defineConfig(({ mode }) => {
  // `vite build --mode android` (build_windows.ps1 -Type android /
  // build.sh --type android) emits the shared bundle into the APK assets with
  // relative URLs so the WebView can load it via
  // file:///android_asset/frontend/index.html. Default (desktop Wails)
  // behavior is unchanged.
  const isAndroid = mode === 'android'
  return {
    // SNISHAPER_MOCK=1 npm run dev -> serve /wails/runtime from mock/wails-mock.ts,
    // so the UI can be previewed in a plain browser without the Go backend.
    plugins: [react(), tailwindcss(), ...(process.env.SNISHAPER_MOCK ? [wailsMockPlugin()] : [])],
    // file:// in the Android WebView needs relative asset URLs
    base: isAndroid ? './' : '/',
    resolve: {
      alias: {
        '@': path.resolve(__dirname, './src'),
      },
    },
    build: {
      outDir: isAndroid
        ? path.resolve(__dirname, '../android/app/src/main/assets/frontend')
        : 'dist',
      emptyOutDir: true,
      target: 'esnext',
      cssMinify: 'lightningcss',
      minify: 'oxc',
      reportCompressedSize: false,
      chunkSizeWarningLimit: 1000,
      rolldownOptions: {
        external: (id: string) => id.startsWith('/wails/'),
        onwarn(warning: any, warn: any) {
          if (warning.code === 'MODULE_LEVEL_DIRECTIVE' && warning.message.includes("'use client'")) return
          if (warning.code === 'CIRCULAR_DEPENDENCY') return
          warn(warning)
        },
      },
    },
    cacheDir: 'node_modules/.vite',
  }
})
