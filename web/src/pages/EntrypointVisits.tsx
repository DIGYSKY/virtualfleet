import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import clsx from "clsx";
import { RotateCw } from "lucide-react";
import { type ReactNode, useState } from "react";
import {
  api,
  ask,
  type Entrypoint,
  type VisitCount,
  type Visitor,
  type VisitPlace,
  type VisitSpan,
  type Visits,
} from "@/api/client";
import { entrypointQuery, entrypointsQuery, entrypointVisitsQuery, visitTrailQuery } from "@/api/queries";
import { actionIcons, useErrorText } from "@/app/actions";
import { isWeb, webAddress } from "@/app/entrypoints";
import { useRemoval } from "@/app/removal";
import { useRights } from "@/app/rights";
import {
  countryName,
  placeName,
  shortVisitor,
  spans,
  visitorsPage,
  visitScript,
  weightOf,
} from "@/app/visits";
import { Button } from "@/components/Button";
import { Card } from "@/components/Card";
import { Chart } from "@/components/Chart";
import { CodeBlock } from "@/components/CodeBlock";
import { ConfirmDialog, Dialog } from "@/components/Dialog";
import { SearchField } from "@/components/Field";
import { Figure, FigureRow } from "@/components/Figure";
import { EmptyState, Notice, Skeleton } from "@/components/Notice";
import { SegmentedControl } from "@/components/SegmentedControl";
import { type Column, Table } from "@/components/Table";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt, formatMoment, formatNumber, formatPercent, formatSize } from "@/lib/format";
import { LoadFailure } from "./LoadFailure";

const stored = "virtualfleet.visits";
const mono = "break-all font-mono text-sm";
const day = 86_400;
/** Beyond it, the bars would be thinner than a pixel on a phone. */
const maxBars = 92;
/** Lines of a table before « Tout afficher ». */
const few = 10;

const useNumbers = () => {
  const { locale } = useI18n();
  return {
    number: (n: number) => formatNumber(n, locale),
    size: (n: number) => formatSize(n, locale),
    /** With a decimal, for an average. */
    each: (n: number, of: number) =>
      new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(of ? n / of : 0),
  };
};

