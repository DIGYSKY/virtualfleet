import clsx from "clsx";
import { Link } from "@/lib/link";
import { usePhone } from "@/lib/phone";

export type Share = {
  id: string;
  name: string;
  /** In any unit: only the proportions count. */
  value: number;
  text: string;
  kind?: "own" | "external" | "system" | "free";
  href?: string;
};

const looks = {
  own: "bg-share text-on-action",
  external: "bg-share-external text-on-action",
  system: "bg-share-system text-on-action",
  free: "bg-track text-ink",
};

/** A whole and its parts, side by side, as wide as what they take. */
export function Shares({ label, items }: { label: string; items: readonly Share[] }) {
  const shown = items.filter((i) => i.value > 0);
  const phone = usePhone();
  if (phone) {
    const most = Math.max(...shown.map((i) => i.value));
    return (
      <ul aria-label={label} className="m-0 flex list-none flex-col p-0">
        {shown.map((i) => (
          <li key={i.id} className="relative flex min-h-11 flex-col justify-center gap-1">
            <span className="flex justify-between gap-3">
              {i.href ? (
                <Link
                  href={i.href}
                  className="min-w-0 truncate font-mono text-ink text-sm no-underline after:absolute after:inset-0"
                >
                  {i.name}
                </Link>
              ) : (
                <span className="min-w-0 truncate font-mono text-sm">{i.name}</span>
              )}
              <span className="flex-none font-semibold">{i.text}</span>
            </span>
            <span
              className={clsx("block h-1.5 rounded-sm", looks[i.kind ?? "own"])}
              style={{ width: `max(${(i.value / most) * 100}%, 2px)` }}
            />
          </li>
        ))}
      </ul>
    );
  }
  return (
    // biome-ignore lint/a11y/noNoninteractiveTabindex: a box that scrolls must be reachable by keyboard
    <section aria-label={label} tabIndex={0} className="overflow-x-auto">
      <ul className="m-0 flex min-w-170 list-none gap-0.75 p-0">
        {shown.map((i) => {
          const body = (
            // In a narrow part, the text runs from top to bottom.
            <span className="@container block h-full">
              <span className="flex h-full justify-between gap-1.5 text-xs leading-none [writing-mode:vertical-rl] @min-[4.5rem]:flex-col @min-[4.5rem]:leading-tight @min-[4.5rem]:[writing-mode:horizontal-tb]">
                <span className="min-h-0 @min-[4.5rem]:line-clamp-2 truncate @min-[4.5rem]:whitespace-normal @min-[4.5rem]:break-all font-mono">
                  {i.name}
                </span>
                <span className="flex-none whitespace-nowrap font-semibold @min-[4.5rem]:text-lg">
                  {i.text}
                </span>
              </span>
            </span>
          );
          const box = clsx("block h-32 rounded-sm px-1.75 py-3 no-underline", looks[i.kind ?? "own"]);
          return (
            <li
              key={i.id}
              title={`${i.name}, ${i.text}`}
              className="min-w-7 basis-0"
              style={{ flexGrow: i.value }}
            >
              {i.href ? (
                <Link
                  href={i.href}
                  className={clsx(
                    box,
                    "hover:underline focus-visible:-outline-offset-5 focus-visible:outline-on-action",
                  )}
                >
                  {body}
                </Link>
              ) : (
                <div className={box}>{body}</div>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
