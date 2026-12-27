import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, type ConsoleMode, type ErrorCode, type InstanceType } from "@/api/client";
import { sessionQuery } from "@/api/queries";

const protocol = "virtualfleet.console.v1";
/** How often the server hears that someone uses a screen. */
const pace = 10_000;

/** Why a console has ended. `cut`: the network, or a server that does not answer. */
export type ConsoleEnd = {
  why: "closed" | "ended" | "stopping" | "failed" | "loggedOut" | "idle" | "taken" | "cut";
  error?: ApiError;
};

// The close codes are described in api/openapi.yaml.
const ends: Record<number, ConsoleEnd["why"]> = {
  1000: "ended",
  1001: "stopping",
  4000: "failed",
  4001: "loggedOut",
  4002: "idle",
  4003: "taken",
};

export type ConsoleOptions = { type?: InstanceType; mode: ConsoleMode; shell?: string; user?: string };

/** What a terminal or a screen needs from a console. */
export type Channel = {
  /** Opens the console, and gives what it shows. */
  open: (show: (data: Uint8Array<ArrayBuffer>) => void) => void;
  send: (data: Uint8Array<ArrayBuffer>) => void;
  /** Tells the size of the terminal, in characters. Better before it opens. */
  resize: (columns: number, rows: number) => void;
  /** Tells that someone is there. What a terminal sends already says it. */
  active: () => void;
};

const consoleAddress = (name: string, options: ConsoleOptions, size: [number, number] | undefined) => {
  const query = { ...options, columns: size?.[0].toString(), rows: size?.[1].toString() };
  const given = Object.entries(query).filter((e): e is [string, string] => !!e[1]);
  const path = `/api/v1/instances/${encodeURIComponent(name)}/console?${new URLSearchParams(given)}`;
  return new URL(path, location.href.replace(/^http/, "ws")).href;
};

type Handlers = { onOpen: () => void; onIdle: (seconds: number) => void; onEnd: (end: ConsoleEnd) => void };

function toChannel(name: string, options: ConsoleOptions, { onOpen, onIdle, onEnd }: Handlers) {
  let socket: WebSocket | undefined;
  let size: [number, number] | undefined;
  let told = 0;
  let closed = false;
  const send = (data: string | Uint8Array<ArrayBuffer>) => {
    if (socket?.readyState === WebSocket.OPEN) socket.send(data);
  };
  const channel: Channel = {
    open(show) {
      if (socket || closed) return;
      socket = new WebSocket(consoleAddress(name, options, size), protocol);
      socket.binaryType = "arraybuffer";
      socket.onopen = onOpen;
      socket.onmessage = ({ data }: MessageEvent<string | ArrayBuffer>) => {
        if (typeof data !== "string") return show(new Uint8Array(data));
        const message = JSON.parse(data);
        if (message.type === "idle") onIdle(message.seconds);
      };
      socket.onclose = ({ code, reason }) => {
        const why = ends[code] ?? "cut";
        const [, kind, message] = reason.match(/^(\w+): (.*)$/s) ?? [];
        const error = new ApiError((kind ?? "internal") as ErrorCode, message);
        onEnd(why === "failed" ? { why, error } : { why });
      };
    },
    send,
    resize(columns, rows) {
      if (size?.[0] === columns && size[1] === rows) return;
      size = [columns, rows];
      send(JSON.stringify({ type: "resize", columns, rows }));
    },
    active() {
      if (Date.now() - told < pace) return;
      told = Date.now();
      send(JSON.stringify({ type: "active" }));
    },
  };
  const close = () => {
    closed = true;
    if (!socket) return;
    socket.onopen = socket.onmessage = socket.onclose = null;
    socket.close(1000);
  };
  return { channel, close };
}

type State = {
  channel?: Channel;
  status: "connecting" | "open" | "closed";
  end?: ConsoleEnd;
  /** Nobody uses it: how many seconds are left. */
  idle?: number;
};

/** One console of an instance. It opens again when the options change. */
export function useConsole(name: string, { type, mode, shell, user }: ConsoleOptions) {
  const client = useQueryClient();
  const [state, setState] = useState<State>({ status: "connecting" });
  const [attempt, setAttempt] = useState(0);
  const closeNow = useRef(() => {});

  // biome-ignore lint/correctness/useExhaustiveDependencies: a new attempt starts afresh
  useEffect(() => {
    const { channel, close } = toChannel(
      name,
      { type, mode, shell, user },
      {
        onOpen: () => setState((now) => ({ ...now, status: "open" })),
        onIdle: (idle) => setState((now) => ({ ...now, idle })),
        onEnd: (end) => {
          // The browser does not say why it could not connect: the session may have ended.
          if (end.why === "cut" || end.why === "loggedOut") {
            client.invalidateQueries({ queryKey: sessionQuery.queryKey });
          }
          setState({ status: "closed", end });
        },
      },
    );
    closeNow.current = close;
    const used = () => setState((now) => (now.idle === undefined ? now : { ...now, idle: undefined }));
    const shown: Channel = {
      ...channel,
      send: (data) => {
        channel.send(data);
        // A screen talks even when nobody touches anything.
        if (mode !== "screen") used();
      },
      active: () => {
        channel.active();
        used();
      },
    };
    setState({ channel: shown, status: "connecting" });
    return close;
  }, [name, type, mode, shell, user, attempt, client]);

  return {
    ...state,
    close: useCallback(() => {
      closeNow.current();
      setState({ status: "closed", end: { why: "closed" } });
    }, []),
    reopen: useCallback(() => setAttempt((n) => n + 1), []),
  };
}
