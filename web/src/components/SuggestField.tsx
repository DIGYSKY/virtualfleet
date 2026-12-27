import { Autocomplete } from "@base-ui/react/autocomplete";
import clsx from "clsx";
import type { Ref } from "react";
import { AppLogo } from "./AppLogo";
import { type Common, control, Wrap } from "./Field";
import { Tag } from "./State";

export type Suggestion = { value: string; label: string; note?: string; tag?: string; logo?: string };

export type SuggestFieldProps = Common & {
  value: string;
  /** `picked` when the value comes from the list. */
  onValueChange: (value: string, picked: boolean) => void;
  open: boolean;
  onOpenChange: (open: boolean, picked: boolean) => void;
  items: readonly Suggestion[];
  /** Why the list is empty, or not up to date. */
  status?: string;
  inputRef?: Ref<HTMLInputElement>;
};

/** A free text with suggestions. The caller searches. */
export function SuggestField({
  value,
  onValueChange,
  open,
  onOpenChange,
  items,
  status,
  inputRef,
  ...common
}: SuggestFieldProps) {
  return (
    <Wrap {...common}>
      <Autocomplete.Root
        items={items}
        filter={null}
        itemToStringValue={(item: Suggestion) => item.value}
        value={value}
        onValueChange={(next, details) => {
          // Escape must not erase what was typed, but close the window around.
          if (details.reason === "escape-key") details.allowPropagation();
          else onValueChange(next, details.reason === "item-press");
        }}
        // An empty list would only get in the way of a screen reader.
        open={open && (items.length > 0 || !!status)}
        onOpenChange={(next, { reason }) => onOpenChange(next, reason === "item-press")}
        openOnInputClick
      >
        <Autocomplete.Input
          ref={inputRef}
          autoCapitalize="off"
          spellCheck={false}
          className={clsx(control, "font-mono text-sm")}
        />
        <Autocomplete.Portal>
          <Autocomplete.Positioner sideOffset={4} align="start" className="z-50 outline-none">
            <Autocomplete.Popup className="max-h-[min(var(--available-height),22rem)] w-(--anchor-width) overflow-y-auto rounded-md border border-line bg-surface py-1 text-ink shadow-popup outline-none">
              <Autocomplete.Status className="px-3 text-muted text-sm not-empty:py-2">
                {status}
              </Autocomplete.Status>
              {/* Without it, Escape on an empty list also closes the window around. */}
              <Autocomplete.Empty />
              <Autocomplete.List>
                {(item: Suggestion) => (
                  <Autocomplete.Item
                    key={item.value}
                    value={item}
                    className="flex cursor-default items-center gap-2.5 px-3 py-1.75 outline-none data-highlighted:bg-accent-soft"
                  >
                    {item.logo && <AppLogo file={item.logo} title={item.label} size="sm" />}
                    <span className="flex min-w-0 flex-col">
                      <span className="flex items-baseline gap-2">
                        <span className="min-w-0 break-all font-medium">{item.label}</span>
                        {item.tag && <Tag>{item.tag}</Tag>}
                      </span>
                      {item.note && <span className="line-clamp-1 text-muted text-sm">{item.note}</span>}
                    </span>
                  </Autocomplete.Item>
                )}
              </Autocomplete.List>
            </Autocomplete.Popup>
          </Autocomplete.Positioner>
        </Autocomplete.Portal>
      </Autocomplete.Root>
    </Wrap>
  );
}
