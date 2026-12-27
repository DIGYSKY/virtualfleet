import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, ask } from "@/api/client";
import { domainsQuery, entrypointsQuery } from "@/api/queries";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";

/** Puts back the records of a subdomain, or tries again what failed. */
export function useRepair() {
  const { t } = useI18n();
  const toast = useToast();
  const client = useQueryClient();
  const errorText = useErrorText();
  const [repairing, setRepairing] = useState("");
  const repair = async (host: string) => {
    setRepairing(host);
    try {
      const d = await ask(api.POST("/subdomains/{host}/repair", { params: { path: { host } } }));
      await client.invalidateQueries({ queryKey: domainsQuery.queryKey });
      client.invalidateQueries({ queryKey: entrypointsQuery.queryKey });
      if (d.state === "online") toast.success(t.subdomains.repaired(host));
      else if (d.state === "pending") toast.success(t.subdomains.onItsWay(host));
      else toast.failure(t.subdomains.repairFailed(host), d.problem ?? t.subdomains.states[d.state]);
    } catch (error) {
      toast.failure(t.subdomains.repairFailed(host), errorText(error));
    } finally {
      setRepairing("");
    }
  };
  return { repair, repairing };
}
