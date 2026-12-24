import type { ReactNode } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import { Info, X } from "lucide-react";
import { StatusPill, type StatusTone } from "./blocks";

export type BadgeTone = "success" | "danger" | "muted" | "info" | "warning";

// 旧调用点用的是 success/danger/warning 这套命名，统一映射到 StatusPill 的语义色，
// 实现只保留一份。
const TONE_MAP: Record<BadgeTone, StatusTone> = {
  success: "ok",
  danger: "danger",
  muted: "muted",
  info: "info",
  warning: "warn",
};

export function StatusBadge({ tone, children }: { tone: BadgeTone; children: ReactNode }) {
  return <StatusPill tone={TONE_MAP[tone]}>{children}</StatusPill>;
}

export function DemoNotice({ children }: { children: ReactNode }) {
  return (
    <div className="flex items-start gap-2 rounded-lg border border-info/20 bg-info/5 px-3 py-2 text-caption text-muted-foreground">
      <Info className="mt-0.5 size-3.5 shrink-0 text-info" />
      <span>{children}</span>
    </div>
  );
}

export function Modal({
  title,
  description,
  onClose,
  children,
  footer,
  wide = false,
}: {
  title: string;
  description?: ReactNode;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
  wide?: boolean;
}) {
  // 使用 Radix Dialog：自带焦点陷阱、Esc 关闭、遮罩点击关闭与 aria 语义。
  return (
    <Dialog.Root open onOpenChange={(open) => { if (!open) onClose(); }}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/40" />
        <Dialog.Content className={`fixed top-1/2 left-1/2 z-50 flex max-h-[85vh] w-[calc(100%-2rem)] ${wide ? "max-w-4xl" : "max-w-xl"} -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-2xl border border-surface-border bg-card shadow-[var(--floating-shadow)] focus:outline-none`}>
          <header className="flex items-start justify-between gap-4 border-b border-border px-5 py-4">
            <div>
              <Dialog.Title className="text-title-sm font-semibold">{title}</Dialog.Title>
              {description ? (
                <Dialog.Description className="mt-1 text-caption text-muted-foreground">{description}</Dialog.Description>
              ) : null}
            </div>
            <Dialog.Close asChild>
              <button
                type="button"
                className="rounded-md p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
                aria-label="关闭"
              >
                <X className="size-4" />
              </button>
            </Dialog.Close>
          </header>
          <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">{children}</div>
          {footer ? <footer className="flex justify-end gap-2 border-t border-border px-5 py-3">{footer}</footer> : null}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}