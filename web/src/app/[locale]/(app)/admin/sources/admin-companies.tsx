"use client";

import type { UseQueryResult } from "@tanstack/react-query";
import { notFound } from "next/navigation";
import { type ReactElement, type RefObject, useRef, useState } from "react";

import { PAGE_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t, tPlural } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { type AdminCompanies, exportPendingChanges, useAdminCompanies } from "@/lib/queries/admin-companies";
import { useSession } from "@/lib/queries/me";

import { CARD, H1, Row, Tile } from "../admin-card";
import { AdminFrame } from "../admin-frame";
import { AddCompanyDialog } from "./add-company-dialog";
import { type Filter, filterRows, FILTERS } from "./companies-model";
import { CompaniesTable } from "./companies-table";
import { JobBoardsCard } from "./job-boards-card";
import { LoadError } from "./load-error";
import { useCompanyActions } from "./use-company-actions";

/** The page header: the title, and "+ Add company" (accent) then "Export to data repo" (outline), wrapping at 390 px. */
function Header({
  locale,
  pending,
  addRef,
  onAdd,
}: {
  readonly locale: Locale;
  readonly pending: number | undefined;
  readonly addRef: RefObject<HTMLButtonElement | null>;
  readonly onAdd: () => void;
}): ReactElement {
  const [exporting, setExporting] = useState<"idle" | "busy" | "failed">("idle");
  function download(): void {
    if (exporting === "busy") return;
    setExporting("busy");
    exportPendingChanges().then(
      () => {
        setExporting("idle");
      },
      () => {
        setExporting("failed");
      },
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <h1 className={`${H1} flex min-h-11 items-center`}>{t(locale, "admin", "companies.heading")}</h1>
        <div className="flex flex-wrap gap-2">
          <button ref={addRef} type="button" onClick={onAdd} className={PAGE_PRIMARY_BUTTON}>
            {t(locale, "admin", "companies.add")}
          </button>
          <button
            type="button"
            aria-disabled={exporting === "busy"}
            aria-describedby={pending ? "pending-note" : undefined}
            onClick={download}
            className={PAGE_SECONDARY_BUTTON}
          >
            {t(locale, "admin", "companies.export")}
          </button>
        </div>
      </div>
      {pending ? (
        <p id="pending-note" className="m-0 text-[13px] leading-[1.6] text-muted">
          {tPlural(locale, "admin", "companies.pending", pending)}
        </p>
      ) : null}
      {exporting === "failed" ? (
        <p role="alert" className="m-0 text-[13px] leading-[1.6] text-danger">
          {t(locale, "admin", "companies.exportError")}
        </p>
      ) : null}
    </div>
  );
}

function Tiles({ locale, tiles }: { readonly locale: Locale; readonly tiles: AdminCompanies["tiles"] }): ReactElement {
  return (
    <Row gap={3}>
      <Tile
        label={t(locale, "admin", "companies.tiles.active")}
        value={String(tiles.active)}
        note={t(locale, "admin", "companies.tiles.activeNote", { count: tiles.ats_count })}
      />
      <Tile
        label={t(locale, "admin", "companies.tiles.discovered")}
        value={String(tiles.discovered)}
        note={t(locale, "admin", "companies.tiles.discoveredNote")}
      />
      <Tile
        label={t(locale, "admin", "companies.tiles.failing")}
        value={String(tiles.failing)}
        note={t(locale, "admin", "companies.tiles.failingNote")}
      />
    </Row>
  );
}

/** AdminCompanies.dc.html line 45: the selected filter accent, the others outline, `aria-pressed` on each. */
function Filters({
  locale,
  value,
  onChange,
}: {
  readonly locale: Locale;
  readonly value: Filter;
  readonly onChange: (next: Filter) => void;
}): ReactElement {
  return (
    <div role="group" aria-label={t(locale, "admin", "companies.filters.label")} className="flex flex-wrap gap-2">
      {FILTERS.map((filter) => (
        <button
          key={filter}
          type="button"
          aria-pressed={filter === value}
          onClick={() => {
            onChange(filter);
          }}
          className={filter === value ? PAGE_PRIMARY_BUTTON : PAGE_SECONDARY_BUTTON}
        >
          {t(locale, "admin", `companies.filters.${filter}`)}
        </button>
      ))}
    </div>
  );
}

function CompaniesBody({
  locale,
  data,
  filter,
}: {
  readonly locale: Locale;
  readonly data: AdminCompanies;
  readonly filter: Filter;
}): ReactElement {
  const actions = useCompanyActions(locale, data.generated_at);
  const rows = filterRows(data.companies, filter);
  const empty = data.companies.length === 0 ? "companies.empty" : "companies.emptyFilter";
  return (
    <CompaniesTable
      locale={locale}
      rows={rows}
      empty={t(locale, "admin", empty)}
      now={data.generated_at}
      actions={actions}
    />
  );
}

/** The list in whichever state it is: the tiles, filters and table; the load error with Retry; or the loading line. */
function Content({
  locale,
  companies,
  filter,
  onFilter,
}: {
  readonly locale: Locale;
  readonly companies: UseQueryResult<AdminCompanies>;
  readonly filter: Filter;
  readonly onFilter: (next: Filter) => void;
}): ReactElement {
  if (companies.data) {
    return (
      <>
        <Tiles locale={locale} tiles={companies.data.tiles} />
        <Filters locale={locale} value={filter} onChange={onFilter} />
        <CompaniesBody locale={locale} data={companies.data} filter={filter} />
      </>
    );
  }
  if (companies.isError) {
    return (
      <LoadError
        locale={locale}
        heading={t(locale, "admin", "companies.loadError.heading")}
        retry={() => void companies.refetch()}
      />
    );
  }
  return (
    <p role="status" className={`${CARD} m-0 text-[14px] text-muted`}>
      {t(locale, "admin", "companies.loading")}
    </p>
  );
}

/** The companies half of the page: header, tiles, filters and the table, each state of the list in its own place. */
function Companies({ locale }: { readonly locale: Locale }): ReactElement {
  const companies = useAdminCompanies(true);
  const [filter, setFilter] = useState<Filter>("all");
  const [adding, setAdding] = useState(false);
  const addRef = useRef<HTMLButtonElement>(null);
  if (companies.error instanceof ApiError && companies.error.status === 403) notFound();
  return (
    <>
      <Header
        locale={locale}
        pending={companies.data?.pending_count}
        addRef={addRef}
        onAdd={() => {
          setAdding(true);
        }}
      />
      <Content locale={locale} companies={companies} filter={filter} onFilter={setFilter} />
      {adding ? <AddCompanyDialog locale={locale} open onOpenChange={setAdding} returnTo={addRef} /> : null}
    </>
  );
}

/**
 * Admin "Companies and sources" (docs/design/pages/AdminCompanies.dc.html, checklist AdminCompanies.md): the companies the
 * service reads with their status and job counts, add, activate, disable and check, the pending changes as a YAML export,
 * and the Job boards card with a switch per source. Admins only: the API answers 403 to anyone else and that shows the
 * not-found page; the page asks for nothing until the session says admin.
 */
export function AdminCompanies({ locale }: { readonly locale: Locale }): ReactElement | null {
  const session = useSession();
  if (session.isPending) return null;
  if (session.data?.role !== "admin") notFound();
  return (
    <AdminFrame locale={locale} current="sources">
      <Companies locale={locale} />
      <JobBoardsCard locale={locale} />
    </AdminFrame>
  );
}
