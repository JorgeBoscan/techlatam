import type { ReactElement, ReactNode } from "react";

import { FormCard } from "@/components/app/forms/form-kit";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import type { CVContent } from "@/lib/cv-file/layout";
import type { Tailoring } from "@/lib/queries/tailor";

import { changedPaths, CONFIRM_MARK, formatDuration, isHighlighted } from "./tailor-format";

type Role = NonNullable<CVContent["roles"]>[number];

export const LABEL = "text-xs font-bold tracking-[.08em] text-accent-text uppercase";
const H2 = "m-0 font-display text-lg font-bold leading-[1.2] tracking-[-0.01em] text-text";
const TEXT = "m-0 text-sm leading-[1.6] text-text";
/** An inline link with an invisible tap area (the same trick the AI run's consent link uses). */
export const LINK =
  "relative w-fit text-sm text-accent-text after:absolute after:inset-x-0 after:-inset-y-3 after:content-['']";

function roleTitle(locale: Locale, role: Role): string {
  const duration = role.duration_months ? formatDuration(locale, role.duration_months) : undefined;
  return [role.title, role.company, duration].filter(Boolean).join(" · ");
}

/** Tailoring.dc.html:46: the changed item has the `accent-soft` fill, a 6 px radius and no bullet. */
const CHANGED = "-ml-5 list-none rounded-md bg-accent-soft px-2 py-1";

function RoleBlock({
  locale,
  role,
  index,
  changed,
}: Readonly<{ locale: Locale; role: Role; index: number; changed?: ReadonlySet<string> | undefined }>): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <strong className="text-sm text-text">{roleTitle(locale, role)}</strong>
      <ul className="m-0 list-disc pl-5">
        {(role.bullets ?? []).map((bullet, j) => {
          const marked = changed !== undefined && isHighlighted(changed, index, j, bullet);
          return (
            <li
              key={`${String(j)}:${bullet}`}
              className={`m-0 mb-2 text-sm leading-normal text-text ${marked ? CHANGED : ""}`}
            >
              {marked && <span className="sr-only">{t(locale, "tailor", "cards.changedItem")} </span>}
              {bullet}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function CvBody({
  locale,
  content,
  changed,
}: Readonly<{ locale: Locale; content: CVContent; changed?: ReadonlySet<string> | undefined }>): ReactElement {
  return (
    <>
      {content.summary && <p className={TEXT}>{content.summary}</p>}
      {(content.roles ?? []).map((role, i) => (
        <RoleBlock
          key={`${String(i)}:${role.title ?? ""}:${role.company ?? ""}`}
          locale={locale}
          role={role}
          index={i}
          changed={changed}
        />
      ))}
    </>
  );
}

/** The left card of Tailoring.dc.html:46: the CV content as it was read, before the tailoring. */
export function OriginalCvCard({ locale, content }: Readonly<{ locale: Locale; content: CVContent }>): ReactElement {
  return (
    <FormCard className="flex-[1_1_420px]" data-testid="tailor-original">
      <div className="flex flex-col gap-3.5">
        <span className={LABEL}>{t(locale, "tailor", "cards.original")}</span>
        <CvBody locale={locale} content={content} />
      </div>
    </FormCard>
  );
}

/** The right card: the tailored content, with what changed marked, and the "Made by AI" pill. */
export function TailoredCvCard({
  locale,
  result,
  title,
  company,
}: Readonly<{ locale: Locale; result: Tailoring; title: string; company: string }>): ReactElement {
  return (
    <FormCard className="flex-[1_1_420px]" data-testid="tailor-tailored">
      <div className="flex flex-col gap-3.5">
        <div className="flex items-center gap-2">
          <span className={`${LABEL} min-w-0`}>{t(locale, "tailor", "cards.tailored", { title, company })}</span>
          <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-accent-soft px-2.5 py-1 text-xs font-semibold text-accent-text">
            {t(locale, "tailor", "cards.madeByAi")}
          </span>
        </div>
        <CvBody locale={locale} content={result.content} changed={changedPaths(result.original, result.content)} />
      </div>
    </FormCard>
  );
}

/** "What changed" (the server's own list) and "Still not covered by your CV" (chips), one card as drawn. */
export function ChangesCard({ locale, result }: Readonly<{ locale: Locale; result: Tailoring }>): ReactElement {
  return (
    <FormCard>
      <div className="flex flex-col gap-2.5">
        {result.changes.length > 0 && (
          <>
            <h2 className={H2}>{t(locale, "tailor", "changes.heading")}</h2>
            <ol className="m-0 list-decimal pl-5 text-sm leading-[1.6] text-text">
              {result.changes.map((change) => (
                <li key={`${change.origin}:${change.kind}:${change.description}`}>
                  {change.kind === "confirm" && !change.description.includes(CONFIRM_MARK) && (
                    <strong>{CONFIRM_MARK} </strong>
                  )}
                  {change.description}
                </li>
              ))}
            </ol>
          </>
        )}
        {result.uncovered_requirements.length > 0 && (
          <>
            <h2 className={H2}>{t(locale, "tailor", "uncovered.heading")}</h2>
            <div className="flex flex-wrap gap-1.5">
              {result.uncovered_requirements.map((item) => (
                <span
                  key={item}
                  className="inline-flex items-center gap-1.5 rounded-full bg-chip px-2.5 py-1 text-xs font-medium text-muted"
                >
                  {item}
                </span>
              ))}
            </div>
          </>
        )}
      </div>
    </FormCard>
  );
}

/** The note under the result: the name and contact details are added on the device and never leave it. */
export function ContactNoteCard({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  return (
    <FormCard>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "tailor", "contact.note")}</p>
        <a href={`${localePath(locale)}/privacy-center`} className={LINK}>
          {t(locale, "tailor", "contact.link")}
        </a>
      </div>
    </FormCard>
  );
}

export function Cards({ children }: Readonly<{ children: ReactNode }>): ReactElement {
  return <div className="flex flex-wrap items-start gap-4">{children}</div>;
}
