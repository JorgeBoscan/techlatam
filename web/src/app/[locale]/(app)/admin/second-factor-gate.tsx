"use client";

import { useQueryClient } from "@tanstack/react-query";
import { usePathname } from "next/navigation";
import {
  type ReactElement,
  type ReactNode,
  type SyntheticEvent,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";

import { PAGE_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { confirmSecondFactor, enrolSecondFactor, verifySecondFactor } from "@/lib/api/second-factor";
import { ApiError } from "@/lib/api-client";
import { keys } from "@/lib/queries/keys";
import { useSession } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { CARD, H1 } from "./admin-card";
import { AdminFrame, AdminLoading, pageAt } from "./admin-frame";
import { QrCode } from "./qr-code";

type Factor = components["schemas"]["AdminSecondFactor"];
type Enrolment = Awaited<ReturnType<typeof enrolSecondFactor>>;
type CodeError = "invalid" | "short" | "network";

const EYEBROW = "text-[12px] font-bold tracking-[0.08em] text-accent-text uppercase";
const RETRY = "secondFactor.error.retry";
const BODY = "m-0 text-[14px] leading-[1.6] text-muted";

interface Callbacks {
  readonly locale: Locale;
  /** The code was right: the admin page may show. */
  readonly onVerified: () => void;
  /** The server's word on the state may have changed (a lock, a missing enrolment): ask `GET /v1/me` again. */
  readonly onRefresh: () => void;
}

/** What a wrong, short or unsent code says; a `429`, a `409` or a lock asks the server for the state instead. */
function failureOf(error: unknown, onRefresh: () => void): CodeError | undefined {
  if (error instanceof ApiError && error.status === 400) {
    onRefresh(); // the fifth wrong code answers 400 and locks: the state says so
    return "invalid";
  }
  if (error instanceof ApiError && (error.status === 429 || error.status === 409)) {
    onRefresh();
    return undefined;
  }
  return "network";
}

/** The 6-digit field and its button, shared by the enrolment card and the code prompt. */
function CodeForm({
  locale,
  label,
  send,
  onVerified,
  onRefresh,
}: Callbacks & { readonly label: string; readonly send: (code: string) => Promise<undefined> }): ReactElement {
  const [code, setCode] = useState("");
  const [error, setError] = useState<CodeError | undefined>();
  const [pending, setPending] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const focusField = useCallback(() => form.current?.querySelector("input")?.focus(), []);

  useEffect(() => {
    focusField();
  }, [focusField]);

  async function submit(event: SyntheticEvent): Promise<void> {
    event.preventDefault();
    if (pending) return;
    if (!/^\d{6}$/.test(code)) {
      setError("short");
      focusField();
      return;
    }
    setPending(true);
    setError(undefined);
    try {
      await send(code);
      onVerified();
    } catch (failure) {
      const reason = failureOf(failure, onRefresh);
      setError(reason);
      if (reason === "invalid") setCode("");
      focusField();
    } finally {
      setPending(false);
    }
  }

  return (
    <form
      ref={form}
      noValidate
      onSubmit={(event) => {
        void submit(event);
      }}
      className="flex flex-col gap-3"
    >
      <Field
        label={t(locale, "admin", "secondFactor.field.label")}
        description={t(locale, "admin", "secondFactor.field.hint")}
        error={error && t(locale, "admin", `secondFactor.error.${error}`)}
        className="max-w-[320px]"
      >
        <Input
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="[0-9]{6}"
          maxLength={6}
          value={code}
          onChange={(event) => {
            setCode(event.target.value.replaceAll(/\D/g, ""));
          }}
          className="font-mono tracking-[0.3em]"
        />
      </Field>
      <div>
        <button type="submit" aria-disabled={pending} className={PAGE_PRIMARY_BUTTON}>
          {label}
        </button>
      </div>
    </form>
  );
}

/** The key in groups of four, with a copy button that says it copied. */
function SecretKey({ locale, secret }: { readonly locale: Locale; readonly secret: string }): ReactElement {
  const [copied, setCopied] = useState(false);
  return (
    <div className="flex flex-col gap-1.5">
      <span className={EYEBROW}>{t(locale, "admin", "secondFactor.enrol.keyLabel")}</span>
      <div className="flex flex-wrap items-center gap-3">
        <code className="font-mono text-[18px] font-semibold tracking-[0.06em] break-all text-text">
          {(secret.match(/.{1,4}/g) ?? []).join(" ")}
        </code>
        <button
          type="button"
          className={PAGE_SECONDARY_BUTTON}
          onClick={() => {
            // A blocked clipboard leaves the key on screen to type, which is all the card promises.
            navigator.clipboard.writeText(secret).then(
              () => {
                setCopied(true);
              },
              () => undefined,
            );
          }}
        >
          {t(locale, "admin", "secondFactor.enrol.copy")}
        </button>
      </div>
      <p role="status" className={`${BODY} min-h-[1.6em]`}>
        {copied ? t(locale, "admin", "secondFactor.enrol.copied") : ""}
      </p>
    </div>
  );
}

function EnrolCard({ locale, onVerified, onRefresh }: Callbacks): ReactElement {
  const [enrolment, setEnrolment] = useState<Enrolment | "error" | undefined>();
  const started = useRef(false);
  const load = useCallback(() => {
    setEnrolment(undefined);
    enrolSecondFactor().then(setEnrolment, (failure: unknown) => {
      if (failure instanceof ApiError && failure.status === 409) onRefresh();
      else setEnrolment("error");
    });
  }, [onRefresh]);

  useEffect(() => {
    if (started.current) return; // once per mount, also in development's double effect
    started.current = true;
    load();
  }, [load]);

  if (enrolment === undefined) {
    return (
      <p role="status" className={BODY}>
        {t(locale, "admin", "secondFactor.enrol.preparing")}
      </p>
    );
  }
  if (enrolment === "error") {
    return (
      <div role="alert" className="flex flex-col items-start gap-3">
        <p className={BODY}>{t(locale, "admin", "secondFactor.enrol.loadError")}</p>
        <button type="button" className={PAGE_SECONDARY_BUTTON} onClick={load}>
          {t(locale, "admin", RETRY)}
        </button>
      </div>
    );
  }
  return (
    <div className="flex flex-wrap items-start gap-6">
      <QrCode text={enrolment.otpauth_uri} label={t(locale, "admin", "secondFactor.enrol.qrLabel")} />
      <div className="flex min-w-0 flex-[1_1_260px] flex-col gap-4">
        <p className={BODY}>{t(locale, "admin", "secondFactor.enrol.scan")}</p>
        <SecretKey locale={locale} secret={enrolment.secret} />
        <CodeForm
          locale={locale}
          label={t(locale, "admin", "secondFactor.enrol.submit")}
          send={confirmSecondFactor}
          onVerified={onVerified}
          onRefresh={onRefresh}
        />
      </div>
    </div>
  );
}

/** The lock's end asks the server for the state again by itself; "Try again" does it on demand (a skewed clock). */
function LockedCard({
  locale,
  until,
  onRefresh,
}: {
  readonly locale: Locale;
  readonly until: string | undefined;
  readonly onRefresh: () => void;
}): ReactElement {
  const time = until ? formatDate(locale, new Date(until), { timeStyle: "short" }) : "—";
  useEffect(() => {
    if (!until) return;
    const timer = setTimeout(onRefresh, Math.max(0, new Date(until).getTime() - Date.now()));
    return () => {
      clearTimeout(timer);
    };
  }, [until, onRefresh]);
  return (
    <div className="flex flex-col items-start gap-3">
      <p role="status" className={BODY}>
        {t(locale, "admin", "secondFactor.locked.body", { time })}
      </p>
      <button type="button" className={PAGE_SECONDARY_BUTTON} onClick={onRefresh}>
        {t(locale, "admin", RETRY)}
      </button>
    </div>
  );
}

/** `GET /v1/me` failed or did not say where the admin stands: nothing opens until it does. */
function UnavailableCard({
  locale,
  onRefresh,
}: {
  readonly locale: Locale;
  readonly onRefresh: () => void;
}): ReactElement {
  return (
    <AdminFrame locale={locale}>
      <h1 className={H1}>{t(locale, "admin", "secondFactor.unavailable.title")}</h1>
      <div role="alert" className={`${CARD} flex max-w-[720px] flex-col items-start gap-4`}>
        <p className={BODY}>{t(locale, "admin", "secondFactor.unavailable.body")}</p>
        <button type="button" className={PAGE_SECONDARY_BUTTON} onClick={onRefresh}>
          {t(locale, "admin", RETRY)}
        </button>
      </div>
    </AdminFrame>
  );
}

/**
 * What the admin area shows instead of the page until this sign-in has proved its second factor (FR-011): the
 * enrolment card (`none`, `pending`), the code prompt (`required`) or the locked card (`locked`). There is no render
 * for these, so they are the admin shell's own card, heading, field and buttons (`Admin.dc.html`, `Onboarding.dc.html`).
 */
export function SecondFactorGate({
  locale,
  state,
  lockedUntil,
  onVerified,
  onRefresh,
}: Callbacks & { readonly state: Factor["state"]; readonly lockedUntil?: string | undefined }): ReactElement {
  const found = pageAt(locale, usePathname()); // the menu marks the page the prompt stands in for (v1-29)
  const enrol = state === "none" || state === "pending";
  let key: "locked" | "enrol" | "code" = "code";
  if (state === "locked") key = "locked";
  else if (enrol) key = "enrol";
  let body: ReactElement;
  if (state === "locked") body = <LockedCard locale={locale} until={lockedUntil} onRefresh={onRefresh} />;
  else if (enrol) body = <EnrolCard locale={locale} onVerified={onVerified} onRefresh={onRefresh} />;
  else {
    body = (
      <CodeForm
        locale={locale}
        label={t(locale, "admin", "secondFactor.code.submit")}
        send={verifySecondFactor}
        onVerified={onVerified}
        onRefresh={onRefresh}
      />
    );
  }
  return (
    <AdminFrame locale={locale} {...(found ? { current: found.page } : {})}>
      <h1 className={H1}>{t(locale, "admin", `secondFactor.${key}.title`)}</h1>
      <div className={`${CARD} flex max-w-[720px] flex-col gap-4`}>
        {key !== "locked" && <p className={BODY}>{t(locale, "admin", `secondFactor.${key}.why`)}</p>}
        {body}
      </div>
    </AdminFrame>
  );
}

/** An admin call the server refused for want of the second factor (`403 second_factor_*`). */
function refusedForFactor(error: unknown): boolean {
  return error instanceof ApiError && error.status === 403 && error.code.startsWith("second_factor_");
}

/**
 * The guard in front of every admin page (`admin/layout.tsx`). The server decides on every call; this only keeps the
 * page from asking while it knows the answer is no: until `me.admin_second_factor` is `verified` an admin sees the gate
 * and no admin page mounts, so none fetches. Any admin call refused with `second_factor_*` asks `me` again, which
 * returns the area to the code prompt. A user session passes through: the pages' own not-found handling covers it.
 * If `me` fails, or an admin's answer has no factor, nothing opens: the retry card shows instead.
 */
export function SecondFactorArea({
  locale,
  children,
}: {
  readonly locale: Locale;
  readonly children: ReactNode;
}): ReactElement {
  const session = useSession();
  const pathname = usePathname();
  const client = useQueryClient();
  const refresh = useCallback(() => client.invalidateQueries({ queryKey: keys.me.session() }), [client]);

  useEffect(() => {
    const onChange = (event: { type: string; action?: { type: string; error?: unknown } }): void => {
      if (event.type === "updated" && event.action?.type === "error" && refusedForFactor(event.action.error)) {
        void refresh();
      }
    };
    const stopQueries = client.getQueryCache().subscribe(onChange);
    const stopMutations = client.getMutationCache().subscribe(onChange);
    return () => {
      stopQueries();
      stopMutations();
    };
  }, [client, refresh]);

  // The frame and a loading line, never the page: nothing admin mounts until the server has said who this is.
  if (session.isPending) return <AdminLoading locale={locale} pathname={pathname} />;
  const me = session.data;
  if (me && me.role !== "admin") return <>{children}</>;
  const factor = me?.admin_second_factor;
  if (!factor) return <UnavailableCard locale={locale} onRefresh={() => void refresh()} />;
  if (factor.state === "verified") return <>{children}</>;
  return (
    <SecondFactorGate
      locale={locale}
      state={factor.state}
      lockedUntil={factor.locked_until}
      onVerified={() => void refresh()}
      onRefresh={() => void refresh()}
    />
  );
}
