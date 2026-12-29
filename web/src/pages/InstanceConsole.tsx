import clsx from "clsx";
import { Maximize, Minimize, TerminalSquare } from "lucide-react";
import { lazy, type ReactNode, Suspense, useEffect, useId, useRef, useState } from "react";
import type { ConsoleMode, InstanceDetail } from "@/api/client";
import { actionIcons, useAct, useDenied, useErrorText } from "@/app/actions";
import { type ConsoleEnd, useConsole } from "@/app/console";
import { actionsFor, viewHref } from "@/app/instances";
import { useRights } from "@/app/rights";
import { Button, buttonClass } from "@/components/Button";
import { Card } from "@/components/Card";
import type { ConsoleHandle } from "@/components/consoleHandle";
import { SelectField, TextAreaField } from "@/components/Field";
import { EmptyState, Notice } from "@/components/Notice";
import type { Keyboard } from "@/components/Screen";
import { SegmentedControl } from "@/components/SegmentedControl";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";
import { ConnectCommands } from "./ConnectCard";
import { PasswordDialog } from "./PasswordDialog";

// Each one is as heavy as the rest of the interface: they come when they are needed.
const Terminal = lazy(() => import("@/components/Terminal"));
const Screen = lazy(() => import("@/components/Screen"));

const serialSize = { columns: 80, rows: 24 };
const keyboardKey = "virtualfleet.keyboard";

function useKeyboard() {
  const [keyboard, setKeyboard] = useState<Keyboard>(() => {
    try {
      return localStorage.getItem(keyboardKey) === "same" ? "same" : "us";
    } catch {
      return "us"; // storage may be blocked
    }
  });
  const choose = (next: Keyboard) => {
    setKeyboard(next);
    try {
      localStorage.setItem(keyboardKey, next);
    } catch {
      // The choice then lasts until the page is closed.
    }
  };
  return [keyboard, choose] as const;
}

/** The screen or the serial console of a VM, a terminal in a container. */
export function InstanceConsole({ i, busy }: { i: InstanceDetail; busy: boolean }) {
  const { t } = useI18n();
  const act = useAct();
  const { can } = useRights();
  const denied = useDenied();
  if (!can("operator")) return <Forbidden i={i} />;
  if (i.ownership !== "managed") {
    return (
      <Card title={t.console.external}>
        <p className="m-0 mb-4 text-muted">{t.console.externalHint}</p>
        <ConnectCommands i={i} />
      </Card>
    );
  }
  if (i.state !== "running" && i.state !== "paused") {
    const start = actionsFor(i).includes("start") && !denied(i, "start");
    return (
      <Card>
        <EmptyState
          title={t.console.notRunning(i.name)}
          action={
            start && (
              <Button
                variant="primary"
                icon={actionIcons.start}
                disabled={busy}
                focusableWhenDisabled
                onClick={() => act(i, "start")}
              >
                {t.actions.start}
              </Button>
            )
          }
        >
          {t.console.notRunningHint}
        </EmptyState>
      </Card>
    );
  }
  const [first] = i.consoles ?? [];
  if (!first) {
    return (
      <Card>
        <EmptyState title={t.console.none}>
          {i.type === "ctr" && !can("admin") && t.inside.privilegedConsole}
        </EmptyState>
      </Card>
    );
  }
  return <Session i={i} modes={i.consoles ?? []} first={first} />;
}

