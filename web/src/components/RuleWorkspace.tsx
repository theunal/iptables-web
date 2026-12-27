import { For, Show } from 'solid-js';
import { useApp } from '../useApp';
import { ChainCard } from './ChainCard';
import { Directory, GlobalActions } from './Sidebar';

export function RuleWorkspace() {
  const ctx = useApp();
  return (
    <div class="workspace">
      <main class="content-panel">
        <Show when={ctx.error()}>
          <div class="alert alert-error" role="alert">
            <strong>{ctx.t('errorTitle')}</strong>
            <p>{ctx.error()}</p>
            <button type="button" class="btn btn-sm" onClick={() => ctx.refresh()}>
              {ctx.t('retry')}
            </button>
          </div>
        </Show>

        <Show when={ctx.loading()}>
          <div class="loading-bar" role="status">
            <span class="spinner" aria-hidden="true" />
            <span>{ctx.t('loading')}</span>
          </div>
        </Show>

        <Show when={ctx.data()}>
          <div class="chains">
            <Show when={(ctx.data()?.system?.length ?? 0) > 0}>
              <div class="section-heading">
                <h2>{ctx.t('systemChains')}</h2>
              </div>
              <For each={ctx.data()?.system ?? []}>
                {(item) => (
                  <ChainCard
                    kind="system"
                    table={ctx.table()}
                    chain={item.title.chain}
                    policy={item.title.policy}
                    packets={item.title.packets}
                    bytes={item.title.bytes}
                    rules={item.list ?? []}
                  />
                )}
              </For>
            </Show>

            <Show when={(ctx.data()?.custom?.length ?? 0) > 0}>
              <div class="section-heading">
                <h2>{ctx.t('customChains')}</h2>
              </div>
              <For each={ctx.data()?.custom ?? []}>
                {(item) => (
                  <ChainCard
                    kind="custom"
                    table={ctx.table()}
                    chain={item.title.chain}
                    references={item.title.references}
                    rules={item.list ?? []}
                  />
                )}
              </For>
            </Show>

            <Show
              when={
                (ctx.data()?.system?.length ?? 0) === 0 &&
                (ctx.data()?.custom?.length ?? 0) === 0
              }
            >
              <div class="empty-state">{ctx.t('noRules')}</div>
            </Show>
          </div>
        </Show>

        <Show when={!ctx.loading() && !ctx.data() && !ctx.error()}>
          <div class="empty-state">{ctx.t('noRules')}</div>
        </Show>
      </main>

      <aside class="sidebar">
        <Directory />
        <GlobalActions />
      </aside>
    </div>
  );
}
