import { ContextMenu as BaseContextMenu } from "@base-ui/react/context-menu";
import { Menu as BaseMenu } from "@base-ui/react/menu";
import clsx from "clsx";
import type { ReactElement, ReactNode } from "react";

export type MenuAction = {
  label: string;
  onSelect: () => void;
  icon?: ReactNode;
  danger?: boolean;
  disabled?: boolean;
  /** Why the role does not allow it: the action stays visible, but does nothing. */
  denied?: string;
};

/** On a phone, a sheet at the bottom of the screen, under the thumb. */
const sheet =
  "max-sm:fixed! max-sm:inset-x-0! max-sm:top-auto! max-sm:bottom-0! max-sm:max-h-[80dvh] max-sm:transform-none! max-sm:overflow-y-auto";
const inSheet =
  "max-sm:rounded-b-none max-sm:rounded-t-xl max-sm:py-2.5 max-sm:pb-[max(0.625rem,env(safe-area-inset-bottom))]";
const popup = "min-w-44 rounded-md border border-line bg-surface py-1 text-ink shadow-popup outline-none";

// Menu and ContextMenu share the same items in Base UI.
function Items({ actions }: { actions: readonly MenuAction[] }) {
  return actions.map((a) => (
    <BaseMenu.Item
      key={a.label}
      disabled={a.disabled || !!a.denied}
      onClick={a.onSelect}
      className={clsx(
        "flex min-h-9 max-sm:min-h-12 max-sm:px-5 cursor-default items-center gap-2.5 px-3 outline-none data-disabled:opacity-50 data-highlighted:bg-accent-soft",
        a.danger && "text-danger",
      )}
    >
      {a.icon}
      {a.denied ? (
        <span className="flex max-w-60 flex-col py-1.5">
          {a.label}
          <span className="text-xs">{a.denied}</span>
        </span>
      ) : (
        a.label
      )}
    </BaseMenu.Item>
  ));
}

/** The trigger must have a name: « Actions pour web », not « Plus ». */
export function Menu({ trigger, actions }: { trigger: ReactElement; actions: readonly MenuAction[] }) {
  return (
    <BaseMenu.Root>
      <BaseMenu.Trigger render={trigger} />
      <BaseMenu.Portal>
        <BaseMenu.Backdrop className="fixed inset-0 z-40 bg-scrim sm:hidden" />
        <BaseMenu.Positioner sideOffset={4} align="end" className={clsx("z-50 outline-none", sheet)}>
          <BaseMenu.Popup className={clsx(popup, inSheet)}>
            <Items actions={actions} />
          </BaseMenu.Popup>
        </BaseMenu.Positioner>
      </BaseMenu.Portal>
    </BaseMenu.Root>
  );
}

export type MenuGroup = {
  label: string;
  items: readonly { id: string; label: string; hint: string; icon: ReactNode; onSelect: () => void }[];
};

/** Many choices, sorted and explained: two columns, or a sheet on a phone. */
export function WideMenu({ trigger, groups }: { trigger: ReactElement; groups: readonly MenuGroup[] }) {
  return (
    <BaseMenu.Root>
      <BaseMenu.Trigger render={trigger} />
      <BaseMenu.Portal>
        <BaseMenu.Backdrop className="fixed inset-0 z-40 bg-scrim sm:hidden" />
        <BaseMenu.Positioner sideOffset={6} align="end" className={clsx("z-50 outline-none", sheet)}>
          <BaseMenu.Popup
            className={clsx(
              popup,
              inSheet,
              "columns-1 gap-2 p-2.5 sm:max-h-(--available-height) sm:w-[min(39rem,calc(100vw-2rem))] sm:columns-2 sm:overflow-y-auto",
            )}
          >
            {groups.map((g) => (
              <BaseMenu.Group key={g.label} className="break-inside-avoid pb-1.5">
                <BaseMenu.GroupLabel className="px-2.5 pt-1.5 pb-1 font-semibold text-muted text-sm">
                  {g.label}
                </BaseMenu.GroupLabel>
                {g.items.map((i) => (
                  <BaseMenu.Item
                    key={i.id}
                    onClick={i.onSelect}
                    className="flex min-h-11 cursor-default items-center gap-3 rounded-md px-2.5 py-1 outline-none data-highlighted:bg-accent-soft"
                  >
                    {i.icon}
                    <span className="min-w-0">
                      <span className="block font-semibold">{i.label}</span>
                      <span className="block text-muted text-sm">{i.hint}</span>
                    </span>
                  </BaseMenu.Item>
                ))}
              </BaseMenu.Group>
            ))}
          </BaseMenu.Popup>
        </BaseMenu.Positioner>
      </BaseMenu.Portal>
    </BaseMenu.Root>
  );
}

/** Right click. Always a shortcut to a visible Menu, never the only way. */
export function ContextMenu({
  children,
  actions,
}: {
  children: ReactElement;
  actions: readonly MenuAction[];
}) {
  return (
    <BaseContextMenu.Root>
      <BaseContextMenu.Trigger render={children} />
      <BaseContextMenu.Portal>
        <BaseContextMenu.Positioner className="z-50 outline-none">
          <BaseContextMenu.Popup className={popup}>
            <Items actions={actions} />
          </BaseContextMenu.Popup>
        </BaseContextMenu.Positioner>
      </BaseContextMenu.Portal>
    </BaseContextMenu.Root>
  );
}
