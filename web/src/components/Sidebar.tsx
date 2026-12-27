import { For, Show } from 'solid-js';
import { useApp } from '../useApp';

function scrollToChain(chain: string): void {
  document.getElementById(`chain-${chain}`)?.scrollIntoView({
    behavior: 'smooth',
    block: 'start',
  });
}

export function Directory() {
  const ctx = useApp();
  return (
    <section class="sidebar-card">
      <h2 class="sidebar-title">{ctx.t('directory')}</h2>
      <Show when={(ctx.data()?.system?.length ?? 0) > 0}>
        <h3 class="sidebar-subtitle">{ctx.t('systemChains')}</h3>
        <ul class="dir-list">
          <For each={ctx.data()?.system ?? []}>
            {(item) => (
              <li>
                <button
                  type="button"
                  class="dir-link"
                  onClick={() => scrollToChain(item.title.chain)}
                >
                  {item.title.chain}
                </button>
              </li>
            )}
          </For>
        </ul>
      </Show>
      <Show when={(ctx.data()?.custom?.length ?? 0) > 0}>
        <h3 class="sidebar-subtitle">{ctx.t('customChains')}</h3>
        <ul class="dir-list">
          <For each={ctx.data()?.custom ?? []}>
            {(item) => (
              <li>
                <button
                  type="button"
                  class="dir-link"
                  onClick={() => scrollToChain(item.title.chain)}
                >
                  {item.title.chain}
                </button>
              </li>
            )}
          </For>
        </ul>
      </Show>
      <Show when={(ctx.data()?.system?.length ?? 0) === 0 && (ctx.data()?.custom?.length ?? 0) === 0}>
        <p class="muted">{ctx.t('noChains')}</p>
      </Show>
    </section>
  );
}

export function GlobalActions() {
  const ctx = useApp();
  return (
    <section class="sidebar-card">
      <h2 class="sidebar-title">{ctx.t('globalActions')}</h2>
      <div class="action-stack">
        <button type="button" class="btn btn-outline btn-block" onClick={() => ctx.flushAllRules()}>
          {ctx.t('flushAllRules')}
        </button>
        <button type="button" class="btn btn-outline btn-block" onClick={() => ctx.flushTable(ctx.table())}>
          {ctx.t('flushCurrentTable')}
        </button>
        <button type="button" class="btn btn-outline btn-block" onClick={() => ctx.dropEmptyChains()}>
          {ctx.t('dropEmptyChains')}
        </button>
        <button type="button" class="btn btn-outline btn-block" onClick={() => ctx.zeroAll()}>
          {ctx.t('zeroAllCounters')}
        </button>
        <button type="button" class="btn btn-outline btn-block" onClick={() => ctx.zeroTable(ctx.table())}>
          {ctx.t('zeroCurrentTable')}
        </button>
        <button
          type="button"
          class="btn btn-outline btn-block"
          disabled={!ctx.canSaveRules()}
          title={ctx.canSaveRules() ? undefined : ctx.t('saveRulesDisabled')}
          onClick={() => ctx.saveRules()}
        >
          {ctx.t('saveRules')}
        </button>
        <button type="button" class="btn btn-outline btn-block" onClick={() => ctx.viewTable(ctx.table())}>
          {ctx.t('viewTable')}
        </button>
        <button
          type="button"
          class="btn btn-outline btn-block"
          disabled={!ctx.enableExec()}
          title={ctx.enableExec() ? undefined : ctx.t('execDisabled')}
          onClick={() => ctx.runCommand()}
        >
          {ctx.t('runCommand')}
        </button>
        <button type="button" class="btn btn-outline btn-block" onClick={() => ctx.exportAll()}>
          {ctx.t('exportRules')}
        </button>
        <button type="button" class="btn btn-outline btn-block" onClick={() => ctx.importRules()}>
          {ctx.t('importRules')}
        </button>
        <a class="btn btn-outline btn-block" href="/docs/iptables-command-reference" target="_blank" rel="noopener noreferrer">
          {ctx.t('docs')}
        </a>
      </div>
    </section>
  );
}
