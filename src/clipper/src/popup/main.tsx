import { RootApp } from '@/popup/App';
import { createRoot } from 'react-dom/client';
import '@/popup/styles.css';

const rootEl = document.getElementById('root');
if (rootEl) {
  createRoot(rootEl).render(<RootApp />);
}
