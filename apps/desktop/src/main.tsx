import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { App } from './App';
import { defaultTransport } from './api/transport';
import { initialLanguage } from './i18n';
import './styles.css';

const root = document.getElementById('root');
if (root) {
  const transport = defaultTransport();
  void transport.startedInBackground().then((background) =>
    createRoot(root).render(
      <StrictMode>
        <App transport={transport} lang={initialLanguage()} background={background} />
      </StrictMode>,
    ),
  );
}
