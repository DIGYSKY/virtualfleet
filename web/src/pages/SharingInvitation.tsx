import { useQuery } from "@tanstack/react-query";
import { sharingQuery } from "@/api/queries";
import { useRights } from "@/app/rights";
import { Sent, useShare } from "@/app/sharing";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { useI18n } from "@/i18n/i18n";

/** Asks once about the statistics, a week after the installation. Both answers weigh the same. */
export function SharingInvitation() {
  const { t } = useI18n();
  const { can } = useRights();
  const { data } = useQuery({ ...sharingQuery, enabled: can("admin") });
  const { save, saving } = useShare();
  if (!can("admin") || !data?.ask) return null;
  const s = t.sharing;
  return (
    <Card title={s.invitation}>
      <div className="flex flex-col items-start gap-3.5">
        <p className="m-0 max-w-[75ch]">{s.invitationText}</p>
        <Sent label={s.see} report={data.report} />
        <div className="grid grid-cols-2 gap-2">
          <Button
            busy={saving?.statistics === true}
            disabled={!!saving}
            onClick={() => save({ statistics: true }, s.accepted, s.acceptedHint)}
          >
            {s.accept}
          </Button>
          <Button
            busy={saving?.statistics === false}
            disabled={!!saving}
            onClick={() => save({ statistics: false }, s.refused, s.refusedHint)}
          >
            {s.refuse}
          </Button>
        </div>
      </div>
    </Card>
  );
}
