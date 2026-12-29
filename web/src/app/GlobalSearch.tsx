import { useQuery } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import {
  Box,
  Boxes,
  CalendarClock,
  Database,
  FileText,
  GitBranch,
  HardDrive,
  Network,
  Plus,
  ScrollText,
  Search,
  SquareTerminal,
  Waypoints,
} from "lucide-react";
import { useEffect, useState } from "react";
import type { Instance } from "@/api/client";
import {
  entrypointsQuery,
  groupsQuery,
  instancesQuery,
  networksQuery,
  operationsQuery,
  poolsQuery,
  projectsQuery,
  routinesQuery,
  volumesQuery,
} from "@/api/queries";
import { Button } from "@/components/Button";
import { Palette, type PaletteItem } from "@/components/Palette";
import { StateIcon } from "@/components/State";
import { useI18n } from "@/i18n/i18n";
import { isMac } from "@/lib/usKeyboard";
import { actionIcons, useAct, useBusy, useCreate, useDenied } from "./actions";
import { entrypointHref, listening } from "./entrypoints";
import { actionsFor, instanceHref, instanceKey, viewHref } from "./instances";
import { appHref, projectHref } from "./projects";
import { useRights } from "./rights";
import { routineHref } from "./routines";
import { type Searchable, search } from "./search";

type Entry = Searchable & PaletteItem;

const small = { "aria-hidden": true, size: 16 } as const;

/** The shortcut stays out of the way of a terminal, where it erases a line, and of another window. */
function isTaken(e: KeyboardEvent) {
  const inTerminal = !e.metaKey && e.target instanceof Element && !!e.target.closest(".xterm");
  return inTerminal || !!document.querySelector("[role=dialog],[role=alertdialog]");
}

/** Finds everything from anywhere: a button in the header, and Ctrl K or Cmd K. */
export function GlobalSearch() {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  // On a Mac, Ctrl K already erases the end of a line in every field.
  const mac = isMac();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const asked = e.key.toLowerCase() === "k" && (mac ? e.metaKey : e.ctrlKey) && !e.shiftKey && !e.altKey;
      if (!asked || e.defaultPrevented || isTaken(e)) return;
      e.preventDefault();
      setText("");
      setOpen(true);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mac]);
  const start = () => {
    setText("");
    setOpen(true);
  };
  return (
    <>
      <Button
        icon={<Search {...small} />}
        aria-keyshortcuts={mac ? "Meta+K" : "Control+K"}
        className="max-sm:px-2.5!"
        onClick={start}
      >
        <span className="max-lg:sr-only">{t.search.open}</span>
        <kbd aria-hidden className="font-sans font-normal text-muted text-sm max-lg:hidden">
          {mac ? "⌘ K" : "Ctrl K"}
        </kbd>
      </Button>
      <Results open={open} onOpenChange={setOpen} text={text} onTextChange={setText} />
    </>
  );
}

type ResultsProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  text: string;
  onTextChange: (text: string) => void;
};

function Results({ open, onOpenChange, text, onTextChange }: ResultsProps) {
  const { t } = useI18n();
  const entries = useEntries(open);
  const found = text.trim()
    ? search(entries, text)
    : (["actions", "pages"] as const).map((kind) => ({
        kind,
        items: entries.filter((e) => e.kind === kind && e.first),
      }));
  const groups = found
    .filter((g) => g.items.length)
    .map((g) => ({ label: t.search.kinds[g.kind], items: g.items }));
  return (
    <Palette
      open={open}
      onOpenChange={onOpenChange}
      title={t.search.title}
      placeholder={t.search.placeholder}
      value={text}
      onValueChange={onTextChange}
      groups={groups}
      empty={t.search.empty}
      close={t.close}
    />
  );
}

