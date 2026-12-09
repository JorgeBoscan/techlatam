"use client";

import { useSearchParams } from "next/navigation";
import { type ReactElement, type ReactNode, useEffect, useRef, useState } from "react";

import {
  DIALOG_PRIMARY_BUTTON,
  DIALOG_SECONDARY_BUTTON,
  PAGE_PRIMARY_BUTTON,
  PAGE_SECONDARY_BUTTON,
} from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { type OAuthDecision, useDecideOAuthRequest, useOAuthRequest } from "@/lib/queries/oauth";
import type { operations } from "@/types/api";

type OAuthRequest = operations["getOauthRequest"]["responses"][200]["content"]["application/json"];

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** What the page can show. `error` is "something failed here"; `invalid` is "this link is dead". */
type View = "loading" | "request" | "invalid" | "inactive" | "error";

/** A 404 is an unknown, expired or used request; a 403 is an account that can't connect apps (waitlisted or inactive). */
function viewOfError(error: Error): View {
  if (error instanceof ApiError && error.status === 404) return "invalid";
  if (error instanceof ApiError && error.status === 403) return "inactive";
  return "error";
}

/** One card per state, with the only `h1`; the card is remounted per state so focus lands on the new heading. */
function Card({ title, children }: { readonly title: ReactNode; readonly children: ReactNode }): ReactElement {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  return (
    <div className="flex justify-center px-4 py-16 min-[641px]:px-6">
      <div className="flex w-full max-w-[520px] flex-col gap-[18px] rounded-[18px] border border-border bg-surface p-4 text-text min-[641px]:p-7">
        <h1
          ref={heading}
          tabIndex={-1}
          className="m-0 font-display text-2xl leading-[1.2] font-bold tracking-[-0.01em] break-words outline-none"
        >
          {title}
        </h1>
        {children}
      </div>
    </div>
  );
}

const BODY = "m-0 text-[15px] leading-[1.6] text-muted";

function Loading({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <div className="flex justify-center px-4 py-16 min-[641px]:px-6" data-testid="oauth-loading">
      <div
        role="status"
        className="flex w-full max-w-[520px] flex-col gap-3 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-7"
      >
        <span className="sr-only">{t(locale, "oauth", "loading")}</span>
        <span aria-hidden="true" className="h-7 w-3/4 animate-pulse rounded-lg bg-panel" />
        <span aria-hidden="true" className="h-4 w-full animate-pulse rounded-lg bg-panel" />
        <span aria-hidden="true" className="h-4 w-2/3 animate-pulse rounded-lg bg-panel" />
        <span aria-hidden="true" className="mt-4 h-12 w-full animate-pulse rounded-xl bg-panel" />
      </div>
    </div>
  );
}

function Invalid({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Card title={t(locale, "oauth", "invalid.title")}>
      <p className={BODY} data-testid="oauth-invalid">
        {t(locale, "oauth", "invalid.body")}
      </p>
    </Card>
  );
}

function Inactive({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Card title={t(locale, "oauth", "inactive.title")}>
      <p className={BODY} data-testid="oauth-inactive">
        {t(locale, "oauth", "inactive.body")}
      </p>
      <a href={`${localePath(locale)}/settings`} className={`${PAGE_SECONDARY_BUTTON} self-start`}>
        {t(locale, "oauth", "inactive.link")}
      </a>
    </Card>
  );
}

function Failed({ locale, onRetry }: { readonly locale: Locale; readonly onRetry?: () => void }): ReactElement {
  return (
    <Card title={t(locale, "oauth", "error.title")}>
      <p role="alert" className={BODY} data-testid="oauth-error">
        {t(locale, "oauth", "error.body")}
      </p>
      {onRetry && (
        <button type="button" onClick={onRetry} className={`${PAGE_PRIMARY_BUTTON} self-start`}>
          {t(locale, "oauth", "error.retry")}
        </button>
      )}
    </Card>
  );
}

/** The app's own name is third-party text: plain text only, in its own style, never markup (FR-005). */
function ClientName({ name }: { readonly name: string }): ReactElement {
  return (
    <bdi data-testid="oauth-client-name" className="rounded-md bg-panel px-1.5 break-words text-accent-text">
      {name}
    </bdi>
  );
}

function Permissions({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <section className="flex flex-col gap-1.5" aria-labelledby="oauth-can-heading">
      <h2 id="oauth-can-heading" className="m-0 text-[15px] font-semibold">
        {t(locale, "oauth", "request.canHeading")}
      </h2>
      <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[15px] leading-[1.6] text-muted">
        <li>{t(locale, "oauth", "request.canRead")}</li>
        <li>{t(locale, "oauth", "request.canWrite")}</li>
      </ul>
    </section>
  );
}

function Destination({ locale, request }: { readonly locale: Locale; readonly request: OAuthRequest }): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <p className="m-0 text-[15px] leading-[1.6]" data-testid="oauth-redirect-host">
        {t(locale, "oauth", "request.redirectBefore")} <strong className="break-all">{request.redirect_host}</strong>
      </p>
      {request.loopback && (
        <p
          data-testid="oauth-loopback"
          className="m-0 rounded-lg bg-warning-soft px-3 py-2 text-sm leading-[1.5] font-semibold text-warning"
        >
          {t(locale, "oauth", "request.loopback")}
        </p>
      )}
    </div>
  );
}

