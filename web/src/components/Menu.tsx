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

const popup = "min-w-44 rounded-md border border-line bg-surface py-1 text-ink shadow-popup outline-none";

// Menu and ContextMenu share the same items in Base UI.
function Items({ actions }: { actions: readonly MenuAction[] }) {
  return actions.map((a) => (
    <BaseMenu.Item
      key={a.label}
      disabled={a.disabled || !!a.denied}
      onClick={a.onSelect}
      className={clsx(
        "flex min-h-9 cursor-default items-center gap-2.5 px-3 outline-none data-disabled:opacity-50 data-highlighted:bg-accent-soft",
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
        <BaseMenu.Positioner sideOffset={4} align="end" className="z-50 outline-none">
          <BaseMenu.Popup className={popup}>
            <Items actions={actions} />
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
