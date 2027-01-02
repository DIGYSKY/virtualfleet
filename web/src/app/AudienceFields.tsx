import type { Entrypoint } from "@/api/client";
import { CheckboxField, TextAreaField, TextField } from "@/components/Field";
import { useI18n } from "@/i18n/i18n";
import { isWeb } from "./entrypoints";
import type { Audience, checkAudience } from "./visits";

/** Whether the visitors are counted, and how they are told apart. */
export function AudienceFields({
  e,
  value,
  edit,
  wrong,
}: {
  e: Entrypoint;
  value: Audience;
  edit: (next: Partial<Audience>) => void;
  wrong: ReturnType<typeof checkAudience>;
}) {
  const { t } = useI18n();
  const words = t.visits.audience;
  return (
    <>
      <CheckboxField
        label={words.count}
        hint={isWeb(e) ? words.countHint : words.countHintPort}
        checked={value.visits}
        onCheckedChange={(visits) => edit({ visits })}
      />
      {value.visits && (
        <TextAreaField
          label={words.uncounted}
          hint={words.uncountedHint}
          error={wrong.uncounted}
          optional
          mono
          rows={2}
          placeholder="203.0.113.7"
          value={value.uncounted}
          onValueChange={(uncounted) => edit({ uncounted })}
        />
      )}
      {isWeb(e) && (
        <>
          <CheckboxField
            label={words.relay}
            hint={words.relayHint}
            checked={value.relay}
            onCheckedChange={(relay) => edit({ relay })}
          />
          {value.relay && (
            <div className="flex flex-col gap-3 pl-7">
              <CheckboxField
                label={words.cloudflare}
                checked={value.cloudflare}
                onCheckedChange={(cloudflare) => edit({ cloudflare })}
              />
              <TextAreaField
                label={words.others}
                hint={words.othersHint}
                error={wrong.relays}
                optional
                mono
                rows={2}
                placeholder="192.0.2.0/24"
                value={value.relays}
                onValueChange={(relays) => edit({ relays })}
              />
            </div>
          )}
          <CheckboxField
            label={words.limit}
            hint={words.limitHint}
            checked={value.limited}
            onCheckedChange={(limited) => edit({ limited })}
          />
          {value.limited && (
            <div className="pl-7">
              <TextField
                label={words.perMinute}
                hint={words.perMinuteHint}
                error={wrong.limit}
                inputMode="numeric"
                value={value.limit}
                onValueChange={(limit) => edit({ limit })}
              />
            </div>
          )}
        </>
      )}
    </>
  );
}