/** Who came through an entrypoint, and what they saw. */
export function EntrypointVisits({ e }: { e: Entrypoint }) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const navigate = useNavigate();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [span, setSpan] = useState<VisitSpan>(
    () => spans.find((s) => s === localStorage.getItem(stored)) ?? "30d",
  );
  const [busy, setBusy] = useState(false);
  const [trail, setTrail] = useState<Visitor>();
  const found = useQuery(entrypointVisitsQuery(e.name, span));
  const clearing = useRemoval<string>({
    call: (name) => ask(api.DELETE("/entrypoints/{name}/visits", { params: { path: { name } } })),
    done: t.visits.cleared,
    failed: t.visits.clearFailed,
    refresh: [["visits", e.name]],
  });

  const count = async (visits: boolean) => {
    setBusy(true);
    try {
      const after = await ask(
        api.PATCH("/entrypoints/{name}", { params: { path: { name: e.name } }, body: { visits } }),
      );
      client.setQueryData(entrypointQuery(e.name).queryKey, after as Entrypoint);
      client.invalidateQueries({ queryKey: entrypointsQuery.queryKey });
      client.invalidateQueries({ queryKey: ["visits", e.name] });
      toast.success((visits ? t.visits.started : t.visits.stopped)(e.name));
    } catch (error) {
      toast.failure(t.visits.failed(e.name), errorText(error));
    } finally {
      setBusy(false);
    }
  };
  const start = (
    <Button variant="primary" busy={busy} denied={denied("admin")} onClick={() => count(true)}>
      {t.visits.start}
    </Button>
  );
  const settings = () =>
    navigate({ to: "/traffic/$name", params: { name: e.name }, search: { view: "configuration" } });

  const v = found.data;
  if (found.isError && !v) return <LoadFailure error={found.error} retry={found.refetch} />;
  if (!v) return <Skeleton lines={6} />;
  if (!e.visits && !v.since) {
    return (
      <Card>
        <EmptyState title={t.visits.off} action={start}>
          {t.visits.offHint}
        </EmptyState>
      </Card>
    );
  }
  const web = isWeb(e);
  const { places } = v;
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SegmentedControl
          look="separate"
          label={t.visits.period}
          value={span}
          onValueChange={(next) => {
            localStorage.setItem(stored, next);
            setSpan(next);
          }}
          segments={spans.map((s) => ({ value: s, label: t.visits.periods[s] }))}
        />
        <Button
          icon={<RotateCw aria-hidden size={16} />}
          busy={found.isFetching && !found.isPlaceholderData}
          onClick={() => found.refetch()}
        >
          {t.visits.refresh}
        </Button>
      </div>
      {!e.visits && (
        <Notice title={t.visits.paused} actions={start}>
          {t.visits.pausedHint}
        </Notice>
      )}
      {v.full && (
        <Notice
          tone="warning"
          title={t.visits.full}
          actions={<Button onClick={() => navigate({ to: "/settings" })}>{t.visits.openSettings}</Button>}
        >
          {t.visits.fullHint}
        </Notice>
      )}
      {!places.month && places.failure && (
        <Notice tone="warning" title={t.visits.noPlaces}>
          <span className="break-words">{t.visits.noPlacesHint(places.failure)}</span>
        </Notice>
      )}
      {!places.month && places.loading && <Notice title={t.visits.loadingPlaces} />}
      <Totals v={v} web={web} />
      <Days v={v} web={web} span={span} stale={found.isPlaceholderData} />
      {v.total.visitors > 0 && (
        <>
          {(web || places.wanted) && (
            <div className="grid grid-cols-[repeat(auto-fit,minmax(min(24rem,100%),1fr))] items-start gap-4.5">
              {web && <Pages v={v} />}
              {places.wanted && (
                <>
                  <Top
                    title={t.visits.countries}
                    name={t.visits.country}
                    web={web}
                    whole={v.total}
                    rows={v.countries.map((g) => ({
                      key: g.place.country ?? "",
                      name: countryName(g.place.country, t, locale),
                      count: g.count,
                    }))}
                  />
                  <Top
                    title={t.visits.cities}
                    name={t.visits.city}
                    web={web}
                    whole={v.total}
                    rows={v.cities.map((g) => ({
                      key: `${g.place.country} ${g.place.city}`,
                      name: placeName(g.place, t, locale),
                      count: g.count,
                    }))}
                  />
                  <Top
                    title={t.visits.providers}
                    name={t.visits.provider}
                    web={web}
                    whole={v.total}
                    rows={v.providers.map((g) => ({
                      key: g.place.provider ?? "",
                      name: g.place.provider || t.visits.unknown,
                      count: g.count,
                    }))}
                  />
                </>
              )}{" "}
            </div>
          )}
          <LastVisitors v={v} web={web} onTrail={setTrail} />
          {web && v.latest.length > 0 && <Latest v={v} />}
        </>
      )}
      {web && e.visits && (
        <Card title={t.visits.script}>
          <p className="m-0 mb-3 max-w-[75ch] text-muted">{t.visits.scriptHint}</p>
          <CodeBlock code={visitScript} />
        </Card>
      )}
      <Notes e={e} v={v} />
      <div className="flex flex-wrap gap-2">
        <Button icon={actionIcons.change} onClick={settings}>
          {t.visits.settings}
        </Button>
        {e.visits && (
          <Button busy={busy} denied={denied("admin")} onClick={() => count(false)}>
            {t.visits.stop}
          </Button>
        )}
        <Button
          icon={actionIcons.delete}
          className="text-danger!"
          denied={denied("admin")}
          onClick={() => clearing.ask(e.name)}
        >
          {t.visits.clear}
        </Button>
      </div>
      <ConfirmDialog
        {...clearing.dialog}
        title={t.visits.clearTitle(clearing.target ?? e.name)}
        action={t.visits.clear}
      >
        {t.visits.clearBody}
      </ConfirmDialog>
      <Trail name={e.name} visitor={trail} span={span} onClose={() => setTrail(undefined)} />
    </>
  );
}

function Totals({ v, web }: { v: Visits; web: boolean }) {
  const { t } = useI18n();
  const { number, size, each } = useNumbers();
  const { total, today, apart } = v;
  return (
    <FigureRow label={t.visits.title}>
      <Figure
        label={t.visits.visitors}
        value={number(total.visitors)}
        unit=""
        note={t.visits.visitorsNote(number(today.visitors))}
      />
      <Figure
        label={t.visits.visits}
        value={number(total.visits)}
        unit=""
        note={`${t.visits.todayNote(number(today.visits))}, ${t.visits.perVisitor(each(total.visits, total.visitors))}`}
      />
      {web ? (
        <>
          <Figure
            label={t.visits.views}
            value={number(total.views)}
            unit=""
            note={t.visits.viewsNote(number(today.views), each(total.views, total.visits))}
          />
          <Figure
            label={t.visits.apart}
            value={number(apart.robots + apart.errors + apart.files)}
            unit=""
            note={t.visits.apartNote(number(apart.robots), number(apart.errors), number(apart.files))}
          />
        </>
      ) : (
        <>
          <Figure
            label={t.visits.received}
            value={size(total.in)}
            note={t.visits.todayNote(size(today.in))}
          />
          <Figure label={t.visits.sent} value={size(total.out)} note={t.visits.todayNote(size(today.out))} />
        </>
      )}
    </FigureRow>
  );
}

