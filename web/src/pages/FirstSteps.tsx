import { useQuery } from "@tanstack/react-query";
import { GitBranch, Import, Store } from "lucide-react";
import type { ReactNode } from "react";
import type { Instance } from "@/api/client";
import { nodeQuery } from "@/api/queries";
import { useCreation } from "@/app/Creations";
import { useRights } from "@/app/rights";
import { Button, buttonClass } from "@/components/Button";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";

/** VirtualFleet runs nothing here yet: what is on the node, if anything, was there before. */
export const isNew = (items: readonly Instance[]) => !items.some((i) => i.ownership === "managed");

const icon = { "aria-hidden": true, size: 26, className: "text-accent" } as const;

/** Where to begin on a node that is still empty. */
export function FirstSteps({ items }: { items: readonly Instance[] }) {
  const { t } = useI18n();
  const words = t.firstSteps;
  const start = useCreation();
  const denied = useRights().denied("admin");
  const { data: node } = useQuery(nodeQuery);
  const answering = (node?.engines ?? []).filter((e) => e.available).map((e) => words.engine[e.engine]);
  // What runs in a VM goes with it.
  const there = items.filter((i) => !i.parent);
  const containers = there.filter((i) => i.type === "ctr").length;
  const found = words.found(containers, there.length - containers);
  return (
    <section aria-label={words.title} className="flex flex-col gap-3">
      <p className="m-0 text-muted">
        {answering.length > 0 && `${words.answer(answering)} `}
        {words.where}
      </p>
      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(17rem,100%),1fr))] gap-4">
        <Step
          icon={<Store {...icon} />}
          title={words.catalog}
          action={
            <Link href="/catalog" className={buttonClass("primary")}>
              {words.openCatalog}
            </Link>
          }
        >
          {words.catalogHint}
        </Step>
        <Step
          icon={<GitBranch {...icon} />}
          title={words.git}
          action={
            <Button denied={denied} onClick={() => start("git")}>
              {words.link}
            </Button>
          }
        >
          {words.gitHint}
        </Step>
        <Step
          icon={<Import {...icon} />}
          title={words.adopt}
          action={
            there.length > 0 && (
              <Link href="/instances?show=external" className={buttonClass()}>
                {words.see(there.length)}
              </Link>
            )
          }
        >
          {there.length ? words.already(found, there.length) : words.nothing}
        </Step>
      </div>
      <div className="flex flex-wrap items-center gap-x-2 text-muted">
        {words.or}
        <Button variant="quiet" size="sm" denied={denied} onClick={() => start("vm")}>
          {t.create.vm}
        </Button>
        <Button variant="quiet" size="sm" denied={denied} onClick={() => start("ctr")}>
          {t.create.ctr}
        </Button>
      </div>
    </section>
  );
}

function Step({
  icon,
  title,
  action,
  children,
}: {
  icon: ReactNode;
  title: string;
  action: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="flex min-w-0 flex-col items-start gap-2 rounded-lg border border-line bg-surface p-5">
      {icon}
      <h2 className="heading m-0 text-lg">{title}</h2>
      <p className="m-0 mb-2 text-muted">{children}</p>
      {action && <div className="mt-auto">{action}</div>}
    </div>
  );
}
