/**
 * One aggregate card: a big value, a label and a note. Sparse/zero data
 * must still look complete (T045) — callers pass a formatted value
 * string, never a dash. `value` is optional for the one legitimate case
 * that has no number at all (below the salary threshold): omitting the
 * line entirely reads as complete, where a dash would read as a number
 * that failed to load (exactly what T045's edge case forbids).
 */
export function StatCard({
  value,
  label,
  note,
}: {
  readonly value?: string;
  readonly label: string;
  readonly note: string;
}): React.ReactElement {
  return (
    <div className="flex flex-col gap-1.5 rounded-[12px] border border-border bg-surface p-4.5">
      <span className="text-[13px] font-medium text-muted">{label}</span>
      {value !== undefined && (
        <span className="font-display text-[28px] font-bold tracking-tight text-text">{value}</span>
      )}
      <span className="text-[13px] text-muted">{note}</span>
    </div>
  );
}
