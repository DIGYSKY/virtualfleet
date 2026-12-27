import { FitAddon } from "@xterm/addon-fit";
import { Terminal as Xterm } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import clsx from "clsx";
import { type Ref, useEffect, useImperativeHandle, useRef, useState } from "react";
import type { Channel } from "@/app/console";
import { allowSpanStyles, withStyleSheets } from "@/lib/strictStyles";
import { type ConsoleHandle, releases } from "./consoleHandle";

allowSpanStyles();

const font = '"JetBrains Mono Variable", Menlo, monospace';
const fontSize = 14;

export type TerminalProps = {
  /** Read by screen readers. */
  label: string;
  describedBy?: string;
  channel: Channel;
  /** For a line that cannot tell its size. Otherwise, the terminal fills its box. */
  size?: { columns: number; rows: number };
  /** Shown until the console says something. */
  quiet?: string;
  onReady: () => void;
  /** The user wants the keyboard back. */
  onRelease: () => void;
  ref?: Ref<ConsoleHandle>;
};

/** A terminal that shows a console. Dark in both themes. */
export default function Terminal({
  label,
  describedBy,
  channel,
  size,
  quiet,
  onReady,
  onRelease,
  ref,
}: TerminalProps) {
  const box = useRef<HTMLDivElement>(null);
  const shown = useRef<Xterm>(null);
  const latest = useRef({ label, describedBy, onReady, onRelease });
  latest.current = { label, describedBy, onReady, onRelease };
  const { columns, rows } = size ?? {};
  const [heard, setHeard] = useState<Channel>();

  useImperativeHandle(
    ref,
    () => ({
      focus: () => shown.current?.focus(),
      type: async (text) => {
        shown.current?.paste(text);
        return "";
      },
    }),
    [],
  );

  useEffect(() => {
    const parent = box.current;
    if (!parent) return;
    let left = false;
    let clean = () => {};
    const start = () => {
      if (left) return;
      const colours = getComputedStyle(parent);
      const terminal = new Xterm({
        ...(columns && rows && { cols: columns, rows }),
        fontFamily: font,
        fontSize,
        cursorBlink: !matchMedia("(prefers-reduced-motion: reduce)").matches,
        minimumContrastRatio: 4.5,
        screenReaderMode: true,
        scrollback: 5000,
        theme: { background: colours.backgroundColor, foreground: colours.color, cursor: colours.color },
      });
      const fit = new FitAddon();
      terminal.loadAddon(fit);
      withStyleSheets(() => terminal.open(parent));
      shown.current = terminal;

      const encoder = new TextEncoder();
      terminal.onData((text) => channel.send(encoder.encode(text)));
      // Old mouse reports are not text.
      terminal.onBinary((text) => channel.send(Uint8Array.from(text, (c) => c.charCodeAt(0))));
      terminal.attachCustomKeyEventHandler((e) => {
        if (releases(e)) {
          latest.current.onRelease();
          return false;
        }
        if (e.type === "keydown" && e.ctrlKey && e.shiftKey && e.code === "KeyC" && terminal.hasSelection()) {
          e.preventDefault();
          navigator.clipboard.writeText(terminal.getSelection()).catch(() => undefined);
          return false;
        }
        return true;
      });
      const resize = new ResizeObserver(() => {
        if (!columns) fit.fit();
      });
      terminal.onResize(({ cols, rows }) => !columns && channel.resize(cols, rows));
      resize.observe(parent);
      if (!columns) {
        fit.fit();
        channel.resize(terminal.cols, terminal.rows);
      }
      channel.open((data) => {
        terminal.write(data);
        setHeard(channel);
      });
      describe(parent, latest.current.label, latest.current.describedBy);
      latest.current.onReady();
      clean = () => {
        resize.disconnect();
        shown.current = null;
        terminal.dispose();
      };
    };
    // The size of a character is measured once.
    document.fonts.load(`${fontSize}px ${font}`).then(start, start);
    return () => {
      left = true;
      clean();
    };
  }, [channel, columns, rows]);

  useEffect(() => describe(box.current, label, describedBy), [label, describedBy]);

  return (
    <div className="relative h-full min-h-0">
      <div
        ref={box}
        className={clsx("h-full bg-terminal text-terminal-ink", size ? "overflow-auto" : "overflow-hidden")}
      />
      {quiet && heard !== channel && (
        <p className="pointer-events-none absolute inset-0 m-0 flex items-center justify-center px-6 text-center">
          {quiet}
        </p>
      )}
    </div>
  );
}

/** The field that gets the keys, which screen readers announce. */
function describe(box: HTMLElement | null, label: string, describedBy = "") {
  const field = box?.querySelector("textarea");
  field?.setAttribute("aria-label", label);
  field?.setAttribute("aria-describedby", describedBy);
}
