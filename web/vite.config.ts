import react from '@vitejs/plugin-react'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: { host: '127.0.0.1', port: 5190, strictPort: true, proxy: { '/api': 'http://127.0.0.1:8790' } },
  build: {
    chunkSizeWarningLimit: 1500,
    rollupOptions: { output: { manualChunks: { react: ['react', 'react-dom', 'react-router'], antd: ['antd', '@ant-design/icons'] } } },
  },
})
