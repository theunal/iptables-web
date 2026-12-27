import { createContext, type Accessor } from 'solid-js';
import type { MessageKey } from './i18n';
import type { ListRuleResponse, Protocol, TableName } from './types';

export interface AppContextValue {
  lang: Accessor<'en' | 'tr'>;
  changeLanguage(lang: 'en' | 'tr'): void;
  t(key: MessageKey, vars?: Record<string, string | number>): string;
  protocol: Accessor<Protocol>;
  changeProtocol(protocol: Protocol): void;
  table: Accessor<TableName>;
  changeTable(table: TableName): void;
  data: Accessor<ListRuleResponse | null>;
  loading: Accessor<boolean>;
  error: Accessor<string | null>;
  version: Accessor<string>;
  enableExec: Accessor<boolean>;
  canSaveRules(): boolean;
  saveRules(): void;
  refresh(): void;
  insertRule(table: TableName, chain: string): void;
  appendRule(table: TableName, chain: string): void;
  editRule(table: TableName, chain: string, id: string): void;
  zeroChain(table: TableName, chain: string): void;
  zeroRule(table: TableName, chain: string, id: string): void;
  flushChain(table: TableName, chain: string): void;
  deleteRule(table: TableName, chain: string, id: string): void;
  flushAllRules(): void;
  flushTable(table: TableName): void;
  zeroAll(): void;
  zeroTable(table: TableName): void;
  dropEmptyChains(): void;
  viewTable(table: TableName): void;
  viewChainCommand(table: TableName, chain: string): void;
  runCommand(): void;
  exportAll(): void;
  importRules(): void;
}

export const AppContext = createContext<AppContextValue>();
