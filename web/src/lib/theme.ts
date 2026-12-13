import { signal, effect } from '@preact/signals';

export type Theme = 'system' | 'dark' | 'light';
export const theme = signal<Theme>((localStorage.getItem('rouse.theme') as Theme) || 'system');
effect(() => {
  document.documentElement.dataset.theme = theme.value;
  localStorage.setItem('rouse.theme', theme.value);
});
export const unitF = signal(localStorage.getItem('rouse.unit') === 'F');
effect(() => localStorage.setItem('rouse.unit', unitF.value ? 'F' : 'C'));
