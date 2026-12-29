import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { InstanceDetail } from "@/api/client";
import { networksQuery, nodeQuery } from "@/api/queries";
import { addressesOf } from "@/app/instances";
import { Card } from "@/components/Card";
import { CodeBlock } from "@/components/CodeBlock";
import { TextField } from "@/components/Field";
import { useI18n } from "@/i18n/i18n";
import { quote } from "@/lib/commandLine";
import { keep, kept } from "@/lib/kept";

const local = ["localhost", "127.0.0.1", "[::1]"];

/** The commands that give access to an instance, to copy. */
export function ConnectCommands({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  const { data: networks } = useQuery(networksQuery);
  const console = i.ownership === "managed" && `vfctl console ${i.name}`;
  if (i.type === "ctr") {
    return (
      <div className="flex flex-col gap-3">
        {console && <CodeBlock label={t.connect.shell} code={console} />}
        {!i.parent && <CodeBlock label={t.connect.docker} code={`docker exec -it ${quote(i.name)} sh`} />}
      </div>
    );
  }
  const addresses = addressesOf(i);
  const address = addresses.find((a) => a.includes(".")) ?? addresses[0];
  // The VM itself may have given it: it must not change the command.
  const target = quote(i.user ? `${i.user}@${address}` : `${address}`);
  const network = i.networks?.[0]?.name;
  // A bridge puts the VM on the local network, where every computer reaches it.
  const bridge =
    !i.parent &&
    networks?.items.find((n) => n.engine === "libvirt" && n.name === network && n.kind === "bridge");
  // Directly on a network card, the node itself does not reach it.
  const apart = bridge && !networks?.cards.find((c) => c.name === bridge.interface)?.bridge;
  return (
    <div className="flex flex-col gap-3">
      {address ? (
        <>
          <CodeBlock
            label={
              i.parent ? t.inside.openedFrom(i.parent) : bridge ? t.connect.fromNetwork : t.connect.fromNode
            }
            code={`ssh ${target}`}
          />
          {!i.user && <p className="m-0 text-muted text-sm">{t.connect.noAccount(address)}</p>}
          {/* Two jumps, one of them to a VM whose account is not known here: from its parent, one is enough. */}
          {apart && <p className="m-0 text-muted text-sm">{t.connect.apart}</p>}
          {!i.parent && !apart && <FromAfar target={target} />}
        </>
      ) : (
        <p className="m-0 text-muted">{t.connect.noAddress}</p>
      )}
      {(console || !i.parent) && (
        <CodeBlock
          label={t.connect.serial}
          code={console || `virsh -c qemu:///system console ${quote(i.name)}`}
        />
      )}
    </div>
  );
}

const wayOf = (typed: string) => typed.trim().replace(/^ssh\s+/, "");
const isWay = (way: string) => way.split(",").every((step) => /^[^\s,-][^\s,]*$/.test(step));

/**
 * How this computer reaches the node. The address of this page tells it, unless a
 * tunnel hides it: only the person knows then. It differs from one computer to
 * the next, so the browser keeps it, for each node.
 */
function useWay(node: string | undefined) {
  const [typed, setTyped] = useState<string>();
  const key = `ssh.${node}`;
  const found = local.includes(location.hostname) ? "" : location.hostname;
  const choose = (next: string) => {
    setTyped(next);
    const way = wayOf(next);
    if (!way) keep(key, null);
    else if (isWay(way)) keep(key, way);
  };
  return [typed ?? kept(key) ?? found, choose] as const;
}

/** The command that goes through the node. */
function FromAfar({ target }: { target: string }) {
  const { t } = useI18n();
  const { data: node } = useQuery(nodeQuery);
  const [typed, choose] = useWay(node?.name);
  if (!node) return null;
  const way = wayOf(typed);
  const wrong = !!way && !isWay(way);
  return (
    <>
      <TextField
        label={t.connect.node}
        hint={t.connect.nodeHint}
        error={wrong ? t.connect.badNode : undefined}
        placeholder={t.connect.nodeExample(node.address || node.name)}
        mono
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        value={typed}
        onValueChange={choose}
      />
      {way && !wrong && <CodeBlock label={t.connect.fromAfar} code={`ssh -J ${quote(way)} ${target}`} />}
      {!way && <p className="m-0 text-muted text-sm">{t.connect.tunnel}</p>}
      {way && !wrong && !way.includes("@") && <p className="m-0 text-muted text-sm">{t.connect.jump}</p>}
    </>
  );
}

export function ConnectCard({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  return (
    <Card title={t.connect.title}>
      <ConnectCommands i={i} />
    </Card>
  );
}
