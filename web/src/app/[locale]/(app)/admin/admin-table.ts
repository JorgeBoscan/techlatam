import { JOB_SOURCES } from "../../(public)/sources/sources-data";

/** The admin tables' chip and cells (the Overview's ingestion table); shared by the Sources views and the failure dialog. */
export const CHIP = "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[12px]";
export const TH = "border-b border-border px-3 py-2";
export const TD = "border-b border-border px-3 py-2.5 text-[14px]";

/**
 * The source id is a data key (`greenhouse`, `getonbrd`); the design shows its public name, taken from the Sources page's
 * list. An id that list does not know keeps the id, capitalised.
 */
export function sourceName(source: string): string {
  const known = JOB_SOURCES.find((s) => s.key === source);
  return known?.name ?? source.charAt(0).toUpperCase() + source.slice(1);
}