/** Everything that can be found. What the role does not allow is left out. */
function useEntries(open: boolean): (Entry & { first?: boolean })[] {
  const { t } = useI18n();
  const router = useRouter();
  const { can } = useRights();
  const act = useAct();
  const create = useCreate();
  const denied = useDenied();
  const enabled = open;
  const { data: instances } = useQuery({ ...instancesQuery, enabled });
  const { data: operations } = useQuery({ ...operationsQuery, enabled });
  const { data: projects } = useQuery({ ...projectsQuery, enabled });
  const { data: groups } = useQuery({ ...groupsQuery, enabled });
  const { data: entrypoints } = useQuery({ ...entrypointsQuery, enabled });
  const { data: networks } = useQuery({ ...networksQuery, enabled });
  const { data: routines } = useQuery({ ...routinesQuery, enabled });
  const { data: volumes } = useQuery({ ...volumesQuery, enabled });
  const { data: pools } = useQuery({ ...poolsQuery, enabled });
  const busy = useBusy(operations?.items);
  if (!open) return [];

  const go = (href: string) => ({ leaves: true, onSelect: () => router.history.push(href) });
  const q = encodeURIComponent;
  const engine = (name: string) => (name === "docker" ? "Docker" : "KVM");

  const doing = (i: Instance): Entry[] => {
    const id = instanceKey(i);
    const words = [t.type[i.type]];
    const exists = i.state !== "absent" && i.state !== "creating";
    return [
      // Nobody deletes something from a search.
      ...actionsFor(i)
        .filter((action) => action !== "delete" && !denied(i, action) && !busy(i))
        .map((action) => ({
          kind: "actions" as const,
          id: `${action} ${id}`,
          label: `${t.actions[action]} ${i.name}`,
          words,
          note: t.type[i.type],
          icon: actionIcons[action],
          onSelect: () => act(i, action),
        })),
      ...(exists && (i.type === "ctr" || !i.parent)
        ? [
            {
              kind: "actions" as const,
              id: `logs ${id}`,
              label: t.logs.of(i.name),
              words,
              note: t.type[i.type],
              icon: <ScrollText {...small} />,
              ...go(viewHref(i, "logs")),
            },
          ]
        : []),
      ...(exists && i.ownership === "managed" && can("operator")
        ? [
            {
              kind: "actions" as const,
              id: `console ${id}`,
              label: t.search.console(i.name),
              words,
              note: t.type[i.type],
              icon: <SquareTerminal {...small} />,
              ...go(viewHref(i, "console")),
            },
          ]
        : []),
    ];
  };

  const page = (label: string, href: string, need: "viewer" | "admin" = "viewer", first = true) =>
    can(need)
      ? [{ kind: "pages" as const, id: href, label, first, icon: <FileText {...small} />, ...go(href) }]
      : [];

  return [
    ...(instances?.items ?? []).map((i) => ({
      kind: "instances" as const,
      id: `instance ${instanceKey(i)}`,
      label: i.name,
      words: [i.image, i.description, i.group, t.type[i.type], ...(i.addresses ?? []), ...(i.tags ?? [])],
      note: [t.type[i.type], i.parent ?? i.group ?? t.instances.external].filter(Boolean).join(", "),
      icon: <StateIcon state={i.state} />,
      ...go(instanceHref(i)),
    })),
    ...(projects?.items ?? []).flatMap((p) => [
      {
        kind: "projects" as const,
        id: `project ${p.name}`,
        label: p.name,
        icon: <GitBranch {...small} />,
        ...go(projectHref(p.name)),
      },
      ...p.apps.map((a) => ({
        kind: "apps" as const,
        id: `app ${a.name}`,
        label: a.name,
        words: [p.name],
        note: p.name,
        icon: a.state ? <StateIcon state={a.state} /> : <Box {...small} />,
        ...go(appHref(a.name)),
      })),
    ]),
    ...(groups?.items ?? []).map((g) => ({
      kind: "groups" as const,
      id: `group ${g.name}`,
      label: g.name,
      words: [g.description],
      icon: <Boxes {...small} />,
      ...go(`/instances?group=${q(g.name)}`),
    })),
    ...(entrypoints?.items ?? []).map((e) => ({
      kind: "entrypoints" as const,
      id: `entrypoint ${e.name}`,
      label: e.name,
      words: [e.host, e.address, String(e.port), e.target],
      note: listening(e),
      icon: <Waypoints {...small} />,
      ...go(entrypointHref(e.name)),
    })),
    ...(networks?.items ?? []).map((n) => ({
      kind: "networks" as const,
      id: `network ${n.engine} ${n.name}`,
      label: n.name,
      words: [engine(n.engine), ...(n.subnets ?? [])],
      note: [engine(n.engine), ...(n.subnets ?? [])].join(", "),
      icon: <Network {...small} />,
      ...go(`/networks?q=${q(n.name)}`),
    })),
    ...(volumes?.items ?? []).map((v) => ({
      kind: "volumes" as const,
      id: `volume ${v.engine} ${v.pool ?? ""} ${v.name}`,
      label: v.name,
      words: [v.pool, engine(v.engine)],
      note: v.pool ?? engine(v.engine),
      icon: <HardDrive {...small} />,
      ...go(`/storage?q=${q(v.name)}`),
    })),
    ...(pools?.items ?? []).map((p) => ({
      kind: "pools" as const,
      id: `pool ${p.name}`,
      label: p.name,
      icon: <Database {...small} />,
      ...go("/storage?view=pools"),
    })),
    ...(routines?.items ?? []).map((r) => ({
      kind: "routines" as const,
      id: `routine ${r.name}`,
      label: r.name,
      words: [r.description, r.instance],
      note: r.description,
      icon: <CalendarClock {...small} />,
      ...go(routineHref(r.name)),
    })),
    ...(can("admin")
      ? (["vm", "ctr"] as const).map((type) => ({
          kind: "actions" as const,
          id: `create ${type}`,
          label: t.create[type],
          first: true,
          icon: <Plus {...small} />,
          onSelect: () => create(type),
        }))
      : []),
    ...(instances?.items ?? []).flatMap(doing),
    ...page(t.nav.summary, "/"),
    ...page(t.nav.instances, "/instances"),
    ...page(t.groups.title, "/groups"),
    ...page(t.projects.title, "/projects"),
    ...page(t.catalog.title, "/catalog"),
    ...page(t.traffic.title, "/traffic"),
    ...page(t.domains.title, "/domains"),
    ...page(t.nav.storage, "/storage"),
    ...page(t.backups.title, "/backups"),
    ...page(t.routines.title, "/routines"),
    ...page(t.nav.networks, "/networks"),
    ...page(t.activity.title, "/activity"),
    ...page(t.alerts.title, "/alerts"),
    ...page(t.settings.title, "/settings"),
    ...page(t.channels.title, "/settings/notifications", "viewer", false),
    ...page(t.accounts.title, "/settings/accounts", "admin", false),
    ...page(t.tokens.title, "/settings/tokens", "admin", false),
    ...page(t.secrets.title, "/settings/secrets", "admin", false),
    ...page(t.library.title, "/settings/scripts", "admin", false),
    ...page(t.account.title, "/account", "viewer", false),
  ];
}
