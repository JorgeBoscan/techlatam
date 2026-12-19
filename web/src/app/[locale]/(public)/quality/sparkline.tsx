const WIDTH = 96;
const HEIGHT = 28;
const PAD = 3;

/**
 * The history of one metric as a line, drawn in `currentColor` (so it follows the theme and needs no color of its own).
 * `values` has one entry per release, null where a release has none; those points are skipped. The text alternative is
 * `label`, built by the caller, because a line carries no numbers a screen reader can read.
 */
export function Sparkline({
  values,
  label,
}: {
  readonly values: readonly (number | null)[];
  readonly label: string;
}): React.ReactElement {
  const frame = {
    role: "img",
    "aria-label": label,
    viewBox: `0 0 ${String(WIDTH)} ${String(HEIGHT)}`,
    width: WIDTH,
    height: HEIGHT,
    fill: "none",
    stroke: "currentColor",
    strokeWidth: "2",
    strokeLinecap: "round",
    strokeLinejoin: "round",
    className: "shrink-0 text-accent-text",
  } as const;
  const known = values.filter((v): v is number => v !== null);
  // No release has a value: the same frame with nothing in it (Math.min of nothing is Infinity).
  if (known.length === 0) return <svg {...frame} />;
  const min = Math.min(...known);
  const span = Math.max(...known) - min;
  const step = values.length > 1 ? (WIDTH - 2 * PAD) / (values.length - 1) : 0;
  // A flat history sits in the middle, not on an edge.
  const y = (v: number): number => (span === 0 ? HEIGHT / 2 : PAD + (1 - (v - min) / span) * (HEIGHT - 2 * PAD));
  const points = values.flatMap((v, i) =>
    v === null ? [] : [{ x: values.length > 1 ? PAD + i * step : WIDTH / 2, y: y(v) }],
  );
  // A run of equal values is one straight line, so its inner points add nothing: only the ends of a run stay (the page
  // is 38 near-identical points per metric otherwise). The drawing is the same.
  const kept = points.filter((p, i) => {
    const [before, after] = [points.at(i - 1), points.at(i + 1)];
    return i === 0 || after === undefined || p.y !== before?.y || p.y !== after.y;
  });
  const last = points.at(-1);
  return (
    <svg {...frame}>
      <polyline points={kept.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" ")} />
      {last === undefined ? null : <circle cx={last.x} cy={last.y} r="2.5" fill="currentColor" stroke="none" />}
    </svg>
  );
}
