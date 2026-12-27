import { For, Show } from 'solid-js';
import { useApp } from '../useApp';
import type { RuleColumn, TableName } from '../types';

interface ChainCardProps {
  kind: 'system' | 'custom';
  table: TableName;
  chain: string;
  policy?: string;
  packets?: string;
  bytes?: string;
  references?: string;
  rules: RuleColumn[];
}

export function ChainCard(props: ChainCardProps) {
  const ctx = useApp();
  return (
    <section class={['chain-card', `chain-card-${props.kind}`]} id={`chain-${props.chain}`}>
      <header class="chain-header">
        <div class="chain-heading">
          <h3>
            <span class="chain-label">{ctx.t('chain')}:</span> {props.chain}
          </h3>
          <div class="chain-meta">
            <Show when={props.kind === 'system'}>
              <span>{ctx.t('policy')}: <strong>{props.policy}</strong></span>
              <span>{ctx.t('packets')}: <strong>{props.packets}</strong></span>
              <span>{ctx.t('bytes')}: <strong>{props.bytes}</strong></span>
            </Show>
            <Show when={props.kind === 'custom'}>
              <span>{ctx.t('references')}: <strong>{props.references}</strong></span>
            </Show>
          </div>
        </div>
        <div class="chain-actions">
          <button
            type="button"
            class="btn btn-primary btn-sm"
            onClick={() => ctx.insertRule(props.table, props.chain)}
          >
            {ctx.t('insert')}
          </button>
          <button
            type="button"
            class="btn btn-sm"
            onClick={() => ctx.appendRule(props.table, props.chain)}
          >
            {ctx.t('append')}
          </button>
          <button
            type="button"
            class="btn btn-sm"
            onClick={() => ctx.zeroChain(props.table, props.chain)}
          >
            {ctx.t('zeroCounters')}
          </button>
          <button
            type="button"
            class="btn btn-danger-ghost btn-sm"
            onClick={() => ctx.flushChain(props.table, props.chain)}
          >
            {ctx.t('flushChain')}
          </button>
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            onClick={() => ctx.refresh()}
          >
            {ctx.t('refresh')}
          </button>
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            onClick={() => ctx.viewChainCommand(props.table, props.chain)}
          >
            {ctx.t('viewCommand')}
          </button>
        </div>
      </header>

      <Show
        when={props.rules.length > 0}
        fallback={<p class="empty-note">{ctx.t('noRules')}</p>}
      >
        <div class="table-wrap">
          <table class="rules-table">
            <thead>
              <tr>
                <th>{ctx.t('colNum')}</th>
                <th>{ctx.t('colPkts')}</th>
                <th>{ctx.t('colBytes')}</th>
                <th>{ctx.t('colTarget')}</th>
                <th>{ctx.t('colProt')}</th>
                <th>{ctx.t('colOpt')}</th>
                <th>{ctx.t('colIn')}</th>
                <th>{ctx.t('colOut')}</th>
                <th>{ctx.t('colSource')}</th>
                <th>{ctx.t('colDestination')}</th>
                <th>{ctx.t('colExtra')}</th>
                <th aria-label={ctx.t('colExtra')} />
              </tr>
            </thead>
            <tbody>
              <For each={props.rules}>
                {(rule) => (
                  <tr>
                    <td>
                      <button
                        type="button"
                        class="rule-num"
                        title={ctx.t('edit')}
                        onClick={() => ctx.editRule(props.table, props.chain, rule.num)}
                      >
                        {rule.num}
                      </button>
                    </td>
                    <td class="num-cell">{rule.pkts}</td>
                    <td class="num-cell">{rule.bytes}</td>
                    <td>{rule.target}</td>
                    <td>{rule.prot}</td>
                    <td>{rule.opt}</td>
                    <td>{rule.in}</td>
                    <td>{rule.out}</td>
                    <td class="mono-cell">{rule.source}</td>
                    <td class="mono-cell">{rule.destination}</td>
                    <td class="extra-cell">{rule.action || '—'}</td>
                    <td class="row-actions">
                      <button
                        type="button"
                        class="btn btn-ghost btn-xs"
                        onClick={() => ctx.editRule(props.table, props.chain, rule.num)}
                      >
                        {ctx.t('edit')}
                      </button>
                      <button
                        type="button"
                        class="btn btn-ghost btn-xs"
                        onClick={() => ctx.zeroRule(props.table, props.chain, rule.num)}
                      >
                        {ctx.t('zero')}
                      </button>
                      <button
                        type="button"
                        class="btn btn-danger-ghost btn-xs"
                        onClick={() => ctx.deleteRule(props.table, props.chain, rule.num)}
                      >
                        {ctx.t('delete')}
                      </button>
                    </td>
                  </tr>
                )}
              </For>
            </tbody>
          </table>
        </div>
      </Show>
    </section>
  );
}
