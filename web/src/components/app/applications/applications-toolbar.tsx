"use client";

import type { ChangeEvent, ReactElement } from "react";

import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { SwitchRow } from "@/components/ui/switch-row";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { ApplicationsViewSwitch } from "./applications-view-switch";
import type { ApplicationsPageState, ApplicationsView } from "./types";

/**
 * T084's two controls (search, Show closed) plus T085's view switch, in
 * one row. The view switch renders only when `isDesktop` is true — on a
 * phone there is no board to switch to (T085's own instruction: "the
 * switch is absent on phones").
 *
 * The search field's description states its scope (T084 step 2: "if the
 * applications list is paginated, say so in the UI") — `useApplications`
 * fetches at the contract's own page-size ceiling, so a user with more
 * applications than that would otherwise see a search that silently
 * misses the overflow.
 */
export function ApplicationsToolbar({
  locale,
  state,
  isDesktop,
  onQueryChange,
  onShowClosedChange,
  onViewChange,
}: {
  readonly locale: Locale;
  readonly state: ApplicationsPageState;
  readonly isDesktop: boolean;
  readonly onQueryChange: (q: string) => void;
  readonly onShowClosedChange: (showClosed: boolean) => void;
  readonly onViewChange: (view: ApplicationsView) => void;
}): ReactElement {
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div className="flex flex-wrap items-end gap-4">
        <Field
          label={t(locale, "applications", "toolbar.searchLabel")}
          description={t(locale, "applications", "toolbar.searchScopeNote")}
          className="w-64"
        >
          <Input
            type="search"
            value={state.q}
            onChange={(event: ChangeEvent<HTMLInputElement>) => {
              onQueryChange(event.target.value);
            }}
            placeholder={t(locale, "applications", "toolbar.searchPlaceholder")}
          />
        </Field>
        <SwitchRow
          label={t(locale, "applications", "toolbar.showClosed")}
          checked={state.showClosed}
          onCheckedChange={onShowClosedChange}
        />
      </div>
      {isDesktop && <ApplicationsViewSwitch locale={locale} view={state.view} onChange={onViewChange} />}
    </div>
  );
}
