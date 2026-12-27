import { useQuery } from "@tanstack/react-query";
import { adoptionsQuery } from "@/api/queries";
import { useAdopt } from "@/app/actions";
import { listNames } from "@/app/adoption";
import { Button } from "@/components/Button";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";

/** The adoptions that go on, or that wait for a choice. */
export function AdoptionNotice() {
  const { t } = useI18n();
  const adopt = useAdopt();
  const { data } = useQuery(adoptionsQuery);
  const open = data?.items.filter((a) => a.status === "running" || a.status === "paused") ?? [];
  return open.map((a) => {
    const paused = a.status === "paused";
    const names = listNames(
      a.items.map((i) => i.name),
      t,
    );
    const title = a.undoing
      ? paused
        ? t.adoption.undoPaused
        : t.adoption.undoing
      : t.adoption.status[a.status];
    return (
      <Notice
        key={a.id}
        tone={paused ? "danger" : "info"}
        title={title}
        actions={<Button onClick={() => adopt(a.id)}>{t.adoption.follow}</Button>}
      >
        <span className="break-words">{names}</span>
        {paused && <p className="m-0 mt-1">{t.adoption.pausedNotice}</p>}
      </Notice>
    );
  });
}
