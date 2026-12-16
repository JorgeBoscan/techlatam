import type { ReactElement } from "react";
import { encode } from "uqr";

/**
 * A QR code as a plain React `<svg>`: one `<path>` of the dark modules, no `dangerouslySetInnerHTML`, no data URL, no
 * canvas, so the strict Content Security Policy needs no exception. Four modules of quiet zone (`border`). The tile
 * stays light and the modules dark in both themes (scanners need the contrast): `--color-on-accent` and
 * `--color-inverse` hold the same near-white and near-black in light and dark.
 */
export function QrCode({ text, label }: { readonly text: string; readonly label: string }): ReactElement {
  const { data, size } = encode(text, { ecc: "M", border: 4 });
  const modules = data.flatMap((row, y) =>
    row.flatMap((dark, x) => (dark ? [`M${String(x)} ${String(y)}h1v1h-1z`] : [])),
  );
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${String(size)} ${String(size)}`}
      shapeRendering="crispEdges"
      className="box-border block aspect-square w-[200px] max-w-full rounded-xl border border-border bg-on-accent text-inverse"
    >
      <path d={modules.join("")} fill="currentColor" />
    </svg>
  );
}
