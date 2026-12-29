import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import type { Entrypoint } from "@/api/client";
import { instancesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { useI18n } from "@/i18n/i18n";
import { useAct } from "./actions";
import type { Health } from "./entrypoints";
import { byName } from "./instances";
import { useRenew } from "./renew";
import { useRights } from "./rights";

/** The click that puts an entrypoint right, else what is inside. */
export function EntrypointFix({
  e,
  health,
  children,
}: {
  e: Entrypoint;
  health: Health;
  children?: ReactNode;
}) {
  const { t } = useI18n();
  const act = useAct();
  const { renew, renewing } = useRenew();
  const { denied } = useRights();
  const { data: instances } = useQuery(instancesQuery);
  const target = byName(instances?.items, e.target);
  if (health.fix === "renew") {
    return (
      <Button
        size="sm"
        className="min-w-24"
        busy={renewing === e.name}
        denied={denied("admin")}
        aria-label={`${t.traffic.renew} ${e.name}`}
        onClick={() => renew(e.name)}
      >
        {t.traffic.renew}
      </Button>
    );
  }
  if (health.fix === "start" && target) {
    return (
      <Button
        size="sm"
        className="min-w-24"
        denied={denied("operator")}
        aria-label={`${t.actions.start} ${e.target}`}
        onClick={() => act(target, "start")}
      >
        {t.actions.start}
      </Button>
    );
  }
  return children;
}
