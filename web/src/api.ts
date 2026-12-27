import {
  ApiError,
  type AppConfig,
  type ListRuleResponse,
  type Protocol,
  type SaveRulesResponse,
  type TableName,
} from './types';

interface ApiEnvelope<T> {
  code: number;
  msg: string;
  data: T;
}

const CSRF_HEADER = 'X-Requested-With';
const CSRF_VALUE = 'iptables-web';

async function request<T>(
  method: 'GET' | 'POST',
  path: string,
  body?: Record<string, unknown>,
): Promise<T> {
  const headers: Record<string, string> = {
    Accept: 'application/json',
    [CSRF_HEADER]: CSRF_VALUE,
  };
  const init: RequestInit = {
    method,
    headers,
    credentials: 'same-origin',
    cache: 'no-store',
  };
  if (method === 'POST') {
    headers['Content-Type'] = 'application/json';
    init.body = JSON.stringify(body ?? {});
  }

  let response: Response;
  try {
    response = await fetch(path, init);
  } catch {
    throw new ApiError('Network error: the server could not be reached.', 0);
  }

  let payload: ApiEnvelope<T> | null = null;
  try {
    payload = (await response.json()) as ApiEnvelope<T>;
  } catch {
    payload = null;
  }

  if (!response.ok || !payload || payload.code !== 0) {
    const message = payload?.msg || `Request failed with HTTP ${response.status}`;
    throw new ApiError(message, response.status);
  }
  return payload.data;
}

function post<T>(
  path: string,
  protocol: Protocol,
  body: Record<string, unknown> = {},
): Promise<T> {
  return request<T>('POST', path, { ...body, protocol });
}

export const api = {
  version(protocol: Protocol): Promise<string> {
    return request<string>('GET', `/version?protocol=${encodeURIComponent(protocol)}`);
  },
  config(): Promise<AppConfig> {
    return request<AppConfig>('GET', '/config');
  },
  listRule(
    protocol: Protocol,
    table: TableName,
    chain = '',
  ): Promise<ListRuleResponse> {
    return post<ListRuleResponse>('/listRule', protocol, { table, chain });
  },
  listExec(protocol: Protocol, table: TableName, chain = ''): Promise<string> {
    return post<string>('/listExec', protocol, { table, chain });
  },
  flushRule(protocol: Protocol, table: string, chain = ''): Promise<null> {
    return post<null>('/flushRule', protocol, { table, chain });
  },
  flushMetrics(
    protocol: Protocol,
    table: string,
    chain = '',
    id = '',
  ): Promise<null> {
    return post<null>('/flushMetrics', protocol, { table, chain, id });
  },
  deleteRule(
    protocol: Protocol,
    table: TableName,
    chain: string,
    id: string,
  ): Promise<null> {
    return post<null>('/deleteRule', protocol, { table, chain, id });
  },
  getRuleInfo(
    protocol: Protocol,
    table: TableName,
    chain: string,
    id: string,
  ): Promise<string> {
    return post<string>('/getRuleInfo', protocol, { table, chain, id });
  },
  flushEmptyCustomChain(protocol: Protocol): Promise<null> {
    return post<null>('/flushEmptyCustomChain', protocol);
  },
  exportRules(
    protocol: Protocol,
    table = '',
    chain = '',
  ): Promise<string> {
    return post<string>('/export', protocol, { table, chain });
  },
  importRules(protocol: Protocol, rule: string): Promise<null> {
    return post<null>('/import', protocol, { rule });
  },
  exec(protocol: Protocol, args: string): Promise<string> {
    return post<string>('/exec', protocol, { args });
  },
  insertRule(
    protocol: Protocol,
    table: TableName,
    chain: string,
    args: string,
  ): Promise<null> {
    return post<null>('/insertRule', protocol, { table, chain, args });
  },
  appendRule(
    protocol: Protocol,
    table: TableName,
    chain: string,
    args: string,
  ): Promise<null> {
    return post<null>('/appendRule', protocol, { table, chain, args });
  },
  replaceRule(
    protocol: Protocol,
    table: TableName,
    chain: string,
    id: string,
    rule: string,
  ): Promise<null> {
    return post<null>('/replaceRule', protocol, { table, chain, id, rule });
  },
  saveRules(protocol: Protocol): Promise<SaveRulesResponse> {
    return post<SaveRulesResponse>('/saveRules', protocol);
  },
};

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    return err.message;
  }
  if (err instanceof Error) {
    return err.message;
  }
  return String(err);
}
