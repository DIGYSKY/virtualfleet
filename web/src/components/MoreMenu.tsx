import { Ellipsis } from "lucide-react";
import { useI18n } from "@/i18n/i18n";
import { IconButton } from "./Button";
import { Menu, type MenuAction } from "./Menu";

/** What is not done every day, next to the buttons of a page. */
export function MoreMenu({ actions, disabled }: { actions: readonly MenuAction[]; disabled?: boolean }) {
  const { t } = useI18n();
  if (!actions.length) return null;
  return (
    <Menu
      actions={actions}
      trigger={
        <IconButton
          label={t.detail.otherActions}
          className="border border-field bg-surface"
          disabled={disabled}
        >
          <Ellipsis aria-hidden size={18} />
        </IconButton>
      }
    />
  );
}
