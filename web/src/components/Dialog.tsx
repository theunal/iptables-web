import { createSignal, For, onSettled, Show } from 'solid-js';
import { useApp } from '../useApp';
import type {
  ConfirmModal,
  ModalState,
  OutputModal,
  PromptModal,
  ToastMessage,
} from '../modal';

export function ToastHost(props: {
  toasts: ToastMessage[];
  onDismiss: (id: number) => void;
}) {
  const ctx = useApp();
  return (
    <div class="toast-host" aria-live="polite">
      <For each={props.toasts}>
        {(toast) => (
          <div class={['toast', `toast-${toast.kind}`]} role="status">
            <span>{toast.message}</span>
            <button
              type="button"
              class="toast-close"
              aria-label={ctx.t('close')}
              onClick={() => props.onDismiss(toast.id)}
            >
              ×
            </button>
          </div>
        )}
      </For>
    </div>
  );
}

export function ModalHost(props: {
  modal: NonNullable<ModalState>;
  onClose: () => void;
}) {
  return (
    <div
      class="modal-backdrop"
      role="presentation"
      onClick={(e) => {
        if (e.target === e.currentTarget) {
          props.onClose();
        }
      }}
    >
      <div class="modal" role="dialog" aria-modal="true" aria-label={props.modal.title}>
        {props.modal.kind === 'confirm' && (
          <ConfirmDialog modal={props.modal} onClose={props.onClose} />
        )}
        {props.modal.kind === 'prompt' && (
          <PromptDialog modal={props.modal} onClose={props.onClose} />
        )}
        {props.modal.kind === 'output' && (
          <OutputDialog modal={props.modal} onClose={props.onClose} />
        )}
      </div>
    </div>
  );
}

function CloseButton(props: { onClose: () => void }) {
  const ctx = useApp();
  return (
    <button
      type="button"
      class="icon-btn"
      aria-label={ctx.t('close')}
      onClick={props.onClose}
    >
      ×
    </button>
  );
}

function ConfirmDialog(props: { modal: ConfirmModal; onClose: () => void }) {
  const ctx = useApp();
  return (
    <>
      <header class="modal-header">
        <h2>{props.modal.title}</h2>
        <CloseButton onClose={props.onClose} />
      </header>
      <div class="modal-body">
        <p class="confirm-message">{props.modal.message}</p>
      </div>
      <footer class="modal-footer">
        <button type="button" class="btn btn-ghost" onClick={props.onClose}>
          {ctx.t('cancel')}
        </button>
        <button
          type="button"
          class={['btn', props.modal.danger ? 'btn-danger' : 'btn-primary']}
          onClick={() => {
            const run = props.modal.onConfirm;
            props.onClose();
            run();
          }}
        >
          {props.modal.confirmLabel ?? ctx.t('confirm')}
        </button>
      </footer>
    </>
  );
}

function PromptDialog(props: { modal: PromptModal; onClose: () => void }) {
  const ctx = useApp();
  const [value, setValue] = createSignal(props.modal.initial ?? '');
  let fieldEl: HTMLInputElement | HTMLTextAreaElement | undefined;

  onSettled(() => {
    fieldEl?.focus();
  });

  const submit = () => {
    const current = value();
    if (current.trim().length === 0) {
      return;
    }
    const run = props.modal.onSubmit;
    props.onClose();
    run(current);
  };

  return (
    <form
      class="modal-form"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <header class="modal-header">
        <h2>{props.modal.title}</h2>
        <CloseButton onClose={props.onClose} />
      </header>
      <div class="modal-body">
        <Show when={props.modal.prefix}>
          <div class="prompt-prefix">
            <code>{props.modal.prefix}</code>
          </div>
        </Show>
        <Show
          when={props.modal.multiline}
          fallback={
            <input
              ref={(el) => {
                fieldEl = el;
              }}
              class="text-input"
              type="text"
              autocomplete="off"
              spellcheck={false}
              value={value()}
              placeholder={props.modal.placeholder ?? ''}
              onInput={(e) => setValue(e.currentTarget.value)}
            />
          }
        >
          <textarea
            ref={(el) => {
              fieldEl = el;
            }}
            class="text-area"
            rows={9}
            spellcheck={false}
            value={value()}
            placeholder={props.modal.placeholder ?? ''}
            onInput={(e) => setValue(e.currentTarget.value)}
          />
        </Show>
        <Show when={props.modal.hint}>
          <p class="hint">{props.modal.hint}</p>
        </Show>
      </div>
      <footer class="modal-footer">
        <button type="button" class="btn btn-ghost" onClick={props.onClose}>
          {ctx.t('cancel')}
        </button>
        <button
          type="submit"
          class="btn btn-primary"
          disabled={value().trim().length === 0}
        >
          {props.modal.confirmLabel ?? ctx.t('save')}
        </button>
      </footer>
    </form>
  );
}

async function copyToClipboard(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fall through to the legacy path.
  }
  try {
    const area = document.createElement('textarea');
    area.value = text;
    area.setAttribute('readonly', '');
    area.className = 'clipboard-helper';
    document.body.appendChild(area);
    area.select();
    const ok = document.execCommand('copy');
    area.remove();
    return ok;
  } catch {
    return false;
  }
}

function OutputDialog(props: { modal: OutputModal; onClose: () => void }) {
  const ctx = useApp();
  const [status, setStatus] = createSignal<'idle' | 'copied' | 'failed'>('idle');

  const handleCopy = async () => {
    const ok = await copyToClipboard(props.modal.content);
    setStatus(ok ? 'copied' : 'failed');
  };

  const handleDownload = () => {
    const blob = new Blob([props.modal.content], {
      type: 'text/plain;charset=utf-8',
    });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = props.modal.filename ?? 'iptables-rules.txt';
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
  };

  return (
    <>
      <header class="modal-header">
        <h2>{props.modal.title}</h2>
        <CloseButton onClose={props.onClose} />
      </header>
      <div class="modal-body modal-body-output">
        <pre class="code-block">{props.modal.content}</pre>
        <Show when={status() !== 'idle'}>
          <p class={['copy-status', { error: status() === 'failed' }]}>
            {status() === 'copied' ? ctx.t('copied') : ctx.t('copyFailed')}
          </p>
        </Show>
      </div>
      <footer class="modal-footer">
        <button type="button" class="btn" onClick={() => void handleCopy()}>
          {ctx.t('copy')}
        </button>
        <Show when={props.modal.filename}>
          <button type="button" class="btn" onClick={handleDownload}>
            {ctx.t('download')}
          </button>
        </Show>
        <button type="button" class="btn btn-primary" onClick={props.onClose}>
          {ctx.t('close')}
        </button>
      </footer>
    </>
  );
}
