import { Toast as BaseToast } from "@base-ui/react/toast";
import clsx from "clsx";
import { CircleAlert, CircleCheck, X } from "lucide-react";
import type { ReactNode } from "react";
import { useI18n } from "@/i18n/i18n";
import { IconButton } from "./Button";

export function ToastProvider({
  internal,
  children,
}: {
  /** What to offer after an error of VirtualFleet itself. */
  internal?: ReactNode;
  children: ReactNode;
}) {
  return (
    <BaseToast.Provider>
      {children}
      <BaseToast.Portal>
        <Stack internal={internal} />
      </BaseToast.Portal>
    </BaseToast.Provider>
  );
}

/**
 * The end of an action, in a corner. A failure stays until it is closed.
 * Nothing goes only here: the task log keeps everything.
 */
export function useToast() {
  const manager = BaseToast.useToastManager();
  return {
    success: (title: string, description?: string) => manager.add({ title, description, type: "success" }),
    failure: (title: string, description?: string) =>
      manager.add({ title, description, type: "failure", timeout: 0 }),
  };
}

function Stack({ internal }: { internal?: ReactNode }) {
  const { t } = useI18n();
  const { toasts } = BaseToast.useToastManager();
  return (
    <BaseToast.Viewport
      aria-label={t.notifications}
      className="fixed left-4 z-60 max-sm:top-4 sm:bottom-4 flex w-[min(24rem,calc(100vw-2rem))] flex-col gap-2 outline-none"
    >
      {toasts.map((toast) => {
        const failed = toast.type === "failure";
        const Icon = failed ? CircleAlert : CircleCheck;
        return (
          <BaseToast.Root
            key={toast.id}
            toast={toast}
            className="rounded-lg border border-line bg-surface text-ink shadow-popup transition-opacity duration-150 data-starting-style:opacity-0 data-ending-style:opacity-0"
          >
            <BaseToast.Content className="flex items-start gap-3 py-3 pr-2 pl-4">
              <Icon
                aria-hidden
                size={20}
                className={clsx("mt-0.5 flex-none", failed ? "text-danger" : "text-success")}
              />
              <div className="min-w-0 flex-1 py-px">
                <BaseToast.Title className="m-0 font-semibold text-base" />
                <BaseToast.Description className="m-0 break-words text-muted text-sm" />
                {failed && String(toast.description ?? "").startsWith(t.errors.internal) && (
                  <div className="mt-1 text-sm">{internal}</div>
                )}
              </div>
              <BaseToast.Close
                render={
                  <IconButton label={t.close} size="sm">
                    <X aria-hidden size={16} />
                  </IconButton>
                }
              />
            </BaseToast.Content>
          </BaseToast.Root>
        );
      })}
    </BaseToast.Viewport>
  );
}
