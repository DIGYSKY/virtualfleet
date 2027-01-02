import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { alertsQuery, approvalsQuery, sessionQuery, settingsQuery } from "@/api/queries";

// Engines send events in bursts: one refresh is enough for each burst.
const burst = 300;
const retryDelay = 5000;

/** Reads everything on screen again when something changes. Says if the server is out of reach. */
export function useLive() {
  const client = useQueryClient();
  const [lost, setLost] = useState(false);

  useEffect(() => {
    let refreshing: ReturnType<typeof setTimeout> | undefined;
    let retrying: ReturnType<typeof setTimeout> | undefined;
    let source: EventSource;

    const refresh = () => {
      refreshing ??= setTimeout(() => {
        refreshing = undefined;
        // Neither the session nor Docker Hub changes with the instances, and the past stays.
        client.invalidateQueries({
          predicate: (q) =>
            ![
              "session",
              "access",
              "images",
              "history",
              "check",
              "repository",
              "opened-domains",
              "report",
            ].includes(String(q.queryKey[0])),
        });
      }, burst);
    };
    const connect = () => {
      source = new EventSource("/api/v1/events");
      source.onopen = () => {
        setLost(false);
        // The server cuts the stream when the role changes.
        client.invalidateQueries({ queryKey: sessionQuery.queryKey });
        refresh(); // nothing is replayed: something may have been missed
      };
      source.addEventListener("instance", refresh);
      source.addEventListener("operation", refresh);
      source.addEventListener("entrypoint", refresh);
      source.addEventListener("group", refresh);
      source.addEventListener("network", refresh);
      source.addEventListener("storage", refresh);
      source.addEventListener("adoption", refresh);
      source.addEventListener("project", refresh);
      source.addEventListener("domain", refresh);
      source.addEventListener("backup", () => client.invalidateQueries({ queryKey: ["backups"] }));
      source.addEventListener("routine", () => client.invalidateQueries({ queryKey: ["routines"] }));
      source.addEventListener("alert", () => client.invalidateQueries({ queryKey: alertsQuery.queryKey }));
      source.addEventListener("approval", () =>
        client.invalidateQueries({ queryKey: approvalsQuery.queryKey }),
      );
      source.addEventListener("settings", () =>
        client.invalidateQueries({ queryKey: settingsQuery.queryKey }),
      );
      source.onerror = () => {
        setLost(true);
        // The browser connects again by itself, unless the server has refused.
        if (source.readyState !== EventSource.CLOSED) return;
        client.invalidateQueries({ queryKey: sessionQuery.queryKey });
        clearTimeout(retrying);
        retrying = setTimeout(connect, retryDelay);
      };
    };
    connect();
    return () => {
      source.close();
      clearTimeout(refreshing);
      clearTimeout(retrying);
    };
  }, [client]);

  return { lost };
}
