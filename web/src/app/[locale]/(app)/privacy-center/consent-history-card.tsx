"use client";

import type { ReactElement } from "react";

import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { type ConsentRecord, useConsentHistory } from "@/lib/queries/consents";

import { CARD, H2 } from "../settings/settings-cards";

/** Privacy.dc.html lists the three purposes in this order, whatever the history holds. */
const PURPOSES = ["ai_run", "tailoring", "cv_statistics"] as const;

const NONE = "—";

/** Privacy.dc.html `th` and `td`: 8/12 and 10/12 padding, a `line` bottom border; the header is `muted`. */
const TH = "border-b border-border px-3 py-2 text-left font-bold";
const TD = "border-b border-border px-3 py-2.5";

/**
 * One row per purpose. The status is the latest record's: none is "Not granted", a grant is "Granted", anything else
 * is "Withdrawn". The API sends the records newest first (`GET /v1/me/consents`), so the first one seen is the latest.
 */
function PurposeRow({
  locale,
  purpose,
  records,
}: {
  readonly locale: Locale;
  readonly purpose: (typeof PURPOSES)[number];
  readonly records: readonly ConsentRecord[];
}): ReactElement {
  const latest = records.find((record) => record.purpose === purpose);
  let status = t(locale, "privacy", "privacy.history.status.notGranted");
  if (latest) {
    status = t(locale, "privacy", `privacy.history.status.${latest.granted ? "granted" : "withdrawn"}`);
  }
  return (
    <tr>
      <td className={TD}>{t(locale, "privacy", `privacy.history.purposes.${purpose}`)}</td>
      <td className={TD}>{status}</td>
      <td className={TD}>{latest ? formatDate(locale, new Date(latest.created_at), { dateStyle: "medium" }) : NONE}</td>
      <td className={`${TD} text-muted`}>{latest?.text_version ?? NONE}</td>
    </tr>
  );
}

function HistoryTable({
  locale,
  records,
}: {
  readonly locale: Locale;
  readonly records: readonly ConsentRecord[] | undefined;
}): ReactElement {
  const head = ["purpose", "status", "date", "version"] as const;
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-sm">
        <thead>
          <tr className="text-left text-muted">
            {head.map((column) => (
              <th key={column} className={TH}>
                {t(locale, "privacy", `privacy.history.columns.${column}`)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {records &&
            PURPOSES.map((purpose) => <PurposeRow key={purpose} locale={locale} purpose={purpose} records={records} />)}
        </tbody>
      </table>
      {!records && (
        <p role="status" className="sr-only">
          {t(locale, "privacy", "privacy.history.loading")}
        </p>
      )}
    </div>
  );
}

/**
 * Consent history (Privacy.dc.html:51): what was granted or withdrawn for each purpose, when, and under which version
 * of the consent text, from `GET /v1/me/consents`. While it loads only the heading and the table header show; when it
 * can't be read the card says so and offers a retry, and never a status it doesn't know.
 */
export function ConsentHistoryCard({ locale }: { readonly locale: Locale }): ReactElement {
  const history = useConsentHistory();
  return (
    <section className={CARD}>
      <div className="flex flex-col gap-[10px]">
        <h2 className={`${H2} text-[18px]`}>{t(locale, "privacy", "privacy.history.heading")}</h2>
        {history.isError ? (
          <div
            role="alert"
            className="flex flex-wrap items-center gap-3 rounded-[10px] border border-danger bg-danger-soft p-3 text-sm text-danger"
          >
            <p className="m-0 flex-1">{t(locale, "privacy", "privacy.history.error")}</p>
            <button
              type="button"
              className={PAGE_SECONDARY_BUTTON}
              onClick={() => {
                void history.refetch();
              }}
            >
              {t(locale, "privacy", "privacy.history.retry")}
            </button>
          </div>
        ) : (
          <HistoryTable locale={locale} records={history.data} />
        )}
      </div>
    </section>
  );
}