function Forbidden({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  return (
    <Card title={t.consoleDenied.title}>
      <p className="m-0 max-w-[62ch]">
        {t.consoleDenied.body} {t.roles.ask}
      </p>
      <div className="mt-4 flex flex-wrap gap-2">
        {i.type === "ctr" && (
          <Link href={viewHref(i, "logs")} className={buttonClass("primary")}>
            {t.consoleDenied.logs}
          </Link>
        )}
        <Link href={viewHref(i, "measures")} className={buttonClass()}>
          {t.consoleDenied.measures}
        </Link>
      </div>
    </Card>
  );
}

function Session({ i, modes, first }: { i: InstanceDetail; modes: ConsoleMode[]; first: ConsoleMode }) {
  const { t } = useI18n();
  const { can } = useRights();
  const [giving, setGiving] = useState(false);
  const [mode, setMode] = useState(first);
  const [shell, setShell] = useState<keyof typeof t.console.shells>("");
  const [user, setUser] = useState<keyof typeof t.console.accounts>("");
  const [keyboard, setKeyboard] = useKeyboard();
  const [unknownKey, setUnknownKey] = useState(false);
  const [pasting, setPasting] = useState(false);
  const session = useConsole(i.name, { mode, shell, user });
  const { channel, status, end, idle } = session;
  const open = status === "open";
  const { settings } = i;

  const frame = useRef<HTMLElement>(null);
  const handle = useRef<ConsoleHandle>(null);
  const closing = useRef<HTMLButtonElement>(null);
  const [full, toggleFull] = useFullscreen(frame);
  const hint = useId();

  const onReady = () => {
    // Coming here is asking to type, unless something else was chosen since.
    const { activeElement } = document;
    if (activeElement === document.body || activeElement?.ariaCurrent) {
      handle.current?.focus();
      frame.current?.scrollIntoView({ block: "nearest" });
    }
  };
  // So that the next console takes the keyboard: Enter would press the button again.
  const leaveButton = () => (document.activeElement as HTMLElement | null)?.blur();
  const reopen = () => {
    leaveButton();
    session.reopen();
  };
  const onRelease = () => closing.current?.focus();
  const common = { describedBy: hint, onReady, onRelease, ref: handle };
  const labels = { screen: t.console.screenOf, serial: t.console.serialOf, shell: t.console.shellOf };
  const label = labels[mode](i.name);

  const hints = [
    mode === "serial" && t.console.enter,
    // GRUB breaks a standard card that the UEFI firmware has set up.
    mode === "screen" && settings?.firmware === "uefi" && !settings.video && t.console.blackScreen,
    mode === "screen" && t.console.asText,
    t.console.release,
  ].filter(Boolean);

  return (
    <section
      ref={frame}
      aria-label={t.console.title}
      className={clsx(
        "flex min-w-0 flex-col gap-3.5 bg-surface p-3.5",
        !full && "rounded-lg border border-line",
      )}
    >
      <div className="flex flex-wrap items-end gap-x-4 gap-y-3">
        {modes.length > 1 && (
          <SegmentedControl
            label={t.console.mode}
            segments={modes.map((m) => ({ value: m, label: t.console.modes[m] }))}
            value={mode}
            onValueChange={(next) => {
              leaveButton();
              setMode(next);
              setUnknownKey(false);
            }}
          />
        )}
        {/* What opens a list has no room in full screen, which only shows this frame. */}
        {mode === "shell" && !full && (
          <>
            <SelectField
              label={t.console.shell}
              options={toOptions(t.console.shells)}
              value={shell}
              onValueChange={setShell}
              className="w-40"
            />
            <SelectField
              label={t.console.account}
              options={toOptions(t.console.accounts)}
              value={user}
              onValueChange={setUser}
              className="w-44"
            />
          </>
        )}
        <span role="status" className="flex min-h-10 items-center gap-2 text-muted">
          <span
            aria-hidden
            className={`size-2.5 rounded-full ${open ? "bg-success" : status === "closed" ? "bg-field" : "animate-pulse bg-field"}`}
          />
          {t.console[status]}
        </span>
        <div className="ml-auto flex flex-wrap gap-2">
          {mode === "screen" && (
            <Button disabled={!open} onClick={() => handle.current?.ctrlAltDel?.()}>
              {t.console.ctrlAltDel}
            </Button>
          )}
          <Button disabled={!open} aria-expanded={pasting && open} onClick={() => setPasting(!pasting)}>
            {t.console.paste}
          </Button>
          <Button
            icon={full ? <Minimize aria-hidden size={16} /> : <Maximize aria-hidden size={16} />}
            onClick={toggleFull}
          >
            {full ? t.console.leaveFullscreen : t.console.fullscreen}
          </Button>
          <Button ref={closing} onClick={status === "closed" ? reopen : session.close}>
            {status === "closed" ? t.console.reopenShort : t.console.close}
          </Button>
        </div>
      </div>
      {pasting && open && (
        <Paste
          hint={mode === "screen" ? t.console.pasteHint : undefined}
          type={async (text, signal) => (await handle.current?.type(text, signal)) ?? ""}
          onSent={() => {
            setPasting(false);
            handle.current?.focus();
          }}
        />
      )}
      {idle !== undefined && (
        <Notice
          tone="warning"
          announce
          title={t.console.idle(idle)}
          actions={<Button onClick={() => channel?.active()}>{t.console.stay}</Button>}
        />
      )}
      <div className="grid grid-cols-1 grid-rows-1 h-[max(28rem,calc(100dvh-24rem))] grow overflow-hidden rounded-md border border-terminal-line bg-terminal p-2 text-terminal-ink">
        {end ? (
          <Ended end={end} name={i.name} running={i.state === "running"} reopen={reopen} />
        ) : (
          channel && (
            <Suspense>
              {mode === "screen" ? (
                <Screen
                  {...common}
                  label={label}
                  channel={channel}
                  keyboard={keyboard}
                  onUnknownKey={setUnknownKey}
                />
              ) : (
                <Terminal
                  {...common}
                  label={label}
                  channel={channel}
                  size={mode === "serial" ? serialSize : undefined}
                  quiet={mode === "serial" && open ? t.console.quiet : undefined}
                />
              )}
            </Suspense>
          )
        )}
      </div>
      <div className="flex flex-wrap items-start justify-between gap-x-8 gap-y-3.5">
        <div className="flex min-w-0 flex-1 basis-96 flex-col gap-1 text-muted text-sm">
          <p role="status" className="m-0 font-medium text-warning empty:hidden">
            {unknownKey && t.console.unknownKey}
          </p>
          {i.type === "vm" && i.password_login === false && (
            <>
              <Line>{t.console.noPassword}</Line>
              {can("admin") && !i.parent && (
                <Button className="mb-1 self-start" onClick={() => setGiving(true)}>
                  {t.console.setPassword}
                </Button>
              )}
              {giving && <PasswordDialog i={i} onClose={() => setGiving(false)} />}
            </>
          )}
          {i.type === "vm" && !modes.includes("screen") && <Line>{t.console.noScreen}</Line>}
          <p id={hint} className="m-0">
            {hints.join(" ")}
          </p>
          <p className="m-0">
            {t.console.command} <code className="font-mono text-ink">vfctl console {i.name}</code>
          </p>
        </div>
        {mode === "screen" && !full && (
          <SelectField
            label={t.console.keyboard}
            options={toOptions(t.console.keyboards)}
            value={keyboard}
            onValueChange={(next) => {
              setKeyboard(next);
              setUnknownKey(false);
            }}
            hint={t.console.keyboardHint}
            className="w-72"
          />
        )}
      </div>
    </section>
  );
}

const Line = ({ children }: { children: ReactNode }) => <p className="m-0">{children}</p>;

const toOptions = <V extends string>(labels: Record<V, string>) =>
  (Object.entries(labels) as [V, string][]).map(([value, label]) => ({ value, label }));

/** Says why the console is no longer there. */
function Ended({
  end,
  name,
  running,
  reopen,
}: {
  end: ConsoleEnd;
  name: string;
  running: boolean;
  reopen: () => void;
}) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const why = {
    failed: end.error && errorText(end.error),
    taken: t.console.takenHint,
    idle: `${t.console.keepsRunning(name)} ${t.console.idleHint}`,
  }[end.why as string];
  return (
    <div role="status" className="flex flex-col items-center justify-center gap-2 px-6 text-center">
      <TerminalSquare aria-hidden size={28} className="text-terminal-muted" />
      <p className="heading m-0 text-lg">{t.console.ends[end.why]}</p>
      <p className="m-0 max-w-[60ch] text-terminal-muted">
        {why ?? (running && t.console.keepsRunning(name))}
      </p>
      <Button className="mt-2" onClick={reopen}>
        {t.console.reopen}
      </Button>
    </div>
  );
}

