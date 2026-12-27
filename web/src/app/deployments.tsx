import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { type App, api, ask, type Release } from "@/api/client";
import { projectsQuery } from "@/api/queries";
import { StateBadge } from "@/components/State";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { useErrorText } from "./actions";
import { type ReleaseStatus, statusLooks } from "./projects";

/** Asks for a version, or gives one up. `busy` names what was asked. */
export function useDeployments(app: Pick<App, "name">) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [busy, setBusy] = useState("");
  const send = async (
    what: string,
    call: () => Promise<Release>,
    done: (r: Release) => string,
    failed: string,
  ) => {
    setBusy(what);
    try {
      const release = await call();
      toast.success(done(release));
      return release;
    } catch (error) {
      toast.failure(failed, errorText(error));
    } finally {
      setBusy("");
      client.invalidateQueries({ queryKey: projectsQuery.queryKey });
    }
  };
  const path = (number: number) => ({ params: { path: { name: app.name, number } } });
  return {
    busy,
    /**
     * The last version of what the app follows, or the one that waits for an agreement.
     * `accept` gives its VM all that its script asks for.
     */
    deploy: (commit?: string, accept?: boolean) =>
      send(
        "deploy",
        () =>
          ask(
            api.POST("/apps/{name}/deploy", {
              params: { path: { name: app.name } },
              ...((commit || accept) && { body: { ...(commit && { commit }), ...(accept && { accept }) } }),
            }),
          ),
        (r) => t.apps.asked(r.number),
        t.apps.deployFailed,
      ),
    restore: (number: number) =>
      send(
        `restore ${number}`,
        () => ask(api.POST("/apps/{name}/releases/{number}/restore", path(number))),
        (r) => t.apps.asked(r.number),
        t.apps.restoreFailed,
      ),
    cancel: (number: number) =>
      send(
        `cancel ${number}`,
        () => ask(api.POST("/apps/{name}/releases/{number}/cancel", path(number))),
        () => t.apps.canceled(number),
        t.apps.cancelFailed(number),
      ),
  };
}

export function ReleaseBadge({ status }: { status: ReleaseStatus }) {
  const { t } = useI18n();
  return <StateBadge state={statusLooks[status]}>{t.apps.status[status]}</StateBadge>;
}
