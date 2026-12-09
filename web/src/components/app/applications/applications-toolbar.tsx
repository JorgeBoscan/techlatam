"use client";

import type { ChangeEvent, ReactElement } from "react";

import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

import type { ApplicationsPageState } from "./types";

const SCOPE_NOTE_ID = "applications-search-scope";

/**
 * T084's two controls in the design's row (Applications.dc.html): the search field (`flex: 1 1 260px`, 46 px high,
 * labelled "Search by company or title", no placeholder) and the "Show closed" checkbox (18 px, `accent`), then the
 * design's third item, "+ Add a job from anywhere" (F18): a link to `/add-job?from=applications`, the shared page
 * button (radius 8, 9/14 padding, 14 px 600; 44 px high rather than the drawn 40, the touch-target rule).
 *
 * The search field's description states its scope (T084 step 2: "if the applications list is paginated, say so in
 * the UI"): `useApplications` fetches at the contract's own page-size ceiling, so a user with more applications than
 * that would otherwise see a search that silently misses the overflow. No render shows it; it is a line under the row,
 * wired to the field with `aria-describedby`.
 *
 * The checkbox sits in a `<label>` 44 px tall, the design's 36 px row made as large as fits; the touch sweep
 * measures the label as the target (`e2e/helpers/touch.ts`).
 */
export function ApplicationsToolbar({
  locale,
  state,
  onQueryChange,
  onShowClosedChange,
}: {
  readonly locale: Locale;
  readonly state: ApplicationsPageState;
  readonly onQueryChange: (q: string) => void;
  readonly onShowClosedChange: (showClosed: boolean) => void;
}): ReactElement {
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex flex-wrap items-end gap-3">
        <Field label={t(locale, "applications", "toolbar.searchLabel")} className="min-w-0 flex-[1_1_260px]">
          <Input
            type="text"
            value={state.q}
            aria-describedby={SCOPE_NOTE_ID}
            onChange={(event: ChangeEvent<HTMLInputElement>) => {
              onQueryChange(event.target.value);
            }}
          />
        </Field>
        <label className="flex min-h-11 items-center gap-2.5 text-[14px]">
          <input
            type="checkbox"
            checked={state.showClosed}
            onChange={(event: ChangeEvent<HTMLInputElement>) => {
              onShowClosedChange(event.target.checked);
            }}
            className="m-0 size-[18px] accent-accent"
          />
          {t(locale, "applications", "toolbar.showClosed")}
        </label>
        <a href={`${localePath(locale)}/add-job?from=applications`} className={`${PAGE_SECONDARY_BUTTON} no-underline`}>
          {t(locale, "add-job", "entry.desktop")}
        </a>
      </div>
      <p id={SCOPE_NOTE_ID} className="m-0 text-[13px] leading-[1.6] text-muted">
        {t(locale, "applications", "toolbar.searchScopeNote")}
      </p>
    </div>
  );
}
