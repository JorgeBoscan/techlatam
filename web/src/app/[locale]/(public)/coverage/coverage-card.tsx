import { CARD_HEADING_CLASS } from "../content-page";

/** A list card from Country.dc.html ("Companies hiring the most"): `flex: 1 1 420px`, 18 px heading, rows below. */
export function CoverageCard({
  heading,
  children,
}: {
  readonly heading: string;
  readonly children: React.ReactNode;
}): React.ReactElement {
  return (
    <section className="box-border flex flex-[1_1_420px] flex-col gap-1.5 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6">
      <h2 className={CARD_HEADING_CLASS}>{heading}</h2>
      {children}
    </section>
  );
}

/** The row's shape in Country.dc.html: name left, muted count right, 14 px, a `line` divider. Built 44 px high (touch target), not the design's 41. */
export const ROW_CLASS = "flex min-h-11 w-full items-center justify-between gap-3";

/** A row with no link: board and company names are text, never links (C-006). */
export function CoverageRow({ name, count }: { readonly name: string; readonly count: string }): React.ReactElement {
  return (
    <li className="border-b border-border text-[14px]">
      <div className={ROW_CLASS}>
        <span>{name}</span>
        <span className="text-muted">{count}</span>
      </div>
    </li>
  );
}
