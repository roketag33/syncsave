import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { App } from './App';
import { defaultTransport } from './api/transport';
import { initialLanguage } from './i18n';
import './styles.css';

const root = document.getElementById('root');
if (root) {
  const transport = defaultTransport();
  void Promise.all([transport.startedInBackground(), transport.startedAfterGame()]).then(([background, after]) =>
    createRoot(root).render(
      <StrictMode>
        <App transport={transport} lang={initialLanguage()} background={background} after={after} />
      </StrictMode>,
    ),
  );
}
