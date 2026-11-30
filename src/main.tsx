import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import { backend } from './services/backend'
import type { Lang } from './i18n'
import './styles.css'

// Tell the backend which language the interface is showing before the first
// data is requested. The engines render their prose in that language, and the
// hardware sheet is fetched only once per session, so this call has to come
// before any component mounts.
const stored = (localStorage.getItem('droidscope-lang') as Lang) || 'en'
try {
  void backend.setLanguage(stored).catch(() => undefined)
} catch {
  // A plain browser preview has no backend.
}

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode><App /></React.StrictMode>,
)
