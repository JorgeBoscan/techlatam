// v1-73 / v1-75: at 640 px and below a table is a list of cards (the Applications phone card: 1 px line, radius 12,
// surface, padding 12/14, 8 px between cards; first cell 15 px ink title, the rest 13 px muted under a 12 px label).
// These are the phone-only (`max-[640px]:`) classes; each renderer (legal tables, the Sources table) composes them with
// its own `min-[641px]:` desktop classes, so the table at 641 px and up is unchanged. Unprefixed classes never go here:
// they would also apply at 1440 px, where the two tables differ (cell alignment, text size). `display` changes drop
// the implicit table roles in some browsers, so every element carries its role explicitly. The label is CSS alt text
// (`attr(data-label) / ""`), so it is drawn but not read a second time after the column header names the cell.
// A title that contains an inline `strong` is normal weight, so the bold run stands out against it (v1-75).

/** `table`: stops being a table box, so its rows can be cards. */
export const PHONE_TABLE_CLASS = "max-[640px]:block";

/** `thead`: visually hidden, never `display:none`, which would remove the column headers from the accessibility tree. */
export const PHONE_THEAD_CLASS = "max-[640px]:sr-only";

/** `tbody`: the list of cards. */
export const PHONE_TBODY_CLASS = "max-[640px]:flex max-[640px]:flex-col max-[640px]:gap-2";

/** `tr`: one card. */
export const PHONE_ROW_CLASS =
  "max-[640px]:flex max-[640px]:flex-col max-[640px]:gap-1 max-[640px]:rounded-[12px] max-[640px]:border max-[640px]:border-border max-[640px]:bg-surface max-[640px]:px-[14px] max-[640px]:py-3";

/** The first cell of a row: the card's title. */
export const PHONE_TITLE_CELL_CLASS =
  "max-[640px]:block max-[640px]:min-w-0 max-[640px]:text-[15px] max-[640px]:font-semibold max-[640px]:break-words max-[640px]:text-text max-[640px]:[&:has(strong)]:font-normal";

/** Every other cell: a 13 px muted value under its 12 px label (`data-label` = the column header's text). */
export const PHONE_BODY_CELL_CLASS =
  'max-[640px]:block max-[640px]:min-w-0 max-[640px]:text-[13px] max-[640px]:break-words max-[640px]:text-muted max-[640px]:before:block max-[640px]:before:text-[12px] max-[640px]:before:font-medium max-[640px]:before:text-muted max-[640px]:before:content-[attr(data-label)_/_""]';
