import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, ask, type Routine } from "@/api/client";
import { routinesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { ConfirmDialog } from "@/components/Dialog";
import { MoreMenu } from "@/components/MoreMenu";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { actionIcons, useErrorText } from "./actions";
import { RoutineDialog } from "./RoutineDialog";
import { useRemoval } from "./removal";
import { useRights } from "./rights";
import { isGoing } from "./routines";

/** The buttons of a routine, with their windows. */
export function RoutineActions({ r, size, onRemoved }: { r: Routine; size?: "sm"; onRemoved?: () => void }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [asking, setAsking] = useState(false);
  const [editing, setEditing] = useState(false);
  const [round, setRound] = useState(0);
  const params = { path: { name: r.name } };
  const removal = useRemoval<Routine>({
    call: async () => {
      await ask(api.DELETE("/routines/{name}", { params }));
      onRemoved?.();
    },
    done: () => t.routines.removed(r.name),
    failed: () => t.routines.removeFailed(r.name),
    refresh: [routinesQuery.queryKey],
  });
  const run = async () => {
    setAsking(true);
    try {
      await ask(api.POST("/routines/{name}/run", { params }));
      toast.success(t.routines.ran(r.name));
      await client.invalidateQueries({ queryKey: routinesQuery.queryKey });
    } catch (error) {
      toast.failure(t.routines.runFailed(r.name), errorText(error));
    } finally {
      setAsking(false);
    }
  };
  return (
    <>
      <Button
        size={size}
        busy={asking}
        disabled={isGoing(r.last)}
        denied={denied("operator")}
        aria-label={t.routines.runOf(r.name)}
        onClick={run}
      >
        {t.routines.run}
      </Button>
      <Button
        size={size}
        denied={denied("admin")}
        aria-label={t.routines.editOf(r.name)}
        onClick={() => {
          setRound(round + 1);
          setEditing(true);
        }}
      >
        {t.routines.edit}
      </Button>
      {size ? (
        <Button
          size={size}
          className="text-danger!"
          denied={denied("admin")}
          aria-label={t.routines.removeOf(r.name)}
          onClick={() => removal.ask(r)}
        >
          {t.routines.remove}
        </Button>
      ) : (
        <MoreMenu
          actions={[
            {
              label: t.routines.remove,
              icon: actionIcons.delete,
              danger: true,
              denied: denied("admin"),
              onSelect: () => removal.ask(r),
            },
          ]}
        />
      )}
      <RoutineDialog key={round} open={editing} onOpenChange={setEditing} edited={r} />
      <ConfirmDialog {...removal.dialog} title={t.routines.removeTitle(r.name)} action={t.routines.remove}>
        {t.routines.removeBody}
      </ConfirmDialog>
    </>
  );
}
