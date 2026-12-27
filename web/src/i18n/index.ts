import { en, type MessageKey } from './en';
import { tr } from './tr';

export type Lang = 'en' | 'tr';
export type { MessageKey };

const STORAGE_KEY = 'iptables_lang';

export const translations: Record<Lang, Record<MessageKey, string>> = {
  en,
  tr,
};

export function detectLanguage(): Lang {
  try {
    const stored = window.localStorage.getItem(STORAGE_KEY);
    if (stored === 'en' || stored === 'tr') {
      return stored;
    }
  } catch {
    // localStorage may be unavailable; fall back to browser language.
  }
  const browser = (navigator.language || 'en').toLowerCase();
  return browser.startsWith('tr') ? 'tr' : 'en';
}

export function persistLanguage(lang: Lang): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, lang);
  } catch {
    // Ignore storage errors.
  }
}

export function translate(
  lang: Lang,
  key: MessageKey,
  vars?: Record<string, string | number>,
): string {
  let message: string = translations[lang][key] ?? en[key];
  if (vars) {
    for (const [name, value] of Object.entries(vars)) {
      message = message.replaceAll(`{${name}}`, String(value));
    }
  }
  return message;
}
