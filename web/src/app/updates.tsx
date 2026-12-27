import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { type App, api, ask } from "@/api/client";
import { projectsQuery } from "@/api/queries";
import { Button } from "@/components/Button";
import { CodeBlock } from "@/components/CodeBlock";
import { Dialog } from "@/components/Dialog";
import { Notice, Skeleton } from "@/components/Notice";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";
import { formatAt } from "@/lib/format";
import { useErrorText } from "./actions";
import type { useDeployments } from "./deployments";
import { offerName } from "./projects";
import { useRights } from "./rights";

/** What makes a new version of an app, in one line. */
export function useFollows() {
  const { t } = useI18n();
  return (a: App) => {
    if (a.template) return t.catalog.follows(a.line ?? "");
    const what = a.trigger === "tag" || a.trigger === "release" ? (a.pattern ?? "") : a.branch;
    return [t.apps.follows[a.trigger](what), a.approve && a.trigger !== "manual" && t.apps.withApproval]
      .filter(Boolean)
      .join(", ");
  };
}

/** Stops the automatic updates of an app for a while, or goes on. */
function usePause(app: App) {
  const { t } = useI18n();
  const client = useQueryClient();
  const toast = useToast();
  const errorText = useErrorText();
  const [busy, setBusy] = useState(false);
  const set = async (paused: boolean) => {
    setBusy(true);
    try {
      await ask(api.PATCH("/apps/{name}", { params: { path: { name: app.name } }, body: { paused } }));
      toast.success(paused ? t.apps.pausedNow : t.apps.resumed);
    } catch (error) {
      toast.failure(t.apps.pauseFailed, errorText(error));
    } finally {
      setBusy(false);
      client.invalidateQueries({ queryKey: projectsQuery.queryKey });
    }
  };
  return { busy, set };
}

/** What keeps the new versions from going online by themselves. */
export function UpdateNotices({
  app,
  deployments,
}: {
  app: App;
  deployments: ReturnType<typeof useDeployments>;
}) {
  const { t } = useI18n();
  const { denied } = useRights();
  const pause = usePause(app);
  const { offer } = app;
  if (app.paused) {
    return (
      <Notice
        tone="warning"
        title={t.apps.paused}
        actions={
          <Button busy={pause.busy} denied={denied("admin")} onClick={() => pause.set(false)}>
            {t.apps.resume}
          </Button>
        }
      >
        {t.apps.pausedHint}
      </Notice>
    );
  }
  return (
    <>
      {app.repository_error && (
        <Notice tone="danger" title={t.apps.unread}>
          <p className="m-0 break-words">{app.repository_error}</p>
          <p className="m-0 mt-1">{t.apps.unreadHint}</p>
        </Notice>
      )}
      {offer && (
        <Notice
          tone="warning"
          title={t.apps.offer(offerName(offer))}
          actions={
            <Button
              variant="primary"
              busy={deployments.busy === "deploy"}
              denied={denied("operator")}
              onClick={() => deployments.deploy(offer.commit)}
            >
              {t.apps.accept}
            </Button>
          }
        >
          {t.apps.offerHint}
        </Notice>
      )}
    </>
  );
}

/** Under the settings of an app: the last look, the pause and the webhook. */
export function UpdateActions({ app }: { app: App }) {
  const { t, locale } = useI18n();
  const { denied } = useRights();
  const pause = usePause(app);
  if (app.trigger === "manual") return null;
  return (
    <div className="mt-3 flex flex-col gap-2.5">
      {app.looked_at && (
        <p className="m-0 text-muted text-sm">{t.apps.lookedAt(formatAt(app.looked_at, locale))}</p>
      )}
      <div className="flex flex-wrap gap-2">
        {!app.paused && (
          <Button size="sm" busy={pause.busy} denied={denied("admin")} onClick={() => pause.set(true)}>
            {t.apps.pause}
          </Button>
        )}
        <Hook app={app} />
      </div>
    </div>
  );
}

function Hook({ app }: { app: App }) {
  const { t } = useI18n();
  const { denied } = useRights();
  const errorText = useErrorText();
  const [open, setOpen] = useState(false);
  const [path, setPath] = useState("");
  const [failure, setFailure] = useState<unknown>();
  const show = async () => {
    setOpen(true);
    setFailure(undefined);
    try {
      setPath((await ask(api.GET("/apps/{name}/hook", { params: { path: { name: app.name } } }))).path);
    } catch (error) {
      setFailure(error);
    }
  };
  return (
    <>
      <Button size="sm" denied={denied("admin")} onClick={show}>
        {t.apps.hook}
      </Button>
      <Dialog
        open={open}
        onOpenChange={setOpen}
        title={t.apps.hookTitle(app.name)}
        description={t.apps.hookBody}
        footer={<Button onClick={() => setOpen(false)}>{t.close}</Button>}
      >
        {failure !== undefined ? (
          <Notice tone="danger" title={t.apps.hookFailed}>
            {errorText(failure)}
          </Notice>
        ) : path ? (
          <div className="flex flex-col gap-3">
            <CodeBlock label={t.apps.hookAddress} code={`${location.origin}${path}`} />
            <p className="m-0 text-muted text-sm">{t.apps.hookSecret}</p>
          </div>
        ) : (
          <Skeleton lines={2} />
        )}
      </Dialog>
    </>
  );
}
