import { For, Show } from 'solid-js';
import { useApp } from '../useApp';
import type { Protocol } from '../types';

const protocols: Protocol[] = ['ipv4', 'ipv6'];
const languages = [
  { value: 'en', label: 'English' },
  { value: 'tr', label: 'Türkçe' },
] as const;

export function Header() {
  const ctx = useApp();
  return (
    <header class="topbar">
      <div class="brand">
        <div class="brand-mark" aria-hidden="true">
          <svg viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M12 3l7 3v5c0 4.5-2.8 8.1-7 10-4.2-1.9-7-5.5-7-10V6l7-3z" />
            <path d="M9 12l2 2 4-4" />
          </svg>
        </div>
        <div class="brand-text">
          <h1>{ctx.t('appTitle')}</h1>
          <p>{ctx.t('appSubtitle')}</p>
        </div>
        <Show when={ctx.version()}>
          <span class="version-chip">{ctx.t('versionLabel')} · {ctx.version()}</span>
        </Show>
      </div>
      <div class="topbar-controls">
        <div class="control-group">
          <span class="control-label">{ctx.t('protocolLabel')}</span>
          <div class="segmented" role="group" aria-label={ctx.t('protocolLabel')}>
            <For each={protocols}>
              {(proto) => (
                <button
                  type="button"
                  class={['segmented-btn', { active: ctx.protocol() === proto }]}
                  aria-pressed={ctx.protocol() === proto ? 'true' : 'false'}
                  onClick={() => ctx.changeProtocol(proto)}
                >
                  {proto === 'ipv4' ? 'IPv4' : 'IPv6'}
                </button>
              )}
            </For>
          </div>
        </div>
        <div class="control-group">
          <label class="control-label" for="language-select">{ctx.t('languageLabel')}</label>
          <select
            id="language-select"
            class="select-input"
            value={ctx.lang()}
            onChange={(e) => ctx.changeLanguage(e.currentTarget.value as 'en' | 'tr')}
          >
            <For each={languages}>
              {(lang) => <option value={lang.value}>{lang.label}</option>}
            </For>
          </select>
        </div>
      </div>
    </header>
  );
}
