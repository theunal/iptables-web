import { createSignal, onSettled, Show } from 'solid-js';
import { api, errorMessage } from './api';
import { AppContext, type AppContextValue } from './context';
import { Header } from './components/Header';
import { TableTabs } from './components/TableTabs';
import { RuleWorkspace } from './components/RuleWorkspace';
import { ModalHost, ToastHost } from './components/Dialog';
import {
  detectLanguage,
  persistLanguage,
  translate,
  type Lang,
  type MessageKey,
} from './i18n';
import type { ModalState, ToastMessage } from './modal';
import type { ListRuleResponse, Protocol, TableName } from './types';

function commandBinary(protocol: Protocol): string {
  return protocol === 'ipv6' ? 'ip6tables' : 'iptables';
}

export function App() {
  const [lang, setLang] = createSignal<Lang>(detectLanguage());
  const [protocol, setProtocol] = createSignal<Protocol>('ipv4');
  const [table, setTable] = createSignal<TableName>('filter');
  const [data, setData] = createSignal<ListRuleResponse | null>(null);
  const [loading, setLoading] = createSignal(true);
  const [error, setError] = createSignal<string | null>(null);
  const [version, setVersion] = createSignal('');
  const [enableExec, setEnableExec] = createSignal(false);
  const [saveV4, setSaveV4] = createSignal(false);
  const [saveV6, setSaveV6] = createSignal(false);
  const [modal, setModal] = createSignal<ModalState>(null);
  const [toasts, setToasts] = createSignal<ToastMessage[]>([]);

  let loadSeq = 0;
  let toastSeq = 0;

  const t = (key: MessageKey, vars?: Record<string, string | number>) =>
    translate(lang(), key, vars);

  const applyDocumentLanguage = (next: Lang) => {
    document.documentElement.lang = next;
    document.title = `${translate(next, 'appTitle')} — ${translate(next, 'appSubtitle')}`;
  };

  const changeLanguage = (next: Lang) => {
    persistLanguage(next);
    applyDocumentLanguage(next);
    setLang(next);
  };

  const closeModal = () => setModal(null);

  const notify = (kind: ToastMessage['kind'], message: string) => {
    const id = ++toastSeq;
    setToasts((list) => [...list, { id, kind, message }]);
    window.setTimeout(() => {
      setToasts((list) => list.filter((item) => item.id !== id));
    }, 4000);
  };

  const notifyError = (err: unknown) => notify('error', errorMessage(err));

  const dismissToast = (id: number) => {
    setToasts((list) => list.filter((item) => item.id !== id));
  };

  const loadRules = async (proto: Protocol, tbl: TableName) => {
    const seq = ++loadSeq;
    setLoading(true);
    setError(null);
    try {
      const result = await api.listRule(proto, tbl);
      if (seq !== loadSeq) {
        return;
      }
      setData(result);
    } catch (err) {
      if (seq !== loadSeq) {
        return;
      }
      setData(null);
      setError(errorMessage(err));
    } finally {
      if (seq === loadSeq) {
        setLoading(false);
      }
    }
  };

  const refresh = () => {
    void loadRules(protocol(), table());
  };

  const changeProtocol = (next: Protocol) => {
    if (next === protocol()) {
      return;
    }
    setProtocol(next);
    void loadRules(next, table());
    void api
      .version(next)
      .then((value) => setVersion(value))
      .catch(() => setVersion(''));
  };

  const changeTable = (next: TableName) => {
    if (next === table()) {
      return;
    }
    setTable(next);
    void loadRules(protocol(), next);
  };

  const runMutation = async (
    successKey: MessageKey,
    action: () => Promise<unknown>,
    proto: Protocol,
    tbl: TableName,
  ) => {
    try {
      await action();
      notify('success', t(successKey));
      await loadRules(proto, tbl);
    } catch (err) {
      notifyError(err);
    }
  };

  const insertRule = (tbl: TableName, chain: string) => {
    const p = protocol();
    setModal({
      kind: 'prompt',
      title: t('insertRuleTitle'),
      prefix: `${commandBinary(p)} -t ${tbl} -I ${chain}`,
      placeholder: t('ruleArgsPlaceholder'),
      hint: t('ruleArgsHint'),
      onSubmit: (value) => {
        void runMutation(
          'insertSuccess',
          () => api.insertRule(p, tbl, chain, value),
          p,
          tbl,
        );
      },
    });
  };

  const appendRule = (tbl: TableName, chain: string) => {
    const p = protocol();
    setModal({
      kind: 'prompt',
      title: t('appendRuleTitle'),
      prefix: `${commandBinary(p)} -t ${tbl} -A ${chain}`,
      placeholder: t('ruleArgsPlaceholder'),
      hint: t('ruleArgsHint'),
      onSubmit: (value) => {
        void runMutation(
          'appendSuccess',
          () => api.appendRule(p, tbl, chain, value),
          p,
          tbl,
        );
      },
    });
  };

  const editRule = (tbl: TableName, chain: string, id: string) => {
    const p = protocol();
    void (async () => {
      try {
        const info = await api.getRuleInfo(p, tbl, chain, id);
        setModal({
          kind: 'prompt',
          title: t('editRuleTitleWith', { table: tbl, chain, id }),
          prefix: `${commandBinary(p)} -t ${tbl} -R ${chain} ${id}`,
          initial: info,
          placeholder: t('ruleArgsPlaceholder'),
          hint: t('editRuleHint'),
          multiline: true,
          confirmLabel: t('save'),
          onSubmit: (value) => {
            void runMutation(
              'updateSuccess',
              () => api.replaceRule(p, tbl, chain, id, value),
              p,
              tbl,
            );
          },
        });
      } catch (err) {
        notifyError(err);
      }
    })();
  };

  const zeroChain = (tbl: TableName, chain: string) => {
    const p = protocol();
    setModal({
      kind: 'confirm',
      title: t('confirmTitle'),
      message: t('confirmZeroChain', { table: tbl, chain }),
      onConfirm: () => {
        void runMutation(
          'countersZeroed',
          () => api.flushMetrics(p, tbl, chain, ''),
          p,
          tbl,
        );
      },
    });
  };

  const zeroRule = (tbl: TableName, chain: string, id: string) => {
    const p = protocol();
    setModal({
      kind: 'confirm',
      title: t('confirmTitle'),
      message: t('confirmZeroRule', { table: tbl, chain, id }),
      onConfirm: () => {
        void runMutation(
          'countersZeroed',
          () => api.flushMetrics(p, tbl, chain, id),
          p,
          tbl,
        );
      },
    });
  };

  const flushChain = (tbl: TableName, chain: string) => {
    const p = protocol();
    setModal({
      kind: 'confirm',
      title: t('confirmTitle'),
      message: t('confirmFlushChain', { table: tbl, chain }),
      danger: true,
      onConfirm: () => {
        void runMutation(
          'flushRuleSuccess',
          () => api.flushRule(p, tbl, chain),
          p,
          tbl,
        );
      },
    });
  };

  const deleteRule = (tbl: TableName, chain: string, id: string) => {
    const p = protocol();
    setModal({
      kind: 'confirm',
      title: t('confirmTitle'),
      message: t('confirmDeleteRule', { table: tbl, chain, id }),
      danger: true,
      onConfirm: () => {
        void runMutation(
          'deleteSuccess',
          () => api.deleteRule(p, tbl, chain, id),
          p,
          tbl,
        );
      },
    });
  };

  const flushAllRules = () => {
    const p = protocol();
    const tbl = table();
    setModal({
      kind: 'confirm',
      title: t('confirmTitle'),
      message: t('confirmFlushAll'),
      danger: true,
      onConfirm: () => {
        void runMutation('flushRuleSuccess', () => api.flushRule(p, '', ''), p, tbl);
      },
    });
  };

  const flushTable = (tbl: TableName) => {
    const p = protocol();
    setModal({
      kind: 'confirm',
      title: t('confirmTitle'),
      message: t('confirmFlushTable', { table: tbl }),
      danger: true,
      onConfirm: () => {
        void runMutation('flushRuleSuccess', () => api.flushRule(p, tbl, ''), p, tbl);
      },
    });
  };

  const zeroAll = () => {
    const p = protocol();
    const tbl = table();
    setModal({
      kind: 'confirm',
      title: t('confirmTitle'),
      message: t('confirmZeroAll'),
      onConfirm: () => {
        void runMutation(
          'countersZeroed',
          () => api.flushMetrics(p, '', '', ''),
          p,
          tbl,
        );
      },
    });
  };

  const zeroTable = (tbl: TableName) => {
    const p = protocol();
    setModal({
      kind: 'confirm',
      title: t('confirmTitle'),
      message: t('confirmZeroTable', { table: tbl }),
      onConfirm: () => {
        void runMutation(
          'countersZeroed',
          () => api.flushMetrics(p, tbl, '', ''),
          p,
          tbl,
        );
      },
    });
  };

  const dropEmptyChains = () => {
    const p = protocol();
    const tbl = table();
    setModal({
      kind: 'confirm',
      title: t('confirmTitle'),
      message: t('confirmDropEmpty'),
      onConfirm: () => {
        void runMutation(
          'emptyChainsDeleted',
          () => api.flushEmptyCustomChain(p),
          p,
          tbl,
        );
      },
    });
  };

  const viewTable = (tbl: TableName) => {
    const p = protocol();
    void (async () => {
      try {
        const content = await api.listExec(p, tbl, '');
        setModal({
          kind: 'output',
          title: t('savedRulesTitle', { table: tbl, protocol: p }),
          content,
          filename: `${commandBinary(p)}-${tbl}.rules`,
        });
      } catch (err) {
        notifyError(err);
      }
    })();
  };

  const viewChainCommand = (tbl: TableName, chain: string) => {
    const p = protocol();
    void (async () => {
      try {
        const content = await api.listExec(p, tbl, chain);
        setModal({
          kind: 'output',
          title: t('savedChainTitle', { table: tbl, chain, protocol: p }),
          content,
          filename: `${commandBinary(p)}-${tbl}-${chain}.txt`,
        });
      } catch (err) {
        notifyError(err);
      }
    })();
  };

  const saveRules = () => {
    const p = protocol();
    void (async () => {
      try {
        const result = await api.saveRules(p);
        notify('success', t('saveRulesSuccess', { path: result.path }));
      } catch (err) {
        notifyError(err);
      }
    })();
  };

  const runCommand = () => {
    if (!enableExec()) {
      notify('error', t('execDisabled'));
      return;
    }
    const p = protocol();
    setModal({
      kind: 'prompt',
      title: t('execTitle'),
      prefix: commandBinary(p),
      placeholder: t('execPlaceholder'),
      hint: t('execHint'),
      confirmLabel: t('runCommand'),
      onSubmit: (value) => {
        void (async () => {
          try {
            const output = await api.exec(p, value);
            if (output) {
              setModal({
                kind: 'output',
                title: t('commandOutput'),
                content: output,
              });
            } else {
              notify('success', t('commandSuccess'));
            }
          } catch (err) {
            notifyError(err);
          }
        })();
      },
    });
  };

  const exportAll = () => {
    const p = protocol();
    void (async () => {
      try {
        const content = await api.exportRules(p, '', '');
        setModal({
          kind: 'output',
          title: t('exportedRulesTitle', { protocol: p }),
          content,
          filename: `iptables-rules-${p}.txt`,
        });
      } catch (err) {
        notifyError(err);
      }
    })();
  };

  const importRules = () => {
    const p = protocol();
    const tbl = table();
    setModal({
      kind: 'prompt',
      title: t('importTitle'),
      placeholder: t('importPlaceholder'),
      hint: t('importHint'),
      multiline: true,
      confirmLabel: t('importConfirm'),
      onSubmit: (value) => {
        void runMutation('importSuccess', () => api.importRules(p, value), p, tbl);
      },
    });
  };

  const ctx: AppContextValue = {
    lang,
    changeLanguage,
    t,
    protocol,
    changeProtocol,
    table,
    changeTable,
    data,
    loading,
    error,
    version,
    enableExec,
    canSaveRules: () => (protocol() === 'ipv6' ? saveV6() : saveV4()),
    saveRules,
    refresh,
    insertRule,
    appendRule,
    editRule,
    zeroChain,
    zeroRule,
    flushChain,
    deleteRule,
    flushAllRules,
    flushTable,
    zeroAll,
    zeroTable,
    dropEmptyChains,
    viewTable,
    viewChainCommand,
    runCommand,
    exportAll,
    importRules,
  };

  onSettled(() => {
    applyDocumentLanguage(lang());
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setModal(null);
      }
    };
    window.addEventListener('keydown', onKeyDown);

    void api
      .config()
      .then((cfg) => {
        setEnableExec(Boolean(cfg.enableExec));
        setSaveV4(Boolean(cfg.saveV4));
        setSaveV6(Boolean(cfg.saveV6));
      })
      .catch(() => {});
    void api
      .version(protocol())
      .then((value) => setVersion(value))
      .catch(() => setVersion(''));
    void loadRules(protocol(), table());

    return () => window.removeEventListener('keydown', onKeyDown);
  });

  return (
    <AppContext value={ctx}>
      <div class="app-shell">
        <Header />
        <TableTabs />
        <RuleWorkspace />
        <Show when={modal()} keyed>
          {(current) => <ModalHost modal={current} onClose={closeModal} />}
        </Show>
        <ToastHost toasts={toasts()} onDismiss={dismissToast} />
      </div>
    </AppContext>
  );
}
