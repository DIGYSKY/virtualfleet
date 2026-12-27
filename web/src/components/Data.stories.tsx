import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, userEvent, within } from "storybook/test";
import { Button } from "./Button";
import { Card, Facts } from "./Card";
import { Chart } from "./Chart";
import { CodeBlock } from "./CodeBlock";
import { Meter, MiniMeter } from "./Meter";
import { Shares } from "./Shares";
import { type InstanceState, StateBadge, Tag } from "./State";
import { type Column, Table } from "./Table";

const meta = { title: "Données/Présentation" } satisfies Meta;
export default meta;
type Story = StoryObj;

type Row = { name: string; state: InstanceState; type: string; memory: number; external?: boolean };
const rows: Row[] = [
  { name: "domotique", state: "running", type: "VM", memory: 4 },
  { name: "sauvegarde", state: "failed", type: "Conteneur", memory: 0 },
  { name: "essai-ubuntu", state: "creating", type: "VM", memory: 2 },
  { name: "media", state: "running", type: "Conteneur", memory: 2.1, external: true },
];
const columns: Column<Row>[] = [
  {
    id: "name",
    header: "Nom",
    width: "30%",
    sortBy: (r) => r.name,
    cell: (r) => (
      <a href="#fiche" className="font-medium font-mono text-ink text-sm no-underline hover:underline">
        {r.name}
      </a>
    ),
  },
  {
    id: "state",
    header: "État",
    cell: (r) => (
      <span className="flex items-center gap-2">
        <StateBadge state={r.state} />
        {r.external && <Tag>Externe</Tag>}
      </span>
    ),
  },
  { id: "type", header: "Type", cell: (r) => r.type },
  {
    id: "memory",
    header: "Mémoire",
    align: "end",
    sortBy: (r) => r.memory,
    cell: (r) => (r.memory ? `${r.memory.toLocaleString("fr-FR")} Go` : "–"),
  },
  {
    id: "action",
    header: "Action",
    align: "end",
    cell: (r) => (
      <Button size="sm" disabled={r.external}>
        {r.external ? "Lecture seule" : r.state === "running" ? "Arrêter" : "Démarrer"}
      </Button>
    ),
  },
];

export const Tableau: Story = {
  render: function Render() {
    const [keys, setKeys] = useState<Set<string>>(new Set());
    return (
      <Card title="maison" note="4,5 Go sur 6 Go" flush>
        <Table
          label="Instances du groupe maison"
          columns={columns}
          rows={rows}
          rowKey={(r) => r.name}
          selectable={(r) => !r.external}
          selection={{ keys, onChange: setKeys }}
        />
      </Card>
    );
  },
  play: async ({ canvas }) => {
    await userEvent.click(canvas.getByRole("button", { name: "Mémoire" }));
    await userEvent.click(canvas.getByRole("button", { name: "Mémoire" }));
    const first = canvas.getAllByRole("row")[1] as HTMLElement;
    await expect(within(first).getByRole("rowheader")).toHaveTextContent("domotique");
    await expect(canvas.getByRole("columnheader", { name: "Mémoire" })).toHaveAttribute(
      "aria-sort",
      "descending",
    );

    await userEvent.click(canvas.getByRole("checkbox", { name: "Tout sélectionner" }));
    await expect(canvas.getByRole("checkbox", { name: "Sélectionner domotique" })).toBeChecked();
    await expect(canvas.getByRole("checkbox", { name: "Sélectionner media" })).not.toBeChecked();
  },
};

export const Jauges: Story = {
  render: () => (
    <Card title="Stockage" className="max-w-120">
      <div className="flex flex-col gap-4">
        <Meter label="nvme" mono value={61} text="61 %, 305 Go sur 500 Go" />
        <Meter label="donnees" mono value={87} tone="warning" text="87 %, 3,5 To sur 4 To" />
        <Meter label="Mémoire après la création" value={58} added={13} text="71 %, 11,3 Go sur 16 Go" />
      </div>
    </Card>
  ),
};

const wave = (top: number, slow: number) =>
  Array.from({ length: 96 }, (_, i) =>
    i > 30 && i < 36 ? null : top * (0.55 + 0.3 * Math.sin(i / slow) + 0.1 * Math.sin(i / 2)),
  );
const percent = (v: number) => `${Math.round(v)} %`;
const cpu = wave(60, 9);

export const Courbes: Story = {
  render: () => (
    <div className="flex max-w-200 flex-col gap-5">
      <Card title="Mémoire" note="La zone claire monte jusqu'aux pointes">
        <Chart
          label="Mémoire sur 24 h"
          from="2026-12-22T00:00:00Z"
          step={900}
          lines={[{ name: "Mémoire", mean: cpu, peak: cpu.map((v) => v && v * 1.15) }]}
          format={percent}
          limit={{ value: 80, label: "Limite 80 %" }}
          mark={{ at: "2026-12-22T18:00:00Z", label: "18:00, arrêt" }}
        />
      </Card>
      <Card title="Réseau">
        <Chart
          label="Réseau sur 24 h"
          from="2026-12-22T00:00:00Z"
          step={900}
          lines={[
            { name: "Reçu", mean: wave(36, 9) },
            { name: "Envoyé", mean: wave(14, 14) },
          ]}
          format={(v) => `${Math.round(v)} Mbit/s`}
        />
      </Card>
      <Card title="Processeur" flush>
        <Chart
          compact
          label="Processeur sur 24 h"
          from="2026-12-22T00:00:00Z"
          step={900}
          lines={[{ name: "Processeur", mean: cpu }]}
          max={100}
          format={percent}
        />
      </Card>
    </div>
  ),
  play: async ({ canvas }) => {
    const chart = canvas.getByRole("slider", { name: "Processeur sur 24 h" });
    chart.focus();
    await userEvent.keyboard("{ArrowLeft}");
    await expect(chart).toHaveAttribute("aria-valuetext", expect.stringMatching(/ %$/));
  },
};

export const Parts: Story = {
  render: () => (
    <Card title="Qui occupe la machine" note="Mémoire, sur 16 Go au total">
      <Shares
        label="Qui occupe la machine"
        items={[
          { id: "1", name: "domotique", value: 4, text: "4 Go", href: "#domotique" },
          { id: "2", name: "media, externe", value: 2.1, text: "2,1 Go", kind: "external", href: "#media" },
          { id: "3", name: "base-postgres", value: 1.6, text: "1,6 Go", href: "#base" },
          { id: "4", name: "6 autres", value: 0.4, text: "0,4 Go" },
          { id: "5", name: "système", value: 1.1, text: "1,1 Go", kind: "system" },
          { id: "6", name: "libre", value: 6.8, text: "6,8 Go", kind: "free" },
        ]}
      />
      <div className="mt-4 w-36">
        <MiniMeter label="Processeur de domotique" value={35} text="35 %" />
      </div>
    </Card>
  ),
};

export const Reglages: Story = {
  name: "Fiche de réglages",
  render: () => (
    <Card title="Réglages" className="max-w-120" actions={<Button size="sm">Modifier</Button>}>
      <Facts
        items={[
          { label: "Mémoire", value: "512 Mo au plus" },
          { label: "Processeur", value: "1 cœur au plus" },
          { label: "Réseau", value: "default, aucun port publié" },
        ]}
      />
    </Card>
  ),
};

export const Commande: Story = {
  render: () => (
    <div className="max-w-120">
      <CodeBlock
        label="La même chose en ligne de commande"
        code="vfctl add vm essai-web image=debian-13 vcpu=2 mem=2G disk=20G"
      />
    </div>
  ),
};
