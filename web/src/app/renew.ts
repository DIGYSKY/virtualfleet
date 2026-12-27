import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, ask } from "@/api/client";
import { entrypointsQuery } from "@/api/queries";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";

/** Asks for an automatic certificate again, once the cause of a failure is gone. */
export function useRenew() {
  const { t } = useI18n();
  const toast = useToast();
  const client = useQueryClient();
  const errorText = useErrorText();
  const [renewing, setRenewing] = useState("");
  const renew = async (name: string) => {
    setRenewing(name);
    try {
      await ask(api.POST("/entrypoints/{name}/certificate", { params: { path: { name } } }));
      await client.invalidateQueries({ queryKey: entrypointsQuery.queryKey });
      toast.success(t.traffic.renewed(name));
    } catch (error) {
      toast.failure(t.traffic.renewFailed(name), errorText(error));
    } finally {
      setRenewing("");
    }
  };
  return { renew, renewing };
}
