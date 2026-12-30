import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, ask, type Instance } from "@/api/client";
import { instancesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { Notice } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import { useRights } from "./rights";

/** Offers to export the databases that only have a copy of their files, once and for all. */
export function ExportOffer({ instance }: { instance?: string }) {
  const { t } = useI18n();
  const { can } = useRights();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const { data } = useQuery(instancesQuery);
  const [busy, setBusy] = useState<"export" | "none">();
  const some = (data?.items ?? []).filter((i) => i.exportable && (!instance || i.name === instance));
  if (!some.length || !can("admin")) return null;
  const names = some.map((i) => i.name);

  const choose = async (choice: "export" | "none") => {
    setBusy(choice);
    try {
      const change = (i: Instance) =>
        ask(
          api.PATCH("/instances/{name}", {
            params: { path: { name: i.name } },
            body: { backup_export: choice === "none" ? "none" : i.exportable },
          }),
        );
      for (const i of some) await change(i);
      toast.success(choice === "none" ? t.backups.offer.refused : t.backups.offer.accepted(names));
    } catch (error) {
      toast.failure(t.backups.offer.failed, errorText(error));
    } finally {
      setBusy(undefined);
      client.invalidateQueries({ queryKey: instancesQuery.queryKey });
    }
  };
  return (
    <Notice
      title={t.backups.offer.title(names)}
      actions={
        <>
          <Button
            variant="primary"
            busy={busy === "export"}
            disabled={!!busy}
            onClick={() => choose("export")}
          >
            {t.backups.offer.accept}
          </Button>
          <Button busy={busy === "none"} disabled={!!busy} onClick={() => choose("none")}>
            {t.backups.offer.refuse}
          </Button>
        </>
      }
    >
      {t.backups.offer.hint}
    </Notice>
  );
}
