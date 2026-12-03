/** A labelled list of counts ("By work mode", "By role family"). Renders an `empty` message instead of a blank card when `rows` has nothing (T045: sparse data must look complete, not broken). */
export function BreakdownCard({
  heading,
  rows,
  empty,
}: {
  readonly heading: string;
  readonly rows: readonly { readonly label: string; readonly value: string }[];
  readonly empty: string;
}): React.ReactElement {
  return (
    <div className="flex flex-col gap-3 rounded-[12px] border border-border bg-surface p-4.5">
      <h2 className="text-base font-semibold text-text">{heading}</h2>
      {rows.length === 0 ? (
        <p className="text-sm text-muted">{empty}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {rows.map((row) => (
            <li key={row.label} className="flex items-center justify-between gap-3 text-sm text-text">
              <span>{row.label}</span>
              <span className="font-semibold">{row.value}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
