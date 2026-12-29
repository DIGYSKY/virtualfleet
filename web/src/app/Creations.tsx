import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import {
  Boxes,
  ChevronDown,
  Container,
  Copy,
  DatabaseBackup,
  GitBranch,
  Globe,
  Monitor,
  Network,
  Plus,
  RotateCcw,
  Store,
  Waypoints,
} from "lucide-react";
import { createContext, type FormEvent, type ReactNode, useContext, useId, useState } from "react";
import { api, ask, type InstanceType } from "@/api/client";
import { dnsAccessesQuery, domainsQuery, groupsQuery, projectsQuery, schedulesQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { Dialog } from "@/components/Dialog";
import { SelectField, TextField } from "@/components/Field";
import { WideMenu } from "@/components/Menu";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { DomainDialog } from "@/pages/DomainDialog";
import { ScheduleDialog } from "@/pages/SchedulesView";
import { VolumeWindow } from "@/pages/VolumesView";
import { useCreate, useErrorText } from "./actions";
import { CreateAppWindow } from "./CreateApp";
import { EntrypointWindow } from "./CreateEntrypoint";
import { NetworkWindow } from "./CreateNetwork";
import { GroupDialog } from "./GroupDialog";
import { InstallWindow } from "./InstallApp";
import { projectMistake } from "./projects";
import { RoutineDialog } from "./RoutineDialog";
import { useRights } from "./rights";

type Window =
  "group" | "git" | "catalog" | "entrypoint" | "domain" | "network" | "volume" | "schedule" | "routine";
export type Creation = InstanceType | Window;

const icon = { "aria-hidden": true, size: 18, className: "flex-none" } as const;
const icons: Record<Creation, ReactNode> = {
  vm: <Monitor {...icon} />,
  ctr: <Container {...icon} />,
  group: <Boxes {...icon} />,
  git: <GitBranch {...icon} />,
  catalog: <Store {...icon} />,
  entrypoint: <Waypoints {...icon} />,
  domain: <Globe {...icon} />,
  network: <Network {...icon} />,
  volume: <Copy {...icon} />,
  schedule: <DatabaseBackup {...icon} />,
  routine: <RotateCcw {...icon} />,
};
const groups = {
  instances: ["vm", "ctr", "group"],
  apps: ["git", "catalog"],
  network: ["entrypoint", "domain", "network"],
  data: ["volume", "schedule", "routine"],
} as const satisfies Record<string, readonly Creation[]>;

const CreationsContext = createContext<((what: Creation) => void) | null>(null);

/** Opens the window that creates it, from any page. */
export function useCreation() {
  const start = useContext(CreationsContext);
  if (!start) throw new Error("useCreation needs a CreationsProvider");
  return start;
}

/** The windows that create things, whatever the page. */
export function CreationsProvider({ children }: { children: ReactNode }) {
  const instance = useCreate();
  const [asked, setAsked] = useState<{ what: Window; round: number }>();
  const [open, setOpen] = useState(false);
  const start = (what: Creation) => {
    if (what === "vm" || what === "ctr") return instance(what);
    setAsked({ what, round: (asked?.round ?? 0) + 1 });
    setOpen(true);
  };
  return (
    <CreationsContext value={start}>
      {children}
      {asked && <Asked key={asked.round} what={asked.what} open={open} onOpenChange={setOpen} />}
    </CreationsContext>
  );
}

type Shown = { open: boolean; onOpenChange: (open: boolean) => void };

function Asked({ what, ...shown }: Shown & { what: Window }) {
  const router = useRouter();
  switch (what) {
    case "group":
      return <GroupDialog {...shown} onCreated={() => router.history.push("/groups")} />;
    case "git":
      return <FromGit {...shown} />;
    case "catalog":
      return <InstallWindow {...shown} />;
    case "entrypoint":
      return <EntrypointWindow {...shown} />;
    case "domain":
      return <NewDomain {...shown} />;
    case "network":
      return <NetworkWindow {...shown} />;
    case "volume":
      return <VolumeWindow {...shown} />;
    case "schedule":
      return <NewSchedule {...shown} />;
    case "routine":
      return (
        <RoutineDialog
          {...shown}
          onSaved={(name) => router.history.push(`/routines/${encodeURIComponent(name)}`)}
        />
      );
  }
}

function NewSchedule(shown: Shown) {
  const { data } = useQuery(schedulesQuery);
  return data ? <ScheduleDialog {...shown} known={data.items.map((s) => s.name)} /> : null;
}

/** A domain is managed through an access to its provider: without one, its page tells how to add it. */
function NewDomain(shown: Shown) {
  const { t } = useI18n();
  const router = useRouter();
  const domains = useQuery(domainsQuery);
  const accesses = useQuery(dnsAccessesQuery);
  if (!domains.data || !accesses.data) return null;
  if (accesses.data.items.length)
    return <DomainDialog {...shown} accesses={accesses.data.items} known={domains.data.items} />;
  const go = () => {
    shown.onOpenChange(false);
    router.history.push("/domains");
  };
  return (
    <Dialog
      {...shown}
      title={t.domains.add}
      footer={
        <>
          <Button onClick={() => shown.onOpenChange(false)}>{t.cancel}</Button>
          <Button variant="primary" onClick={go}>
            {t.domains.title}
          </Button>
        </>
      }
    >
      <p className="m-0">{t.domains.emptyFirst}</p>
    </Dialog>
  );
}

const fresh = "+"; // no project has this name

/** An app belongs to a project: it is chosen, or made, first. */
function FromGit({ open, onOpenChange }: Shown) {
  const { t } = useI18n();
  const client = useQueryClient();
  const errorText = useErrorText();
  const { data } = useQuery(projectsQuery);
  const known = data?.items ?? [];
  const [picked, setPicked] = useState<string>();
  const [name, setName] = useState("");
  const [into, setInto] = useState<string>();
  const [tried, setTried] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<unknown>();
  const id = useId();
  const target = picked ?? known[0]?.name ?? fresh;
  const mistake = target === fresh ? projectMistake(name, known, t) : undefined;
  const project = known.find((p) => p.name === into);
  if (!data) return null;
  if (project) return <CreateAppWindow project={project} open={open} onOpenChange={onOpenChange} />;
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (mistake) return;
    if (target !== fresh) return setInto(target);
    setBusy(true);
    setRefusal(undefined);
    try {
      await ask(api.POST("/projects", { body: { name } }));
      await client.invalidateQueries({ queryKey: projectsQuery.queryKey });
      client.invalidateQueries({ queryKey: groupsQuery.queryKey });
      setInto(name);
    } catch (failure) {
      setRefusal(failure);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={t.create.inProject}
      footer={
        <>
          <Button onClick={() => onOpenChange(false)}>{t.cancel}</Button>
          <Button type="submit" form={id} variant="primary" busy={busy}>
            {t.create.next}
          </Button>
        </>
      }
    >
      <form id={id} noValidate onSubmit={submit} className="flex flex-col gap-4">
        {refusal !== undefined && (
          <Notice tone="danger" announce title={t.create.projectRefused}>
            {errorText(refusal)}
          </Notice>
        )}
        <p className="m-0 text-muted">{t.create.inProjectHint}</p>
        {known.length > 0 && (
          <SelectField
            label={t.catalog.project}
            options={[
              ...known.map((p) => ({ value: p.name, label: p.name })),
              { value: fresh, label: t.catalog.newProject },
            ]}
            value={target}
            onValueChange={setPicked}
          />
        )}
        {target === fresh && (
          <TextField
            label={t.catalog.projectName}
            hint={t.projects.nameHint}
            error={tried ? mistake : undefined}
            mono
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            value={name}
            onValueChange={(next) => setName(next.trim())}
          />
        )}
      </form>
    </Dialog>
  );
}

/** One button for everything that can be made. */
export function CreateMenu() {
  const { t } = useI18n();
  const denied = useRights().denied("admin");
  const start = useCreation();
  const button = (
    <Button variant="primary" denied={denied} icon={<Plus aria-hidden size={16} />}>
      {t.create.open}
      <ChevronDown aria-hidden size={14} className="max-sm:hidden" />
    </Button>
  );
  // The reason shows on the button: there is nothing to open.
  if (denied) return button;
  return (
    <WideMenu
      trigger={button}
      groups={(Object.keys(groups) as (keyof typeof groups)[]).map((g) => ({
        label: t.create.groups[g],
        items: groups[g].map((what) => ({
          id: what,
          ...t.create.what[what],
          icon: icons[what],
          onSelect: () => start(what),
        })),
      }))}
    />
  );
}
