import { render } from 'preact';
import './styles/tokens.css';
import './styles/app.css';
import './lib/theme';
import { App } from './app';

render(<App />, document.getElementById('app')!);

if ('serviceWorker' in navigator && import.meta.env.PROD && location.protocol === 'https:') {
  navigator.serviceWorker.register('/sw.js').catch(() => {});
}