/** Of those who came, the visitors; of a site, they stand before the pages that they saw. */
function Days({ v, web, span, stale }: { v: Visits; web: boolean; span: VisitSpan; stale: boolean }) {
  const { t } = useI18n();
  const { number } = useNumbers();
  const first = v.days[0];
  return (
    <Card title={t.visits.chart}>
      {first && v.total.visitors > 0 ? (
        <Chart
          bars={v.days.length <= maxBars}
          label={t.visits.chartLabel(t.visits.periods[span])}
          // At noon, a day stays the same one when the clocks change.
          from={new Date(`${first.date}T12:00:00`).toISOString()}
          step={day}
          stale={stale}
          format={(n) => number(Math.round(n))}
          lines={[
            web
              ? { name: t.visits.views, mean: v.days.map((d) => d.count.views) }
              : { name: t.visits.visits, mean: v.days.map((d) => d.count.visits) },
            { name: t.visits.visitors, mean: v.days.map((d) => d.count.visitors) },
          ]}
        />
      ) : (
        <EmptyState title={t.visits.nothing}>{web && v.counting && t.visits.nothingHint}</EmptyState>
      )}
    </Card>
  );
}

type Line = { key: string; name: string; count: VisitCount };

/**
 * Who or what comes first, each with its share under its name. It stays a table on a phone,
 * where the lines of the others are stacked: ten of these would take several screens.
 */
