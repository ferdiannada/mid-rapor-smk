import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import { registerSW } from 'virtual:pwa-register'
import { notifyPwaUpdateAvailable, registerPwaUpdateHandler } from './services/pwa'

// Tangani preload error ketika hash bundle berubah setelah deployment baru
window.addEventListener('vite:preloadError', () => {
  const retryKey = 'vite_preload_retry'
  const lastRetry = sessionStorage.getItem(retryKey)
  const now = Date.now()
  if (!lastRetry || now - parseInt(lastRetry, 10) > 10000) {
    sessionStorage.setItem(retryKey, now.toString())
    window.location.reload()
  }
})

// Registrasi Service Worker mode prompt agar pembaruan tidak memotong pengisian nilai aktif
const updateSW = registerSW({
  immediate: true,
  onNeedRefresh() {
    notifyPwaUpdateAvailable()
  },
})
registerPwaUpdateHandler(updateSW)

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
