import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { App } from './App';
import { defaultTransport } from './api/transport';
import { initialLanguage } from './i18n';
import './styles.css';

const root = document.getElementById('root');
if (root) {
  createRoot(root).render(
    <StrictMode>
      <App transport={defaultTransport()} lang={initialLanguage()} />
    </StrictMode>,
  );
}
