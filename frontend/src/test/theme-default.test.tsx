import { afterEach, expect, test, vi } from 'vitest';

afterEach(() => {
  localStorage.clear();
  vi.resetModules();
});

// The old key was written on every page load, so a stale 'true' there must not keep
// existing installs on the old dark theme.
test('opens in the light green theme even when the old dark default was stored', async () => {
  localStorage.setItem('dark-mode', 'true');
  vi.resetModules();
  await import('@/hooks/useTheme');
  expect(document.body.classList.contains('light')).toBe(true);
  expect(document.body.classList.contains('dark')).toBe(false);
});

test('keeps dark mode for someone who switched to it on purpose', async () => {
  localStorage.setItem('theme-mode', 'dark');
  vi.resetModules();
  await import('@/hooks/useTheme');
  expect(document.body.classList.contains('dark')).toBe(true);
});
