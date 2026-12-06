import { CARD_CLASS, CARD_HEADING_CLASS } from "./content-page";

/** "No numbers yet": the card a public page shows instead of figures it does not have (Coverage, countries). */
export function NoNumbersCard({
  heading,
  body,
}: {
  readonly heading: string;
  readonly body: string;
}): React.ReactElement {
  return (
    <div className={`${CARD_CLASS} gap-2`}>
      <h2 className={CARD_HEADING_CLASS}>{heading}</h2>
      <p className="m-0 text-[14px] leading-[1.6] text-muted">{body}</p>
    </div>
  );
}
