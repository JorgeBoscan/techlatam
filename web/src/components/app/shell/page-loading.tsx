import type { ReactElement, ReactNode } from "react";

import { DocsNav } from "@/app/[locale]/(app)/connect/docs-nav";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * The content area of a signed-in page while the session loads (v1-28): the page title where the route knows it, and
 * a muted loading line under it, the way the AI run page waits (`AiRunView`). Never an empty area, and never anything
 * from the session. `aria-busy` tells assistive tech the area is not final.
 */
export function LoadingBody({
  locale,
  title,
  titleClassName,
  header,
  className = "flex flex-col gap-1.5",
}: {
  readonly locale: Locale;
  readonly title: string | undefined;
  readonly titleClassName: string;
  /** A header row to draw in place of the bare title, where the settled page's title shares its row (admin Overview). */
  readonly header?: ReactNode;
  /** The wrapper's own layout, where the settled page's column is not a plain stack (Today, Connect). */
  readonly className?: string;
}): ReactElement {
  return (
    <div aria-busy="true" className={className}>
      {header ?? (title !== undefined && <h1 className={titleClassName}>{title}</h1>)}
      <p role="status" className="m-0 text-sm text-muted">
        {t(locale, "account", "loading")}
      </p>
    </div>
  );
}

/** AIRun.dc.html's title (30 px, 34 px from 641 px), the heading the route's own page draws next. */
const PAGE_TITLE =
  "m-0 font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em] text-text min-[641px]:text-[34px]";

/** The page column (AIRun / Settings: 1200 px, padding 32 / 24, 24 / 16 on a phone) around the loading body. */
export function PageLoading({
  locale,
  title,
}: {
  readonly locale: Locale;
  readonly title: string | undefined;
}): ReactElement {
  return (
    <div className="mx-auto box-border w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-8">
      <LoadingBody locale={locale} title={title} titleClassName={PAGE_TITLE} />
    </div>
  );
}

/**
 * Today while the session loads: its own frame, so the title is where the settled page draws it. Desktop: the filters'
 * aside (an empty column of the aside's size) beside the results column, as `DesktopLayout`; phone: the 16 px column of
 * `PhoneLayout`, h1 28. One tree with the 641 px breakpoint in CSS, as the page is before its script runs.
 */
export function TodayLoading({ locale, title }: { readonly locale: Locale; readonly title: string }): ReactElement {
  return (
    <div className="mx-auto w-full max-w-[1200px] p-4 min-[641px]:px-6 min-[641px]:py-8">
      <div className="flex flex-wrap items-start gap-8">
        <div aria-hidden="true" className="hidden max-w-[300px] min-w-[266px] flex-[1_1_240px] min-[641px]:block" />
        <LoadingBody
          locale={locale}
          title={title}
          titleClassName="m-0 font-display text-[28px] leading-[1.1] font-bold tracking-[-0.02em] text-text min-[641px]:text-[34px]"
          className="flex min-w-0 flex-[999_1_560px] flex-col gap-1.5"
        />
      </div>
    </div>
  );
}

/** Connect while the session loads: the docs nav (links only, no data) beside the article, as the page draws them. */
export function ConnectLoading({ locale, title }: { readonly locale: Locale; readonly title: string }): ReactElement {
  return (
    <div className="mx-auto w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-8">
      <div className="flex flex-wrap items-start gap-8">
        <DocsNav locale={locale} />
        <LoadingBody
          locale={locale}
          title={title}
          titleClassName="m-0 font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em] text-text min-[641px]:text-[34px]"
          className="flex min-w-0 flex-[999_1_560px] flex-col gap-2"
        />
      </div>
    </div>
  );
}