function Ranking({
  label,
  name,
  rows,
  whole,
  web,
  look,
}: {
  label: string;
  name: string;
  rows: readonly Line[];
  whole: VisitCount;
  web: boolean;
  look?: string;
}) {
  const { t, locale } = useI18n();
  const { number, size } = useNumbers();
  const total = weightOf(whole, web);
  const head = "px-3 pb-1.5 font-normal text-muted text-xs max-sm:px-2";
  const cell = "border-line border-t px-3 py-2 align-top max-sm:px-2";
  return (
    <table aria-label={label} className="w-full border-separate border-spacing-0">
      <thead>
        <tr>
          <th scope="col" className={clsx(head, "pl-5 text-left")}>
            {name}
          </th>
          <th scope="col" className={clsx(head, "text-right")}>
            {t.visits.visitors}
          </th>
          <th scope="col" className={clsx(head, "text-right")}>
            {web ? t.visits.views : t.visits.volume}
          </th>
          <th scope="col" className={clsx(head, "pr-5 text-right")}>
            {t.visits.share}
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((r) => {
          const weight = weightOf(r.count, web);
          const share = total ? Math.min(100, (weight / total) * 100) : 0;
          return (
            <tr key={r.key} className="hover:bg-hover">
              <th scope="row" className={clsx(cell, "w-full pl-5 text-left font-normal")}>
                <span className={look ?? "wrap-anywhere"}>{r.name}</span>
                <span aria-hidden className="mt-1 block h-1 rounded-sm bg-track">
                  <span className="block h-full rounded-sm bg-gauge" style={{ width: `${share}%` }} />
                </span>
              </th>
              <td className={clsx(cell, "whitespace-nowrap text-right")}>{number(r.count.visitors)}</td>
              <td className={clsx(cell, "whitespace-nowrap text-right")}>
                {web ? number(weight) : size(weight)}
              </td>
              <td className={clsx(cell, "whitespace-nowrap pr-5 text-right text-muted")}>
                {formatPercent(share, locale)}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

/** A table that begins with its first lines. */
function Top({
  title,
  name,
  note,
  rows,
  whole,
  web,
  actions,
  empty,
  look,
}: {
  title: string;
  name: string;
  note?: string;
  rows: readonly Line[];
  whole: VisitCount;
  web: boolean;
  actions?: ReactNode;
  empty?: string;
  look?: string;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  return (
    <Card flush title={title} note={note} actions={actions}>
      {rows.length ? (
        <Ranking
          label={title}
          name={name}
          rows={open ? rows : rows.slice(0, few)}
          whole={whole}
          web={web}
          look={look}
        />
      ) : (
        <p className="m-0 px-5 pb-5 text-muted">{empty}</p>
      )}
      {rows.length > few && (
        <div className="border-line border-t px-5 py-2.5">
          <Button size="sm" aria-expanded={open} onClick={() => setOpen(!open)}>
            {open ? t.visits.less : t.visits.all(rows.length)}
          </Button>
        </div>
      )}
    </Card>
  );
}

function Pages({ v }: { v: Visits }) {
  const { t, locale } = useI18n();
  const { number } = useNumbers();
  const [text, setText] = useState("");
  const wanted = text.trim().toLocaleLowerCase(locale);
  const rows = v.pages.filter((p) => p.path.toLocaleLowerCase(locale).includes(wanted));
  return (
    <Top
      title={t.visits.pages}
      name={t.visits.page}
      look={mono}
      note={
        v.pages_seen > v.pages.length
          ? t.visits.pagesCut(number(v.pages.length), number(v.pages_seen))
          : undefined
      }
      web
      whole={v.total}
      empty={t.visits.noPage}
      actions={
        v.pages.length > few && (
          <SearchField
            label={t.visits.searchPage}
            value={text}
            onValueChange={setText}
            className="w-64 max-w-full"
          />
        )
      }
      rows={rows.map((p) => ({ key: p.path, name: p.path, count: p.count }))}
    />
  );
}

/** Where somebody comes from, over who gives them access. */
function From({ place }: { place: VisitPlace }) {
  const { t, locale } = useI18n();
  return (
    <>
      <span className="break-words">{placeName(place, t, locale)}</span>
      {place.provider && <span className="block break-words text-muted text-sm">{place.provider}</span>}
    </>
  );
}

function LastVisitors({ v, web, onTrail }: { v: Visits; web: boolean; onTrail: (w: Visitor) => void }) {
  const { t, locale } = useI18n();
  const { number, size } = useNumbers();
  const [all, setAll] = useState(false);
  const columns: Column<Visitor>[] = [
    {
      id: "id",
      header: t.visits.visitor,
      width: "8rem",
      cell: (w) => <span className={mono}>{shortVisitor(w.id)}</span>,
    },
    { id: "from", header: t.visits.from, cell: (w) => <From place={w.place} /> },
    {
      id: "last",
      header: web ? t.visits.lastSeen : t.visits.lastCame,
      width: "9.5rem",
      cell: (w) => formatMoment(w.last_at, locale),
    },
    {
      id: "visits",
      header: t.visits.visits,
      align: "end",
      width: "6rem",
      cell: (w) => number(w.count.visits),
    },
    {
      id: "weight",
      header: web ? t.visits.views : t.visits.volume,
      align: "end",
      width: "7rem",
      cell: (w) => (web ? number(w.count.views) : size(w.count.in + w.count.out)),
    },
    ...(web
      ? [
          {
            id: "action",
            header: t.visits.action,
            align: "end",
            width: "7.5rem",
            cell: (w: Visitor) => (
              <Button size="sm" aria-label={t.visits.trailOf(shortVisitor(w.id))} onClick={() => onTrail(w)}>
                {t.visits.trail}
              </Button>
            ),
          } satisfies Column<Visitor>,
        ]
      : []),
  ];
  return (
    <Card flush title={t.visits.last}>
      <Table
        label={t.visits.last}
        fixed
        minWidth={760}
        columns={columns}
        rows={all ? v.visitors : v.visitors.slice(0, few)}
        rowKey={(w) => w.id}
      />
      {v.visitors.length > few && (
        <div className="border-line border-t px-5 py-2.5">
          <Button size="sm" aria-expanded={all} onClick={() => setAll(!all)}>
            {all ? t.visits.less : t.visits.all(v.visitors.length)}
          </Button>
        </div>
      )}
    </Card>
  );
}

function Latest({ v }: { v: Visits }) {
  const { t, locale } = useI18n();
  const [all, setAll] = useState(false);
  const rows = v.latest.map((s, n) => ({ ...s, key: `${s.time} ${s.visitor} ${n}` }));
  return (
    <Card flush title={t.visits.latest}>
      <Table
        label={t.visits.latest}
        fixed
        minWidth={680}
        rows={all ? rows : rows.slice(0, few)}
        rowKey={(s) => s.key}
        columns={[
          {
            id: "page",
            header: t.visits.page,
            cell: (s) => <span className={mono}>{s.path}</span>,
          },
          {
            id: "time",
            header: t.visits.time,
            width: "9.5rem",
            cell: (s) => formatMoment(s.time, locale),
          },
          { id: "from", header: t.visits.from, width: "30%", cell: (s) => placeName(s.place, t, locale) },
          {
            id: "visitor",
            header: t.visits.visitor,
            width: "8rem",
            cell: (s) => <span className={mono}>{shortVisitor(s.visitor)}</span>,
          },
        ]}
      />
      {rows.length > few && (
        <div className="border-line border-t px-5 py-2.5">
          <Button size="sm" aria-expanded={all} onClick={() => setAll(!all)}>
            {all ? t.visits.less : t.visits.all(rows.length)}
          </Button>
        </div>
      )}
    </Card>
  );
}

/** What the figures mean, and what their source asks to say. */
function Notes({ e, v }: { e: Entrypoint; v: Visits }) {
  const { t } = useI18n();
  const site = isWeb(e) && e.visits ? webAddress(e) : undefined;
  const link = "text-accent underline underline-offset-3 hover:no-underline";
  return (
    <div className="flex max-w-[85ch] flex-col gap-1.5 text-muted text-sm">
      <p className="m-0">{t.visits.notes}</p>
      {site && (
        <p className="m-0">
          {t.visits.informs}{" "}
          <a href={site.href + visitorsPage} target="_blank" rel="noreferrer" className={`${link} break-all`}>
            {site.shown + visitorsPage}
          </a>
        </p>
      )}
      {v.places.wanted && (
        <p className="m-0">
          {t.visits.credit}{" "}
          <a href="https://db-ip.com" target="_blank" rel="noreferrer" className={link}>
            IP Geolocation by DB-IP
          </a>
        </p>
      )}
    </div>
  );
}

/** The pages that a visitor saw, from the first one on, one block for each visit. */
function Trail({
  name,
  visitor,
  span,
  onClose,
}: {
  name: string;
  visitor?: Visitor;
  span: VisitSpan;
  onClose: () => void;
}) {
  const { t, locale } = useI18n();
  const { number } = useNumbers();
  const [last, setLast] = useState(visitor);
  if (visitor && visitor !== last) setLast(visitor); // it stays while the window closes
  const found = useQuery({ ...visitTrailQuery(name, last?.id ?? "", span), enabled: !!visitor });
  const visits: { time: string; path: string }[][] = [];
  for (const s of found.data?.steps ?? []) {
    if (s.begins || !visits.length) visits.push([]);
    visits.at(-1)?.push(s);
  }
  const who = found.data?.visitor ?? last;
  return (
    <Dialog
      open={!!visitor}
      onOpenChange={(open) => !open && onClose()}
      title={t.visits.trailOf(shortVisitor(last?.id ?? ""))}
      footer={<Button onClick={onClose}>{t.close}</Button>}
    >
      {who && (
        <p className="m-0 mb-4">
          <From place={who.place} />
          <span className="mt-1 block text-muted">
            {t.visits.trailNote(
              t.visits.nVisits(who.count.visits, number(who.count.visits)),
              t.visits.nViews(who.count.views, number(who.count.views)),
              formatAt(who.first_at, locale),
            )}
          </span>
        </p>
      )}
      {found.isError && <LoadFailure error={found.error} retry={found.refetch} />}
      {found.isPending && <Skeleton lines={4} />}
      {found.data?.more && (
        <p className="m-0 mb-3 text-muted text-sm">{t.visits.trailCut(number(found.data.steps.length))}</p>
      )}
      <div className="flex flex-col gap-4">
        {visits.map((steps) => (
          <section key={steps[0]?.time}>
            <h3 className="heading m-0 mb-1 text-base">
              {t.visits.nthVisit(formatAt(steps[0]?.time ?? "", locale))}
            </h3>
            <ol className="m-0 flex list-none flex-col p-0">
              {steps.map((s, n) => (
                // biome-ignore lint/suspicious/noArrayIndexKey: a page may be seen twice in a moment
                <li key={n} className="flex gap-3 border-line border-t py-1.5">
                  <span className="w-12 flex-none text-muted">
                    {new Date(s.time).toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit" })}
                  </span>
                  <span className={`min-w-0 ${mono}`}>{s.path}</span>
                </li>
              ))}
            </ol>
          </section>
        ))}
      </div>
    </Dialog>
  );
}
