import { AlertDialog as BaseAlert } from "@base-ui/react/alert-dialog";
import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import clsx from "clsx";
import { X } from "lucide-react";
import { type ReactNode, type RefObject, useState } from "react";
import { useI18n } from "@/i18n/i18n";
import { Button, IconButton } from "./Button";
import { TextField } from "./Field";

export const backdrop =
  "fixed inset-0 z-40 bg-scrim transition-opacity duration-150 data-starting-style:opacity-0 data-ending-style:opacity-0";
export const popup =
  "flex flex-col overflow-hidden rounded-xl bg-canvas text-ink shadow-dialog outline-none transition-[opacity,scale] duration-150 data-starting-style:scale-98 data-starting-style:opacity-0 data-ending-style:scale-98 data-ending-style:opacity-0";
const viewport = "fixed inset-0 z-40 flex items-center justify-center";

const content = "min-h-0 flex-1 overflow-y-auto p-6 max-sm:p-4 focus-visible:-outline-offset-3";

export type DialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  /** Next to the title: the standard and advanced modes, for instance. */
  toolbar?: ReactNode;
  /** `workspace` takes 90 % of the screen, for creations. */
  size?: "form" | "workspace";
  footer?: ReactNode;
  /** While a request is on its way, the window stays: its answer must not close another one. */
  busy?: boolean;
  /** The field to fill in first. On a touch screen, the keyboard waits for a tap. */
  initialFocus?: RefObject<HTMLElement | null>;
  children: ReactNode;
};

export function Dialog({
  open,
  onOpenChange,
  title,
  description,
  toolbar,
  size = "form",
  footer,
  busy = false,
  initialFocus,
  children,
}: DialogProps) {
  const { t } = useI18n();
  const wide = size === "workspace";
  return (
    <BaseDialog.Root open={open} onOpenChange={(next) => (next || !busy) && onOpenChange(next)}>
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className={backdrop} />
        <BaseDialog.Viewport className={viewport}>
          <BaseDialog.Popup
            initialFocus={(how) => (how === "touch" ? true : (initialFocus?.current ?? true))}
            className={clsx(
              popup,
              wide
                ? "h-[90dvh] w-[90vw] max-sm:h-dvh max-sm:w-screen max-sm:rounded-none"
                : "max-h-[90dvh] w-[min(36rem,calc(100vw-2rem))]",
            )}
          >
            <header className="flex flex-none flex-wrap items-center gap-x-4 gap-y-2 border-line border-b bg-surface py-2.5 pr-3 pl-6 max-sm:pl-4">
              <div className="min-w-0 flex-1">
                <BaseDialog.Title className="heading m-0 text-xl">{title}</BaseDialog.Title>
                {description && (
                  <BaseDialog.Description className="m-0 text-muted text-sm">
                    {description}
                  </BaseDialog.Description>
                )}
              </div>
              {toolbar}
              <BaseDialog.Close
                render={
                  <IconButton label={t.close}>
                    <X aria-hidden size={20} />
                  </IconButton>
                }
              />
            </header>
            {/* biome-ignore lint/a11y/noNoninteractiveTabindex: a box that scrolls must be reachable by keyboard */}
            <div tabIndex={0} className={content}>
              {children}
            </div>
            {footer && (
              <footer className="flex flex-none flex-wrap justify-end gap-2.5 border-line border-t bg-surface px-5 py-3">
                {footer}
              </footer>
            )}
          </BaseDialog.Popup>
        </BaseDialog.Viewport>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}

export type ConfirmDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** A question that names the object: « Supprimer sauvegarde ? ». */
  title: string;
  /** What will be lost, and what stays. */
  children: ReactNode;
  /** The verb of the action, never « OK ». */
  action: string;
  onConfirm: () => void;
  danger?: boolean;
  busy?: boolean;
  /** For a loss that cannot be undone: the name must be typed first. */
  typeName?: string;
};

export function ConfirmDialog({ open, onOpenChange, ...rest }: ConfirmDialogProps) {
  return (
    <BaseAlert.Root open={open} onOpenChange={(next) => (next || !rest.busy) && onOpenChange(next)}>
      <BaseAlert.Portal>
        <BaseAlert.Backdrop className={backdrop} />
        <BaseAlert.Viewport className={clsx(viewport, "max-sm:items-end")}>
          <BaseAlert.Popup
            className={clsx(
              popup,
              "max-h-[90dvh] w-[min(30rem,calc(100vw-2rem))] bg-surface",
              // On a phone, it comes from the bottom, under the thumb.
              "max-sm:w-screen max-sm:rounded-b-none max-sm:pb-[env(safe-area-inset-bottom)]",
            )}
          >
            <ConfirmBody {...rest} />
          </BaseAlert.Popup>
        </BaseAlert.Viewport>
      </BaseAlert.Portal>
    </BaseAlert.Root>
  );
}

// Its own component, so that the typed name is forgotten when the dialog closes.
function ConfirmBody({
  title,
  children,
  action,
  onConfirm,
  danger,
  busy,
  typeName,
}: Omit<ConfirmDialogProps, "open" | "onOpenChange">) {
  const { t } = useI18n();
  const [typed, setTyped] = useState("");
  const ready = !typeName || typed === typeName;
  return (
    <form
      className="flex flex-col gap-4 overflow-y-auto p-6"
      onSubmit={(e) => {
        e.preventDefault();
        if (ready && !busy) onConfirm();
      }}
    >
      <BaseAlert.Title className="heading m-0 text-xl">{title}</BaseAlert.Title>
      <BaseAlert.Description render={<div />}>{children}</BaseAlert.Description>
      {typeName && (
        <TextField
          label={t.confirm.typeName(typeName)}
          mono
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          value={typed}
          onValueChange={setTyped}
        />
      )}
      <div className="flex flex-wrap justify-end gap-2.5 max-sm:flex-col-reverse">
        <BaseAlert.Close render={<Button>{t.cancel}</Button>} />
        <Button type="submit" variant={danger ? "danger" : "primary"} disabled={!ready} busy={busy}>
          {action}
        </Button>
      </div>
    </form>
  );
}
