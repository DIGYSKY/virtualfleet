import { Autocomplete } from "@base-ui/react/autocomplete";
import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import { Search } from "lucide-react";
import { type ReactNode, useRef } from "react";
import { backdrop, popup } from "./Dialog";

export type PaletteItem = {
  id: string;
  label: string;
  note?: string;
  icon?: ReactNode;
  onSelect: () => void;
  /** It leads to another page, which then takes the keyboard. */
  leaves?: boolean;
  /** It changes what the window shows, which stays open. */
  stays?: boolean;
};
export type PaletteGroup = { label: string; items: PaletteItem[] };

export type PaletteProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  placeholder: string;
  value: string;
  onValueChange: (value: string) => void;
  /** The caller searches. */
  groups: readonly PaletteGroup[];
  /** What to know of the answers: that there is none, or that some may be missing. */
  status?: string;
  close: string;
};

/** One field above everything, and what answers it. The arrows and Enter are enough. */
export function Palette(props: PaletteProps) {
  const { open, onOpenChange, title, placeholder, value, onValueChange, groups, status, close } = props;
  const chosen = useRef<PaletteItem>(undefined);
  const select = (item: PaletteItem) => {
    if (item.stays) return item.onSelect();
    chosen.current = item;
    onOpenChange(false);
    if (item.leaves) item.onSelect();
  };
  return (
    <BaseDialog.Root
      open={open}
      onOpenChange={onOpenChange}
      onOpenChangeComplete={(now) => {
        const item = chosen.current;
        chosen.current = undefined;
        if (now || !item) return;
        const content = document.getElementById("content");
        // What the page shows may have the keyboard already.
        if (item.leaves) content?.contains(document.activeElement) || content?.focus();
        // A window that opens before this one is gone would lose the keyboard to it.
        else item.onSelect();
      }}
    >
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className={backdrop} />
        <BaseDialog.Viewport className="fixed inset-0 z-40 flex items-start justify-center p-2 sm:pt-[12dvh]">
          <BaseDialog.Popup
            finalFocus={() => !chosen.current?.leaves}
            className={`${popup} max-h-[60dvh] w-[min(40rem,100%)] bg-surface sm:max-h-[70dvh]`}
          >
            <BaseDialog.Title className="sr-only">{title}</BaseDialog.Title>
            <Autocomplete.Root
              inline
              open
              autoHighlight="always"
              filter={null}
              items={groups.map((g) => ({ value: g.label, items: g.items }))}
              itemToStringValue={(item: PaletteItem) => item.label}
              value={value}
              onValueChange={(next, details) => {
                if (details.reason === "escape-key") details.allowPropagation();
                else if (details.reason !== "item-press") onValueChange(next);
              }}
            >
              <div className="flex flex-none items-center gap-2 border-line border-b pr-2 pl-4">
                <Search aria-hidden size={18} className="flex-none text-muted" />
                <Autocomplete.Input
                  aria-label={title}
                  placeholder={placeholder}
                  autoCapitalize="off"
                  autoCorrect="off"
                  spellCheck={false}
                  enterKeyHint="go"
                  // 16 px at least: below, a phone zooms in.
                  className="min-h-13 min-w-0 flex-1 border-0 bg-transparent text-base text-ink outline-none placeholder:text-muted"
                />
                <BaseDialog.Close className="min-h-10 flex-none rounded-md px-2.5 text-muted text-sm hover:bg-hover hover:text-ink">
                  {close}
                </BaseDialog.Close>
              </div>
              <Autocomplete.Status className="flex-none px-4 text-muted not-empty:pt-4 not-empty:pb-1">
                {status}
              </Autocomplete.Status>
              <Autocomplete.List className="min-h-0 flex-1 overflow-y-auto not-empty:py-2 outline-none">
                {(group: { value: string; items: PaletteItem[] }) => (
                  <Autocomplete.Group key={group.value} items={group.items}>
                    <Autocomplete.GroupLabel className="px-4 pt-2 pb-1 text-muted text-sm">
                      {group.value}
                    </Autocomplete.GroupLabel>
                    <Autocomplete.Collection>
                      {(item: PaletteItem) => (
                        <Autocomplete.Item
                          key={item.id}
                          value={item}
                          onClick={() => select(item)}
                          className="flex min-h-10 cursor-default items-center gap-2.5 px-4 py-1.5 outline-none data-highlighted:bg-accent-soft"
                        >
                          <span className="flex w-4 flex-none justify-center">{item.icon}</span>
                          <span className="min-w-0 break-words font-medium">{item.label}</span>
                          {item.note && (
                            <span className="ml-auto max-w-[50%] flex-none truncate text-muted text-sm">
                              {item.note}
                            </span>
                          )}
                        </Autocomplete.Item>
                      )}
                    </Autocomplete.Collection>
                  </Autocomplete.Group>
                )}
              </Autocomplete.List>
            </Autocomplete.Root>
          </BaseDialog.Popup>
        </BaseDialog.Viewport>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}
