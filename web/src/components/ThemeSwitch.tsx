import { Monitor, Moon, Sun } from "lucide-react";
import { useI18n } from "@/i18n/i18n";
import { useTheme } from "@/lib/theme";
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
