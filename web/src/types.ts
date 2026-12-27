export type Protocol = 'ipv4' | 'ipv6';

export type TableName = 'raw' | 'mangle' | 'nat' | 'filter';

export const TABLES: readonly TableName[] = ['raw', 'mangle', 'nat', 'filter'];

export interface RuleColumn {
  num: string;
  pkts: string;
  bytes: string;
  target: string;
  prot: string;
  opt: string;
  in: string;
  out: string;
  source: string;
  destination: string;
  action: string;
}

export interface SystemTitle {
  chain: string;
  policy: string;
  packets: string;
  bytes: string;
}

export interface CustomTitle {
  chain: string;
  references: string;
}

export interface SystemTable {
  title: SystemTitle;
  list: RuleColumn[] | null;
}

export interface CustomTable {
  title: CustomTitle;
  list: RuleColumn[] | null;
}

export interface ListRuleResponse {
  system: SystemTable[] | null;
  custom: CustomTable[] | null;
}

export interface AppConfig {
  enableExec: boolean;
  saveV4: boolean;
  saveV6: boolean;
}

export interface SaveRulesResponse {
  path: string;
}

export class ApiError extends Error {
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}
