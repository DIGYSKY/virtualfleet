import type { Operation } from "@/api/client";
import type { Task } from "@/components/TaskLog";
import type { Locale, Messages } from "@/i18n/i18n";
import { formatDuration, formatMoment } from "@/lib/format";
import { causeText } from "./causes";
import { actorName } from "./rights";

export const toTask = (o: Operation, t: Messages, locale: Locale): Task => ({
  id: o.id,
  start: formatMoment(o.created_at, locale),
  duration: o.finished_at ? formatDuration(o.created_at, o.finished_at) : "–",
  target: o.instance,
  action: t.operation[o.action],
  by: o.actor && actorName(o.actor, t),
  status: o.status,
  detail: o.error && causeText(t, o.error),
});
