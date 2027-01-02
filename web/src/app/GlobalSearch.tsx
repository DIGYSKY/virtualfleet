import { useRouter } from "@tanstack/react-router";
import { Activity, ChevronsDown, Search } from "lucide-react";
import { useEffect, useState } from "react";
import { Button } from "@/components/Button";
import { Palette, type PaletteGroup, type PaletteItem } from "@/components/Palette";
import { useI18n } from "@/i18n/i18n";
import { isMac } from "@/lib/usKeyboard";
import { useRights } from "./rights";
import { type Kind, search } from "./search";
import { type Entry, useEntries } from "./searchEntries";

const small = { "aria-hidden": true, size: 16 } as const;

/** The shortcut stays out of the way of a terminal, where it erases a line, and of another window. */
function isTaken(e: KeyboardEvent) {
  const inTerminal = !e.metaKey && e.target instanceof Element && !!e.target.closest(".xterm");
  return inTerminal || !!document.querySelector("[role=dialog],[role=alertdialog]");
}

/** Finds everything from anywhere: a button in the header, and Ctrl K or Cmd K. */
export function GlobalSearch() {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  // On a Mac, Ctrl K already erases the end of a line in every field.
  const mac = isMac();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const asked = e.key.toLowerCase() === "k" && (mac ? e.metaKey : e.ctrlKey) && !e.shiftKey && !e.altKey;
      if (!asked || e.defaultPrevented || isTaken(e)) return;
      e.preventDefault();
      setText("");
      setOpen(true);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mac]);
  const start = () => {
    setText("");
    setOpen(true);
  };
  return (
    <>
      <Button
        icon={<Search {...small} />}
        aria-keyshortcuts={mac ? "Meta+K" : "Control+K"}
        className="max-sm:px-2.5!"
        onClick={start}
      >
        <span className="max-lg:sr-only">{t.search.open}</span>
        <kbd aria-hidden className="font-sans font-normal text-muted text-sm max-lg:hidden">
          {mac ? "⌘ K" : "Ctrl K"}
        </kbd>
      </Button>
      <Results open={open} onOpenChange={setOpen} text={text} onTextChange={setText} />
    </>
  );
}

type ResultsProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  text: string;
  onTextChange: (text: string) => void;
};

function Results({ open, onOpenChange, text, onTextChange }: ResultsProps) {
  const { t } = useI18n();
  const router = useRouter();
  const { can } = useRights();
  const { entries, loading, failed } = useEntries(open);
  // The kind that is shown in full, for this text only.
  const [whole, setWhole] = useState<{ kind: Kind; text: string }>();
  const wanted = text.trim();
  const finished = ({ finish, ...e }: Entry): PaletteItem => ({ ...e, ...finish?.(wanted) });

  const groups: PaletteGroup[] = [];
  if (wanted) {
    for (const { kind, items, more } of search(
      entries,
      wanted,
      whole?.text === wanted ? whole.kind : undefined,
    )) {
      groups.push({
        label: t.search.kinds[kind],
        items: [
          ...items.map(finished),
          ...(more
            ? [
                {
                  id: `more ${kind}`,
                  label: t.search.more(more),
                  icon: <ChevronsDown {...small} />,
                  stays: true,
                  onSelect: () => setWhole({ kind, text: wanted }),
                },
              ]
            : []),
        ],
      });
    }
  } else {
    for (const kind of ["actions", "pages"] as const) {
      const items = entries.filter((e) => e.kind === kind && e.first);
      if (items.length) groups.push({ label: t.search.kinds[kind], items });
    }
  }
  const nothing = !!wanted && !groups.length;
  if (wanted && open) {
    // What is past can be long: its page searches it, and the server for the audit.
    const past = (id: string, label: string, href: string): PaletteItem => ({
      id,
      label,
      icon: <Activity {...small} />,
      leaves: true,
      onSelect: () => router.history.push(href),
    });
    const q = encodeURIComponent(wanted);
    groups.push({
      label: t.search.elsewhere,
      items: [
        past("past activity", t.search.activity(wanted), `/activity?q=${q}`),
        ...(can("admin") ? [past("past audit", t.search.audit(wanted), `/activity?view=audit&q=${q}`)] : []),
      ],
    });
  }
  const status = [
    nothing && !loading && t.search.empty,
    !!wanted && loading && t.search.loading,
    !!wanted && failed && t.search.partial,
  ];
  return (
    <Palette
      open={open}
      onOpenChange={onOpenChange}
      title={t.search.title}
      placeholder={t.search.placeholder}
      value={text}
      onValueChange={onTextChange}
      groups={groups}
      status={status.filter(Boolean).join(" ")}
      close={t.close}
    />
  );
}