/** A console has no clipboard: the text is typed there, key by key. */
function Paste({
  hint,
  type,
  onSent,
}: {
  hint?: string;
  type: (text: string, signal: AbortSignal) => Promise<string>;
  onSent: () => void;
}) {
  const { t } = useI18n();
  const [text, setText] = useState("");
  const [unknown, setUnknown] = useState("");
  const [sending, setSending] = useState<AbortController>();
  const form = useRef<HTMLFormElement>(null);
  useEffect(() => form.current?.querySelector("textarea")?.focus(), []);
  useEffect(() => () => sending?.abort(), [sending]);

  const send = async () => {
    const controller = new AbortController();
    setSending(controller);
    const left = await type(text, controller.signal);
    if (controller.signal.aborted) return;
    setSending(undefined);
    setUnknown(left);
    if (!left) onSent();
  };
  return (
    <form
      ref={form}
      onSubmit={(e) => {
        e.preventDefault();
        send();
      }}
      className="flex flex-col items-start gap-2.5"
    >
      <TextAreaField
        label={t.console.pasteLabel}
        rows={4}
        mono
        hint={hint}
        value={text}
        onValueChange={(next) => {
          setText(next);
          setUnknown("");
        }}
        error={unknown ? t.console.pasteUnknown(unknown) : undefined}
        className="w-full"
      />
      {sending ? (
        <Button
          onClick={() => {
            sending.abort();
            setSending(undefined);
          }}
        >
          {t.console.pasteStop}
        </Button>
      ) : (
        <Button type="submit" variant="primary" disabled={!text}>
          {t.console.pasteSend}
        </Button>
      )}
    </form>
  );
}

type KeyboardLock = { lock?: (keys: string[]) => Promise<void>; unlock?: () => void };

function useFullscreen(frame: { current: HTMLElement | null }) {
  const [full, setFull] = useState(false);
  useEffect(() => {
    const look = () => setFull(!!frame.current && document.fullscreenElement === frame.current);
    document.addEventListener("fullscreenchange", look);
    return () => document.removeEventListener("fullscreenchange", look);
  }, [frame]);
  const toggle = async () => {
    // Where the browser can, a short press on Escape goes to the console: vi needs it.
    const { keyboard } = navigator as { keyboard?: KeyboardLock };
    if (document.fullscreenElement) {
      keyboard?.unlock?.();
      await document.exitFullscreen();
      return;
    }
    await frame.current?.requestFullscreen().catch(() => undefined);
    await keyboard?.lock?.(["Escape"]).catch(() => undefined);
  };
  return [full, toggle] as const;
}
