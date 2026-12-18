"use client";

import type { ReactElement, SyntheticEvent } from "react";
import { useEffect, useState } from "react";

import { CheckboxRow } from "@/components/app/list/filters/checkbox-group";
import { PAGE_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { Contact } from "@/lib/contact-store";
import { contactStore } from "@/lib/contact-store";

import { CARD, H2 } from "../settings/settings-cards";

// The limits of schemas/contact.v1.json; a unit test pins them to the schema, so the form and the contract cannot drift.
export const LIMITS = { name: 200, email: 320, phone: 40, city: 100, links: 10, link: 500 } as const;

interface Form {
  name: string;
  email: string;
  phone: string;
  city: string;
  links: string;
}

const EMPTY: Form = { name: "", email: "", phone: "", city: "", links: "" };

function toForm(contact: Contact | undefined): Form {
  if (!contact) return EMPTY;
  return {
    name: contact.name ?? "",
    email: contact.email ?? "",
    phone: contact.phone ?? "",
    city: contact.city ?? "",
    links: (contact.links ?? []).join(" "),
  };
}

/** A web address: http or https only (a `javascript:` link would run when the file's reader follows it). */
function isWebAddress(link: string): boolean {
  return URL.canParse(link) && ["http:", "https:"].includes(new URL(link).protocol);
}

/** Links are separated by whitespace or commas; undefined when one isn't a web address or the list is too long. */
export function parseLinks(text: string): string[] | undefined {
  const links = text.split(/[\s,]+/).filter(Boolean);
  const valid = links.length <= LIMITS.links && links.every((link) => link.length <= LIMITS.link && isWebAddress(link));
  return valid ? links : undefined;
}

type Status = { kind: "none" } | { kind: "saved" } | { kind: "forgotten" } | { kind: "error"; message: string };

/** A field left empty is left out, so what is stored stays valid against contact.v1 (an empty email isn't one). */
function toContact(form: Form, links: string[]): Contact {
  const pick = (value: string): string | undefined => value.trim() || undefined;
  const { name, email, phone, city } = {
    name: pick(form.name),
    email: pick(form.email),
    phone: pick(form.phone),
    city: pick(form.city),
  };
  return {
    ...(name && { name }),
    ...(email && { email }),
    ...(phone && { phone }),
    ...(city && { city }),
    ...(links.length > 0 && { links }),
  };
}

/** The form's state and its two actions, both against the on-device store only: neither makes a request. */
function useContactForm(locale: Locale) {
  const [form, setForm] = useState<Form>(EMPTY);
  const [status, setStatus] = useState<Status>({ kind: "none" });
  useEffect(() => {
    // An unreadable store (no IndexedDB, private mode) leaves the fields empty; Save says so when it fails.
    contactStore()
      .load()
      .then((contact) => {
        setForm(toForm(contact));
      })
      .catch(() => undefined);
  }, []);
  const fail = (message: string): void => {
    setStatus({ kind: "error", message });
  };
  const failed = (): void => {
    fail(t(locale, "privacy", "privacy.device.error"));
  };
  return {
    form,
    status,
    set: (field: keyof Form) => (event: { target: { value: string } }) => {
      setForm((previous) => ({ ...previous, [field]: event.target.value }));
    },
    save: (event: SyntheticEvent): void => {
      event.preventDefault();
      const links = parseLinks(form.links);
      if (!links) {
        fail(t(locale, "privacy", "privacy.device.linksInvalid", { max: LIMITS.links, length: LIMITS.link }));
        return;
      }
      contactStore()
        .save(toContact(form, links))
        .then(() => {
          setStatus({ kind: "saved" });
        })
        .catch(failed);
    },
    forget: (): void => {
      contactStore()
        .forget()
        .then(() => {
          setForm(EMPTY);
          setStatus({ kind: "forgotten" });
        })
        .catch(failed);
    },
  };
}

/**
 * Contact details on this device (Privacy.dc.html:46): typed here, kept encrypted in this browser's IndexedDB, used
 * only to put a name and contact details on CVs the person downloads. Nothing on this card makes a request: the store
 * has no network code, and the unit and e2e tests watch for one.
 */
export function DeviceContactCard({ locale }: { readonly locale: Locale }): ReactElement {
  const { form, status, set, save, forget } = useContactForm(locale);
  const [sessionOnly, setSessionOnly] = useState(false);
  useEffect(() => {
    setSessionOnly(contactStore().getSessionOnly());
  }, []);
  const messages = {
    saved: t(locale, "privacy", "privacy.device.saved"),
    forgotten: t(locale, "ai-run", "settings.forgotten"),
  };
  const message = status.kind === "saved" || status.kind === "forgotten" ? messages[status.kind] : "";
  const label = (key: "name" | "email" | "phone" | "city" | "links"): string =>
    t(locale, "privacy", `privacy.device.${key}`);

  return (
    <section className={CARD}>
      <form className="flex flex-col gap-3" onSubmit={save}>
        <h2 className={`${H2} text-[20px]`}>{t(locale, "ai-run", "settings.deviceHeading")}</h2>
        <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "ai-run", "settings.deviceBody")}</p>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] gap-3">
          <Field label={label("name")}>
            <Input type="text" value={form.name} maxLength={LIMITS.name} onChange={set("name")} />
          </Field>
          <Field label={label("email")}>
            <Input type="email" value={form.email} maxLength={LIMITS.email} onChange={set("email")} />
          </Field>
          <Field label={label("phone")}>
            <Input type="tel" value={form.phone} maxLength={LIMITS.phone} onChange={set("phone")} />
          </Field>
          <Field label={label("city")}>
            <Input type="text" value={form.city} maxLength={LIMITS.city} onChange={set("city")} />
          </Field>
        </div>
        <Field label={label("links")}>
          <Input type="text" value={form.links} onChange={set("links")} />
        </Field>
        <CheckboxRow
          compact={false}
          label={t(locale, "ai-run", "settings.sessionOnly")}
          checked={sessionOnly}
          onChange={(on) => {
            contactStore().setSessionOnly(on);
            setSessionOnly(on);
          }}
        />
        <div className="flex flex-wrap items-center gap-3">
          <button type="submit" className={PAGE_PRIMARY_BUTTON}>
            {t(locale, "privacy", "privacy.device.save")}
          </button>
          <button type="button" className={PAGE_SECONDARY_BUTTON} onClick={forget}>
            {t(locale, "ai-run", "settings.forget")}
          </button>
          <p role="status" className="m-0 text-sm text-muted">
            {message}
          </p>
        </div>
        {status.kind === "error" && (
          <p role="alert" className="m-0 text-sm text-danger">
            {status.message}
          </p>
        )}
      </form>
    </section>
  );
}
