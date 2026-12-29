import { Monitor, Moon, Sun } from "lucide-react";
import { useI18n } from "@/i18n/i18n";
import { useTheme } from "@/lib/theme";
import { IconButton } from "./Button";
import { Menu } from "./Menu";
import { SegmentedControl } from "./SegmentedControl";

export function ThemeSwitch() {
  const { t } = useI18n();
  const { choice, choose } = useTheme();
  return (
    <SegmentedControl
      label={t.theme.label}
      value={choice}
      onValueChange={choose}
      segments={[
        { value: "light", label: t.theme.light, icon: <Sun aria-hidden size={17} /> },
        { value: "dark", label: t.theme.dark, icon: <Moon aria-hidden size={17} /> },
        { value: "system", label: t.theme.system, icon: <Monitor aria-hidden size={17} /> },
      ]}
    />
  );
}

/** The same choice behind one button, where there is little room. */
export function ThemeMenu() {
  const { t } = useI18n();
  const { choice, choose } = useTheme();
  const icons = { light: Sun, dark: Moon, system: Monitor };
  const Icon = icons[choice];
  return (
    <Menu
      trigger={
        <IconButton label={t.theme[choice]}>
          <Icon aria-hidden size={19} />
        </IconButton>
      }
      actions={(["light", "dark", "system"] as const).map((value) => {
        const Choice = icons[value];
        return {
          label: t.theme[value],
          icon: <Choice aria-hidden size={16} />,
          onSelect: () => choose(value),
        };
      })}
    />
  );
}
