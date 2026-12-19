import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './index.css';
import App from './App';
import { applyPreferencesToDOM, loadCachedPreferences } from './utils/theme';

// Applique immédiatement le thème mis en cache avant le premier rendu (évite tout flash visuel)
applyPreferencesToDOM(loadCachedPreferences());

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);

// Enregistrement discret du Service Worker PWA (uniquement sur origine sécurisée / localhost)
if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {});
  });
}
