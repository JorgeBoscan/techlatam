/**
 * The add-a-job fields and the rules api/openapi.yaml (`AddJobRequest`) states for them. The dialog checks them before
 * it sends, and the stand-in API applies the same function, so the two cannot drift. The server checks again: this
 * only saves a round trip. The link is checked as text and is never fetched, resolved or previewed.
 */
export const FIELDS = ["url", "company", "title", "location", "salary", "notes"] as const;

export type AddJobField = (typeof FIELDS)[number];

export type AddJobFieldCode = "invalid_url" | "required" | "too_long";

export type AddJobValues = Readonly<Record<AddJobField, string>>;

export type AddJobErrors = Partial<Record<AddJobField, AddJobFieldCode>>;

export const EMPTY_VALUES: AddJobValues = { url: "", company: "", title: "", location: "", salary: "", notes: "" };

/** `maxLength` of each field in the contract; `required` ones also need a non-blank value. */
export const LIMITS: Readonly<Record<AddJobField, { max: number; required: boolean }>> = {
  url: { max: 2000, required: true },
  company: { max: 200, required: true },
  title: { max: 200, required: true },
  location: { max: 200, required: false },
  salary: { max: 200, required: false },
  notes: { max: 2000, required: false },
};

/** Digits and dots only: an IPv4 address (or something shaped like one). */
const IPV4 = /^[\d.]+$/;

/** An https link to a named host: no IP address, no `localhost`, no `user:pass@`. */
export function isAcceptableUrl(value: string): boolean {
  let parsed: URL;
  try {
    parsed = new URL(value);
  } catch {
    return false;
  }
  const host = parsed.hostname;
  const named = host.includes(".") && !host.includes(":") && !IPV4.test(host) && !host.endsWith(".localhost");
  return (
    parsed.protocol === "https:" && named && host !== "localhost" && parsed.username === "" && parsed.password === ""
  );
}

/** The code one field fails with, or `undefined` when it is fine. Values are compared trimmed, as the server does. */
export function checkField(field: AddJobField, raw: string): AddJobFieldCode | undefined {
  // eslint-disable-next-line security/detect-object-injection -- `field` is the closed AddJobField union.
  const { max, required } = LIMITS[field];
  const value = raw.trim();
  if (value === "") return required ? "required" : undefined;
  if (value.length > max) return "too_long";
  if (field === "url" && !isAcceptableUrl(value)) return "invalid_url";
  return undefined;
}

/** Every failing field, each with its own code. */
export function validateAddJob(values: AddJobValues): AddJobErrors {
  const errors: AddJobErrors = {};
  for (const field of FIELDS) {
    // eslint-disable-next-line security/detect-object-injection -- `field` is the closed AddJobField union.
    const code = checkField(field, values[field]);
    // eslint-disable-next-line security/detect-object-injection -- same closed union.
    if (code) errors[field] = code;
  }
  return errors;
}

/** The first field (in form order) that has an error, or `undefined`. */
export function firstInvalid(errors: AddJobErrors): { field: AddJobField; code: AddJobFieldCode } | undefined {
  for (const field of FIELDS) {
    // eslint-disable-next-line security/detect-object-injection -- `field` is the closed AddJobField union.
    const code = errors[field];
    if (code) return { field, code };
  }
  return undefined;
}
