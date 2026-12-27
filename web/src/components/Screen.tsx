import RFB from "@novnc/novnc";
import { type Ref, useEffect, useImperativeHandle, useRef } from "react";
import type { Channel } from "@/app/console";
import { isMac, type Stroke, strokeOf, translate } from "@/lib/usKeyboard";
import { type ConsoleHandle, releases } from "./consoleHandle";

/** `us`: types the character of the key. `same`: presses the key at the same place. */
export type Keyboard = "us" | "same";

// In milliseconds. The keyboard of a VM only keeps 16 bytes: faster, it loses keys.
const typingPace = 30;
const modifiers = [
  "ControlLeft",
  "ControlRight",
  "AltLeft",
  "AltRight",
  "ShiftLeft",
  "ShiftRight",
  "MetaLeft",
  "MetaRight",
];

export type ScreenProps = {
  /** Read by screen readers. */
  label: string;
  describedBy?: string;
  channel: Channel;
  keyboard: Keyboard;
  /** A key that an American keyboard does not have, or nothing once another one works. */
  onUnknownKey: (unknown: boolean) => void;
  onReady: () => void;
  /** The user wants the keyboard back. */
  onRelease: () => void;
  ref?: Ref<ConsoleHandle>;
};

/** noVNC wants a WebSocket: this one only carries what the console shows. */
function toSocket(channel: Channel) {
  const socket = {
    readyState: WebSocket.OPEN as number,
    binaryType: "arraybuffer",
    protocol: "",
    onopen: null,
    onclose: null as ((e: { code: number }) => void) | null,
    onerror: null,
    onmessage: null as ((e: { data: ArrayBuffer }) => void) | null,
    send: (data: Uint8Array<ArrayBuffer>) => channel.send(data),
    close: () => queueMicrotask(() => socket.onclose?.({ code: 1000 })),
  };
  return socket;
}

const press = (rfb: RFB, stroke: Stroke) => {
  for (const code of stroke) rfb.sendKey(0, code, true);
  for (const code of stroke.toReversed()) rfb.sendKey(0, code, false);
};

/** The screen of a VM, with its keyboard and its mouse. */
export default function Screen(props: ScreenProps) {
  const { label, describedBy = "", channel, ref } = props;
  const box = useRef<HTMLDivElement>(null);
  const shown = useRef<RFB>(null);
  const latest = useRef(props);
  latest.current = props;

  useImperativeHandle(
    ref,
    () => ({
      focus: () => shown.current?.focus(),
      ctrlAltDel: () => {
        shown.current?.sendCtrlAltDel();
        channel.active();
      },
      type: async (text, signal) => {
        const unknown = new Set<string>();
        const rfb = shown.current;
        let shift = false;
        // Held from one capital to the next: fewer keys, fewer losses.
        const hold = (next: boolean) => {
          if (next !== shift) rfb?.sendKey(0, "ShiftLeft", next);
          shift = next;
        };
        for (const character of text.replaceAll("\r\n", "\n")) {
          if (signal.aborted || !rfb || shown.current !== rfb) break;
          const stroke = strokeOf(character);
          if (!stroke) {
            unknown.add(character);
            continue;
          }
          hold(stroke.length > 1);
          press(rfb, stroke.slice(-1));
          channel.active();
          await new Promise((done) => setTimeout(done, typingPace));
        }
        hold(false);
        return [...unknown].join(" ");
      },
    }),
    [channel],
  );

  useEffect(() => {
    const parent = box.current;
    if (!parent) return;
    const socket = toSocket(channel);
    const rfb = new RFB(parent, socket as unknown as WebSocket);
    rfb.scaleViewport = true;
    rfb.background = "transparent";
    shown.current = rfb;
    channel.open((data) => socket.onmessage?.({ data: data.buffer }));
    rfb.addEventListener("connect", () => latest.current.onReady());

    const canvas = parent.querySelector("canvas");
    if (canvas) canvas.tabIndex = 0;
    const mac = isMac();
    // Before noVNC, which sends each key at its own place.
    const onKey = (e: KeyboardEvent) => {
      channel.active();
      if (releases(e)) {
        e.stopPropagation();
        latest.current.onRelease();
        return;
      }
      if (latest.current.keyboard === "same") return;
      e.stopPropagation();
      if (e.metaKey) return; // a shortcut of this computer
      e.preventDefault();
      if (e.type !== "keydown") return;
      const stroke = translate(e, mac);
      if (stroke) press(rfb, stroke);
      if (stroke !== undefined) latest.current.onUnknownKey(!stroke);
    };
    // A key released elsewhere would stay down in the VM.
    const onBlur = () => {
      for (const code of modifiers) canvas?.dispatchEvent(new KeyboardEvent("keyup", { code }));
    };
    parent.addEventListener("keydown", onKey, true);
    parent.addEventListener("keyup", onKey, true);
    canvas?.addEventListener("blur", onBlur);
    for (const kind of ["pointerdown", "pointermove", "wheel"]) {
      parent.addEventListener(kind, channel.active, { passive: true, capture: true });
    }
    return () => {
      shown.current = null;
      parent.removeEventListener("keydown", onKey, true);
      parent.removeEventListener("keyup", onKey, true);
      for (const kind of ["pointerdown", "pointermove", "wheel"]) {
        parent.removeEventListener(kind, channel.active, true);
      }
      rfb.disconnect();
      parent.replaceChildren();
    };
  }, [channel]);

  // The canvas belongs to noVNC, which makes a new one for each connection.
  // biome-ignore lint/correctness/useExhaustiveDependencies: see above
  useEffect(() => {
    const canvas = box.current?.querySelector("canvas");
    canvas?.setAttribute("role", "application");
    canvas?.setAttribute("aria-label", label);
    canvas?.setAttribute("aria-describedby", describedBy);
  }, [label, describedBy, channel]);

  return (
    <div
      ref={box}
      className="h-full min-h-0 bg-terminal has-[canvas:focus-visible]:outline-3 has-[canvas:focus-visible]:outline-accent has-[canvas:focus-visible]:-outline-offset-3"
    />
  );
}
