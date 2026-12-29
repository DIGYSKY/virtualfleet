import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import { type ApiError, api, ask, type InstanceType, type LogLine } from "@/api/client";
import { sessionQuery } from "@/api/queries";
import type { ShownLine } from "@/components/LogView";
import { plainText } from "@/lib/terminal";

const firstLines = 500;
/** More would slow the page down. */
export const keptLines = 2000;
// A chatty program must not draw the page again for each line.
const pace = 100;

export type LogsStatus = "connecting" | "open" | "lost" | "refused" | "ended";

const address = (name: string, query: Record<string, string | undefined>) => {
  const given = Object.entries(query).filter((e): e is [string, string] => !!e[1]);
  return `/api/v1/instances/${encodeURIComponent(name)}/logs?${new URLSearchParams(given)}`;
};

/** A file with everything the engine has kept, not only the lines on screen. */
export const logsFile = (name: string, type?: InstanceType) => address(name, { download: "true", type });

/** Follows the logs of a container, through its restarts and the cuts of the network. */
export const useLogs = (name: string, type?: InstanceType) =>
  useStream(address(name, { follow: "true", tail: String(firstLines), type }), () =>
    ask(api.GET("/instances/{name}/logs", { params: { path: { name }, query: { type, tail: 1 } } })),
  );

/** Follows the log of a version, until it is complete. */
export const useReleaseLog = (name: string, number: number) =>
  useStream(`/api/v1/apps/${encodeURIComponent(name)}/releases/${number}/log?follow=true`, () =>
    ask(api.GET("/apps/{name}/releases/{number}/log", { params: { path: { name, number } } })),
  );

/** Follows what a script prints in a new VM, until it ends. */
export const useScriptLog = (name: string, number: number) =>
  useStream(`/api/v1/instances/${encodeURIComponent(name)}/scripts/${number}/log?follow=true`, () =>
    ask(api.GET("/instances/{name}/scripts/{number}/log", { params: { path: { name, number } } })),
  );

/** Follows what a routine prints, until it ends. */
export const useExecutionLog = (name: string, number: number) =>
  useStream(`/api/v1/routines/${encodeURIComponent(name)}/executions/${number}/log?follow=true`, () =>
    ask(api.GET("/routines/{name}/executions/{number}/log", { params: { path: { name, number } } })),
  );

/** `check` asks for the same lines without following them: it tells why the stream is refused. */
function useStream(url: string, check: () => Promise<unknown>) {
  const [lines, setLines] = useState<readonly ShownLine[]>([]);
  const [status, setStatus] = useState<LogsStatus>("connecting");
  const [error, setError] = useState<ApiError | null>(null);
  const [attempt, setAttempt] = useState(0);
  const count = useRef(0);
  const client = useQueryClient();
  const asking = useRef(check);
  asking.current = check;

  // biome-ignore lint/correctness/useExhaustiveDependencies: a new attempt starts afresh
  useEffect(() => {
    let waiting: ShownLine[] = [];
    let drawing: ReturnType<typeof setTimeout> | undefined;
    let left = false;
    setLines([]);
    setStatus("connecting");
    setError(null);

    const draw = () => {
      drawing = undefined;
      const fresh = waiting;
      waiting = [];
      setLines((now) => [...now, ...fresh].slice(-keptLines));
    };
    // When it connects again, the browser asks for the lines it has missed.
    const source = new EventSource(url);
    source.onopen = () => setStatus("open");
    source.addEventListener("log", (event) => {
      const line: LogLine = JSON.parse(event.data);
      waiting.push({ id: count.current++, time: line.time, source: line.source, text: plainText(line.text) });
      drawing ??= setTimeout(draw, pace);
    });
    source.addEventListener("end", () => {
      source.close();
      setStatus("ended");
    });
    source.onerror = async () => {
      if (source.readyState !== EventSource.CLOSED) return setStatus("lost");
      // The stream does not say why it was refused: ask again without it.
      try {
        await asking.current();
        if (!left) setStatus("refused");
      } catch (reason) {
        if (left) return;
        // Goes back to the login if the session has ended.
        client.invalidateQueries({ queryKey: sessionQuery.queryKey });
        setError(reason as ApiError);
        setStatus("refused");
      }
    };
    return () => {
      left = true;
      source.close();
      clearTimeout(drawing);
    };
  }, [url, attempt, client]);

  return { lines, status, error, retry: useCallback(() => setAttempt((n) => n + 1), []) };
}
