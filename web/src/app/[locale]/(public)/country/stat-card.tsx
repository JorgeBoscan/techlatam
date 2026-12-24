/**
 * One aggregate card (Country.dc.html): an uppercase 12 px accent eyebrow, a 34 px Space Grotesk number and a 13 px
 * note, `flex: 1 1 220px`. Sparse/zero data must still look complete (T045): callers pass a formatted value string,
 * never a dash, and `value` is omitted for the one case that has no number (below the salary threshold).
 */
export function StatCard({
  value,
  label,
  note,
}: {
  readonly value?: React.ReactNode;
  readonly label: string;
  readonly note: React.ReactNode;
}): React.ReactElement {
  return (
    <div className="box-border flex flex-[1_1_220px] flex-col gap-1.5 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6">
      <span className="text-[12px] font-bold tracking-[0.08em] text-accent-text uppercase">{label}</span>
      {value !== undefined && <span className="font-display text-[34px] font-bold text-text">{value}</span>}
      <p className="m-0 text-[13px] leading-[1.6] text-muted">{note}</p>
    </div>
  );
}
