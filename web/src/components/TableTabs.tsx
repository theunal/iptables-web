import { For } from 'solid-js';
import { useApp } from '../useApp';
import { TABLES } from '../types';

export function TableTabs() {
  const ctx = useApp();
  return (
    <nav class="tabs" role="tablist" aria-label={ctx.t('tablesLabel')}>
      <For each={TABLES}>
        {(table) => (
          <button
            type="button"
            role="tab"
            class={['tab', { active: ctx.table() === table }]}
            aria-selected={ctx.table() === table ? 'true' : 'false'}
            onClick={() => ctx.changeTable(table)}
          >
            {table}
          </button>
        )}
      </For>
    </nav>
  );
}
