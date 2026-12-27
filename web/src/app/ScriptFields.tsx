import type { Project } from "@/api/client";
import { SelectField, TextAreaField, TextField } from "@/components/Field";
import { Notice } from "@/components/Notice";
import { useI18n } from "@/i18n/i18n";
import { formatNumber, formatSize } from "@/lib/format";
import { stops } from "./draft";
import { ImageField } from "./ImageField";
import { useNetworks, withValue } from "./InstanceForm";
import { asksOf, type Build, type BuildDraft, type Outline, scriptIn, type VmDraft } from "./projects";

/** The script that sets up the VMs of an app, and what they have. */
export function ScriptFields({
  value,
  edit,
  wrong,
  advanced,
  outline,
  home,
}: {
  value: Build;
  edit: (change: Partial<BuildDraft>) => void;
  wrong: Record<string, string>;
  advanced: boolean;
  outline?: Outline;
  /** The VM of the project: the ones of the script are inside it. */
  home?: Project["vm"];
}) {
  const { t, locale } = useI18n();
  const networks = useNetworks("vm", false);
  const files = [...new Set([value.script, ...(outline?.scripts.map((s) => s.file) ?? [])])].filter(Boolean);
  const script = scriptIn(outline, value.script);
  const asks = script && asksOf(script, t, locale);
  const { vm } = value;
  const set = (change: Partial<VmDraft>) => edit({ vm: { ...vm, ...change } });
  const file = {
    label: t.script.file,
    hint: t.script.fileHint,
    error: wrong.script,
    value: value.script,
    onValueChange: (next: string) => edit({ kind: "script", script: next.trim(), port: undefined }),
  };
  const size = (n: number) => formatSize(n, locale);
  const choice = (
    key: "vcpu" | "memory" | "disk" | "data",
    values: readonly number[],
    show: (n: number) => string,
  ) => ({
    label: t.script[key],
    options: withValue(
      [
        { value: "", label: script?.[key] ? t.script.asBut(show(script[key])) : t.script.asked },
        ...values.map((n) => ({ value: String(n), label: show(n) })),
      ],
      vm[key],
      (text) => show(Number(text)),
    ),
    value: vm[key],
    onValueChange: (next: string) => set({ [key]: next }),
  });
  return (
    <>
      {outline?.scripts.length ? (
        <SelectField {...file} options={files.map((name) => ({ value: name, label: name }))} />
      ) : (
        <TextField {...file} mono autoComplete="off" autoCapitalize="off" spellCheck={false} />
      )}
      {home && !home.runs_vms && (
        <Notice tone="warning" title={t.projects.noNesting(home.name)}>
          {t.projects.noNestingHint}
        </Notice>
      )}
      {script?.problem && (
        <Notice tone="warning" title={t.script.problem}>
          <span className="break-words">{script.problem}</span>
        </Notice>
      )}
      {script && !script.problem && (
        <p className="m-0 text-sm">{asks ? t.script.asks(asks) : t.script.asksNothing}</p>
      )}
      {(vm.data || script?.data) && <p className="m-0 text-muted text-sm">{t.script.pause}</p>}
      {advanced && (
        <>
          <div>
            <div className="font-medium">{t.script.machine}</div>
            <p className="m-0 text-muted text-sm">{t.script.machineHint}</p>
          </div>
          <ImageField
            type="vm"
            value={vm.image}
            hint={t.script.imageHint(script?.image || "debian-13")}
            error={wrong["vm.image"]}
            onValueChange={(image) => set({ image: image.trim() })}
          />
          <SelectField {...choice("vcpu", stops.vm.vcpu, (n) => t.create.cores(formatNumber(n, locale)))} />
          <SelectField {...choice("memory", stops.vm.memory, size)} />
          <SelectField {...choice("disk", stops.disk, size)} hint={t.script.diskHint} />
          <SelectField {...choice("data", stops.disk, size)} hint={t.script.dataHint} />
          {!home && (
            <SelectField
              label={t.create.networkName}
              options={withValue(networks, vm.network)}
              value={vm.network}
              onValueChange={(network) => set({ network })}
            />
          )}
          <TextAreaField
            label={t.create.keys}
            hint={t.create.keysHint}
            optional
            error={wrong["vm.keys"]}
            mono
            rows={3}
            value={vm.keys}
            onValueChange={(keys) => set({ keys })}
          />
        </>
      )}
    </>
  );
}
