import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import { registerSW } from 'virtual:pwa-register'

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

// Registrasi Service Worker untuk kapabilitas PWA & offline cache
registerSW({ immediate: true })

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
