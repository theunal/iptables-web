export interface ConfirmModal {
  kind: 'confirm';
  title: string;
  message: string;
  confirmLabel?: string;
  danger?: boolean;
  onConfirm: () => void;
}

export interface PromptModal {
  kind: 'prompt';
  title: string;
  prefix?: string;
  placeholder?: string;
  hint?: string;
  initial?: string;
  multiline?: boolean;
  confirmLabel?: string;
  onSubmit: (value: string) => void;
}

export interface OutputModal {
  kind: 'output';
  title: string;
  content: string;
  filename?: string;
}

export type ModalState = ConfirmModal | PromptModal | OutputModal | null;

export interface ToastMessage {
  id: number;
  kind: 'success' | 'error' | 'info';
  message: string;
}