function Actions({
  locale,
  busy,
  chosen,
  failed,
  onDecide,
}: {
  readonly locale: Locale;
  readonly busy: boolean;
  readonly chosen: OAuthDecision | undefined;
  readonly failed: boolean;
  readonly onDecide: (decision: OAuthDecision) => void;
}): ReactElement {
  const label = (decision: OAuthDecision, text: "allow" | "cancel"): string =>
    busy && chosen === decision ? t(locale, "oauth", "request.working") : t(locale, "oauth", `request.${text}`);
  return (
    <>
      {failed && (
        <p role="alert" data-testid="oauth-decision-failed" className="m-0 text-[15px] leading-[1.6] text-danger">
          {t(locale, "oauth", "request.failed")}
        </p>
      )}
      <div className="flex flex-col gap-3 min-[641px]:flex-row min-[641px]:justify-end">
        <button
          type="button"
          data-testid="oauth-cancel"
          aria-disabled={busy}
          className={DIALOG_SECONDARY_BUTTON}
          onClick={() => {
            onDecide("deny");
          }}
        >
          {label("deny", "cancel")}
        </button>
        <button
          type="button"
          data-testid="oauth-allow"
          aria-disabled={busy}
          className={DIALOG_PRIMARY_BUTTON}
          onClick={() => {
            onDecide("approve");
          }}
        >
          {label("approve", "allow")}
        </button>
      </div>
    </>
  );
}

function RequestCard({
  locale,
  id,
  request,
  onView,
}: {
  readonly locale: Locale;
  readonly id: string;
  readonly request: OAuthRequest;
  readonly onView: (view: View) => void;
}): ReactElement {
  const decide = useDecideOAuthRequest();
  // The button stays disabled once the API has answered, until the browser has left for the app.
  const busy = decide.isPending || decide.isSuccess;
  const submit = (decision: OAuthDecision): void => {
    if (busy) return;
    decide.mutate(
      { id, decision },
      {
        onSuccess: ({ redirect_to }) => {
          // Exactly the address the API returned: never built or changed here, and never a form post (CSP).
          window.location.assign(redirect_to);
        },
        onError: (error) => {
          const view = viewOfError(error);
          if (view !== "error") onView(view);
        },
      },
    );
  };
  return (
    <Card
      title={
        <>
          {t(locale, "oauth", "request.titlePrefix")} <ClientName name={request.client_name} />{" "}
          {t(locale, "oauth", "request.titleSuffix")}
        </>
      }
    >
      <p className="m-0 text-[13px] leading-[1.5] text-muted">{t(locale, "oauth", "request.nameNote")}</p>
      <Permissions locale={locale} />
      <Destination locale={locale} request={request} />
      <p className="m-0 text-sm leading-[1.6] text-muted">
        {t(locale, "oauth", "request.revokeBefore")}{" "}
        <a href={`${localePath(locale)}/connect`} className="text-accent-text underline">
          {t(locale, "oauth", "request.revokeLink")}
        </a>
        .
      </p>
      <Actions
        locale={locale}
        busy={busy}
        chosen={decide.variables?.decision}
        failed={decide.isError}
        onDecide={submit}
      />
    </Card>
  );
}

/** The two dead ends that need only the locale. */
function Plain({ view, locale }: { readonly view: "invalid" | "inactive"; readonly locale: Locale }): ReactElement {
  return view === "invalid" ? <Invalid locale={locale} /> : <Inactive locale={locale} />;
}

/** The view the URL or the API's answer asks for; "request" means there is a request to show. */
function viewOf(error: string | null, id: string | undefined, query: { isError: boolean; error: Error | null }): View {
  if (error === "server_error") return "error";
  if (id === undefined) return "invalid";
  return query.isError && query.error ? viewOfError(query.error) : "request";
}

/** A UUID from `?request=`, or nothing: only that is ever sent to the API. */
function requestId(raw: string | null): string | undefined {
  return raw !== null && UUID.test(raw) ? raw : undefined;
}

/**
 * The consent page (FR-005, FR-007): which app is asking, where it sends the person back to, what it gets, and Allow
 * or Cancel. It has no `.dc.html`; it is built from the sign-in card and the token dialogs (same tokens, button
 * classes and phone behaviour). The id comes from `?request=` (the API's own redirect); only a UUID is used.
 */
export function Consent({ locale }: { readonly locale: Locale }): ReactElement {
  const params = useSearchParams();
  const id = requestId(params.get("request"));
  const query = useOAuthRequest(id);
  // Set when Allow or Cancel is answered with 404 or 403: the request died while the page was open.
  const [late, setLate] = useState<"invalid" | "inactive" | undefined>(undefined);

  const view = late ?? viewOf(params.get("error"), id, query);
  if (view === "invalid" || view === "inactive") return <Plain view={view} locale={locale} />;
  if (view === "error") {
    return <Failed locale={locale} {...(id !== undefined && { onRetry: () => void query.refetch() })} />;
  }
  if (id === undefined || query.data === undefined) return <Loading locale={locale} />;
  return (
    <RequestCard
      locale={locale}
      id={id}
      request={query.data}
      onView={(next) => {
        setLate(next === "inactive" ? next : "invalid");
      }}
    />
  );
}
