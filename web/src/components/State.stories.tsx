import type { Meta, StoryObj } from "@storybook/react-vite";
import { type InstanceState, StateBadge, Tag } from "./State";

const meta = { title: "Données/État" } satisfies Meta;
export default meta;
type Story = StoryObj;

const states: InstanceState[] = [
  "running",
  "creating",
  "restarting",
  "stopping",
  "paused",
  "stopped",
  "failed",
  "absent",
  "unknown",
];

/** Chaque état a sa forme : il se reconnaît sans la couleur. */
export const Etats: Story = {
  name: "États",
  render: () => (
    <ul className="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(9rem,1fr))] gap-3 p-0">
      {states.map((s) => (
        <li key={s}>
          <StateBadge state={s} />
        </li>
      ))}
      <li>
        <StateBadge state="running" health="unhealthy" />
      </li>
    </ul>
  ),
};

/** Ce qui marche encore, mais demande un geste. Le texte dit lequel. */
export const Attention: Story = {
  render: () => <StateBadge state="attention">Certificat non renouvelé</StateBadge>,
};

export const Etiquettes: Story = {
  name: "Étiquettes",
  render: () => (
    <div className="flex flex-wrap gap-2">
      <Tag>Externe</Tag>
      <Tag tone="info">Version 13.2</Tag>
      <Tag tone="warning">Dérive</Tag>
      <Tag tone="danger">Expiré</Tag>
    </div>
  ),
};
