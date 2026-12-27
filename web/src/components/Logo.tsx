/** The VF monogram and the name of the edition. Its two colours belong to the brand, one pair for each theme. */
export function Logo({ size = 26, name = true }: { size?: number; name?: boolean }) {
  return (
    <span className="inline-flex items-center gap-2.5">
      <svg
        width={(size * 100) / 68}
        height={size}
        viewBox="0 16 100 68"
        role={name ? undefined : "img"}
        aria-hidden={name || undefined}
        aria-label={name ? undefined : "VirtualFleet Core"}
      >
        <path d="M0 16H20L35.84 57.68 25.84 84Z" fill="var(--ink)" />
        <path
          d="M31.44 84 57.28 16H100L93.54 33H69.82L66.02 43H85L78.92 59H59.94L50.44 84Z"
          fill="var(--brand)"
        />
      </svg>
      {name && (
        <span className="whitespace-nowrap font-bold text-[1.25rem] max-[359px]:text-base [font-stretch:112%]">
          VirtualFleet <span className="font-medium text-(--brand)">Core</span>
        </span>
      )}
    </span>
  );
}
