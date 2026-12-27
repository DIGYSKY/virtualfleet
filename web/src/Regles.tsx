const colors = [
  ["canvas", "Fond de page"],
  ["surface", "Cartes, barres, champs"],
  ["hover", "Survol"],
  ["track", "Fond de jauge, étiquette"],
  ["line", "Filets décoratifs"],
  ["field", "Bord des champs et boutons"],
  ["ink", "Texte"],
  ["muted", "Texte secondaire"],
  ["accent", "Liens, sélection, focus"],
  ["accent-soft", "Fond de sélection"],
  ["action", "Bouton principal"],
  ["success", "En marche, réussi"],
  ["warning", "En transition, à surveiller"],
  ["warning-soft", "Fond d'alerte"],
  ["danger", "Panne, échec"],
  ["danger-soft", "Fond de panne"],
  ["gauge", "Jauge"],
  ["gauge-other", "Jauge, déjà utilisé"],
  ["gauge-warning", "Jauge presque pleine"],
] as const;

export function Swatches() {
  return (
    <div className="sb-unstyled grid grid-cols-[repeat(auto-fill,minmax(13rem,1fr))] gap-3 rounded-lg bg-canvas p-4 text-ink">
      {colors.map(([name, use]) => (
        <div key={name} className="flex items-center gap-3">
          <span
            className="size-10 flex-none rounded-md border border-field"
            style={{ background: `var(--${name})` }}
          />
          <span className="flex flex-col">
            <code className="font-mono text-xs">{name}</code>
            <span className="text-muted text-xs">{use}</span>
          </span>
        </div>
      ))}
    </div>
  );
}

export function TypeScale() {
  return (
    <div className="sb-unstyled flex flex-col gap-3 rounded-lg bg-canvas p-4 text-ink">
      <span className="heading text-4xl">71 %</span>
      <span className="heading text-2xl">Titre de page, 30</span>
      <span className="heading text-xl">Titre de fenêtre, 22</span>
      <span className="heading text-lg">Titre de section, 17</span>
      <span className="text-base">Texte courant, 15</span>
      <span className="text-muted text-sm">Texte secondaire, 14</span>
      <span className="text-muted text-xs">En-tête de tableau, 13</span>
      <code className="font-mono text-sm">web-replica-0</code>
    </div>
  );
}
