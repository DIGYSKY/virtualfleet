import { useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import type { InstanceDetail } from "@/api/client";
import { instancesQuery, nodeQuery } from "@/api/queries";
import { useCreate } from "@/app/actions";
import { childrenOf, instanceHref, instanceKey, shortName } from "@/app/instances";
import { useRights } from "@/app/rights";
import { Button, buttonClass } from "@/components/Button";
import { Card, Facts } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { Notice } from "@/components/Notice";
import { StateBadge, Tag } from "@/components/State";
import { useI18n } from "@/i18n/i18n";
import { Link } from "@/lib/link";

const looks = { ready: "running", off: "stopped", failed: "failed" } as const;

/** What an instance runs, and whether VirtualFleet can reach it. */
export function InsideCard({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  const create = useCreate();
  const { can, denied } = useRights();
  const { data } = useQuery(instancesQuery);
  const engines = i.engines ?? [];
  const children = childrenOf(i, data?.items);
  const silent = engines.some((e) => e.state === "failed") && i.state === "running";
  return (
    <Card title={t.inside.title}>
      <Facts
        items={engines.map((e) => ({
          label: t.inside.engine[e.engine],
          value: (
            <div className="flex flex-wrap items-baseline gap-x-2">
              <StateBadge state={looks[e.state]}>{t.inside.state[e.state]}</StateBadge>
              {e.error && <div className="basis-full break-words text-muted text-sm">{e.error}</div>}
            </div>
          ),
        }))}
      />
      {silent &&
        (i.type === "ctr" ? (
          <p className="m-0 py-2 text-muted text-sm">{t.inside.dockerStarts}</p>
        ) : (
          can("admin") && (
            <div className="py-2">
              <Setup i={i} />
            </div>
          )
        ))}
      {children.length > 0 ? (
        <ul className="m-0 list-none border-line border-t p-0">
          {children.map((c) => (
            <li
              key={instanceKey(c)}
              className="flex flex-wrap items-center gap-x-3 gap-y-1 border-line border-b py-2.25"
            >
              <Link
                href={instanceHref(c)}
                className="min-w-0 flex-1 basis-40 break-all font-medium font-mono text-ink text-sm underline-offset-3 hover:underline"
              >
                {shortName(c)}
              </Link>
              <span className="text-muted">{t.type[c.type]}</span>
              {c.ownership !== "managed" && (
                <Tag>{c.ownership === "orphan" ? t.instances.orphanTag : t.instances.externalTag}</Tag>
              )}
              <StateBadge state={c.state} health={c.health} />
            </li>
          ))}
        </ul>
      ) : (
        !silent && i.state === "running" && <p className="m-0 py-2 text-muted">{t.inside.empty}</p>
      )}
      <div className="flex flex-wrap gap-2 pt-3 pb-1">
        {engines.map((e) => (
          <Button
            key={e.type}
            icon={<Plus aria-hidden size={16} />}
            denied={denied("admin") ?? (i.state === "running" ? undefined : t.inside.parentOff(i.name))}
            onClick={() => create(e.type, i)}
          >
            {t.inside.create[e.type]}
          </Button>
        ))}
      </div>
    </Card>
  );
}

/** What a VM that existed before needs, once. */
function Setup({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  const node = useQuery(nodeQuery);
  const address = i.addresses?.find((a) => a.includes(".")) ?? i.addresses?.[0];
  if (node.isPending) return null;
  return (
    <Notice
      tone="warning"
      title={t.inside.setupTitle}
      actions={
        <a
          href={`/api/v1/instances/${encodeURIComponent(i.name)}/setup`}
          download={`${i.name}-setup.sh`}
          className={buttonClass()}
        >
          {t.inside.download}
        </a>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="m-0">{t.inside.setupHint}</p>
        <CodeBlock
          label={t.inside.setupCommand}
          code={`vfctl setup-script ${i.name} | ssh ${i.user || "USER"}@${address ?? "ADDRESS"} sudo sh`}
        />
      </div>
    </Notice>
  );
}
