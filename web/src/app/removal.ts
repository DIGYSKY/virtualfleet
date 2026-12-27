import { type QueryKey, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useToast } from "@/components/Toast";
import { useErrorText } from "./actions";

/** Deletes something at once, behind a confirmation. The target stays known while the window closes. */
export function useRemoval<T>({
  call,
  done,
  failed,
  refresh,
}: {
  call: (target: T) => Promise<unknown>;
  done: (target: T) => string;
  failed: (target: T) => string;
  refresh: readonly QueryKey[];
}) {
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [target, setTarget] = useState<T>();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const confirm = async () => {
    if (target === undefined) return;
    setBusy(true);
    try {
      await call(target);
      toast.success(done(target));
      setOpen(false);
      for (const queryKey of refresh) client.invalidateQueries({ queryKey });
    } catch (error) {
      toast.failure(failed(target), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  return {
    target,
    ask: (next: T) => {
      setTarget(() => next);
      setOpen(true);
    },
    dialog: { open, onOpenChange: setOpen, busy, danger: true, onConfirm: confirm },
  };
}
