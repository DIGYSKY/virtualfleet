import type { ReactNode } from "react";
import type { Role } from "@/api/client";
import { useRights } from "@/app/rights";
import { Card } from "@/components/Card";
import { EmptyState } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";

/** In place of a page that the role does not open. */
export function Allowed({ need, title, children }: { need: Role; title: string; children: ReactNode }) {
  const { t } = useI18n();
  const reason = useRights().denied(need);
  if (!reason) return children;
  return (
    <Card>
      <EmptyState title={title}>
        {reason} {t.roles.ask}
      </EmptyState>
    </Card>
  );
}
