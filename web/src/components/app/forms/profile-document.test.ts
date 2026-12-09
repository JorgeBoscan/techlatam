import { describe, expect, it } from "vitest";

import {
  EMPTY_PROFILE_FORM,
  mergeFormProfile,
  parseProfilePaste,
  type ProfileFormValues,
  profileFromForm,
  profileToForm,
  validateProfileDocument,
} from "./profile-document";

const VALID_DOCUMENT = {
  schema: "profile.v1",
  target_titles: ["Backend Engineer"],
  seniority: "senior",
  years_experience: 5,
  skills: [{ name: "Go" }],
  languages: [{ code: "en", level: "C1" }],
};

describe("validateProfileDocument — the shape profile.v1 accepts", () => {
  it("accepts a well-formed document", () => {
    const result = validateProfileDocument(VALID_DOCUMENT);
    expect(result.ok).toBe(true);
  });

  it("rejects anything that is not an object", () => {
    const result = validateProfileDocument("not an object");
    expect(result.ok).toBe(false);
  });

  it("rejects a document missing the schema field", () => {
    const result = validateProfileDocument({ target_titles: ["x"] });
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.issues.some((issue) => issue.code === "wrongSchema")).toBe(true);
    }
  });

  // The charter guardrail this WP exists to enforce: a contact field or a
  // protected attribute must be refused, with a message that says why
  // (not silently dropped — a silent drop would tell the user it was
  // stored). `email` and `age` are each on their own list
  // (FORBIDDEN_FIELDS vs. the generic unknown-field path), so both are
  // asserted — proving one does not prove the other, and a regression
  // that moved a field from one list to the other would pass only one
  // of them.
  it.each([
    "about",
    "address",
    "age",
    "avatar",
    "birth_date",
    "birthdate",
    "citizenship",
    "contact",
    "cv",
    "cv_file",
    "cv_text",
    "date_of_birth",
    "disability",
    "email",
    "ethnicity",
    "first_name",
    "full_name",
    "gender",
    "github",
    "health",
    "last_name",
    "linkedin",
    "marital_status",
    "mobile",
    "name",
    "nationality",
    "notes",
    "phone",
    "phone_number",
    "photo",
    "picture",
    "political_affiliation",
    "postal_code",
    "race",
    "religion",
    "resume",
    "resume_text",
    "sex",
    "summary",
    "website",
    "whatsapp",
  ])("refuses a profile carrying the forbidden field %s, distinctly from an unknown field", (field) => {
    const result = validateProfileDocument({ schema: "profile.v1", [field]: "x" });
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.issues).toContainEqual({ code: "forbiddenField", field });
    }
  });

  it("reports an unrecognised field as unknown, not forbidden — the two are different problems", () => {
    const result = validateProfileDocument({ schema: "profile.v1", not_a_real_field: "x" });
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.issues).toContainEqual({ code: "unknownField", field: "not_a_real_field" });
    }
  });

  it("caps target_titles at the documented maximum and reports which field", () => {
    const tooMany = Array.from({ length: 21 }, (_, i) => `Title ${String(i)}`);
    const result = validateProfileDocument({ schema: "profile.v1", target_titles: tooMany });
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.issues).toContainEqual({ code: "tooManyItems", field: "target_titles", max: 20 });
    }
  });

  it("rejects years_experience outside its bounds", () => {
    const result = validateProfileDocument({ schema: "profile.v1", years_experience: 999 });
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.issues).toContainEqual({ code: "outOfRange", field: "years_experience", min: 0, max: 60 });
    }
  });

  it("refuses a country outside the list the selects offer, as the server does", () => {
    const result = validateProfileDocument({ ...VALID_DOCUMENT, location: { country: "US" } });
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.issues).toStrictEqual([{ code: "badCountry", field: "location.country" }]);
    }
    expect(validateProfileDocument({ ...VALID_DOCUMENT, location: { country: "CL" } }).ok).toBe(true);
  });

  it("rejects a language missing its level", () => {
    const result = validateProfileDocument({ schema: "profile.v1", languages: [{ code: "en" }] });
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.issues.some((issue) => issue.code === "missingLanguageField")).toBe(true);
    }
  });
});

describe("parseProfilePaste — JSON parsing kept apart from shape validation", () => {
  it("accepts a valid profile.v1 document", () => {
    const result = parseProfilePaste(JSON.stringify(VALID_DOCUMENT));
    expect(result.ok).toBe(true);
  });

  it("distinguishes malformed JSON from a valid-JSON-wrong-shape document", () => {
    const malformed = parseProfilePaste("{ not json ");
    expect(malformed.ok).toBe(false);
    if (!malformed.ok) expect(malformed.issues).toStrictEqual([{ code: "notJson", field: "schema" }]);

    const wrongShape = parseProfilePaste(JSON.stringify({ schema: "profile.v1", age: 30 }));
    expect(wrongShape.ok).toBe(false);
    if (!wrongShape.ok) expect(wrongShape.issues[0]?.code).not.toBe("notJson");
  });

  it("refuses a paste over the length cap before even attempting to parse it", () => {
    const huge = `{"schema":"profile.v1","target_titles":["${"a".repeat(30_000)}"]}`;
    const result = parseProfilePaste(huge);
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.issues[0]?.code).toBe("tooLarge");
  });
});

describe("profileFromForm / profileToForm — the form and the paste must agree", () => {
  it("round-trips an equivalent document through the form and the paste to the same profile", () => {
    const values: ProfileFormValues = {
      ...EMPTY_PROFILE_FORM,
      target_titles: ["Backend Engineer"],
      seniority: "senior",
      years_experience: "5",
      skills: ["Go"],
      languages: ["en:C1"],
    };
    const fromForm = profileFromForm(values);
    const fromPaste = parseProfilePaste(JSON.stringify(VALID_DOCUMENT));
    expect(fromForm.ok).toBe(true);
    expect(fromPaste.ok).toBe(true);
    if (fromForm.ok && fromPaste.ok) {
      expect(fromForm.profile).toStrictEqual(fromPaste.profile);
    }
  });

  it("profileToForm is the inverse of profileFromForm for the fields the form owns", () => {
    const values: ProfileFormValues = {
      ...EMPTY_PROFILE_FORM,
      target_titles: ["Backend Engineer"],
      seniority: "senior",
      years_experience: "5",
      skills: ["Go", "Postgres"],
      languages: ["en:C1", "es:native"],
    };
    const built = profileFromForm(values);
    expect(built.ok).toBe(true);
    if (built.ok) {
      expect(profileToForm(built.profile)).toStrictEqual(values);
    }
  });

  it("rejects a non-numeric years_experience with a translated, field-specific issue", () => {
    const result = profileFromForm({ ...EMPTY_PROFILE_FORM, years_experience: "not a number" });
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.issues).toContainEqual({ code: "notWholeNumber", field: "years_experience" });
    }
  });

  it("rejects a malformed language tag distinctly from a bad level", () => {
    const badCode = profileFromForm({ ...EMPTY_PROFILE_FORM, languages: ["ENG:C1"] });
    expect(badCode.ok).toBe(false);
    if (!badCode.ok) expect(badCode.issues[0]?.code).toBe("badLanguageCode");

    const badLevel = profileFromForm({ ...EMPTY_PROFILE_FORM, languages: ["en:not-a-level"] });
    expect(badLevel.ok).toBe(false);
    if (!badLevel.ok) expect(badLevel.issues[0]?.code).toBe("badLevel");
  });
});

describe("mergeFormProfile — the plain form never wipes a field it does not own", () => {
  it("keeps a field the form has no control for (location) when saving through the form", () => {
    const pasted = parseProfilePaste(
      JSON.stringify({ ...VALID_DOCUMENT, location: { country: "CO", city: "Bogotá" } }),
    );
    expect(pasted.ok).toBe(true);
    if (!pasted.ok) return;

    const formResult = profileFromForm({ ...EMPTY_PROFILE_FORM, target_titles: ["Updated title"] });
    expect(formResult.ok).toBe(true);
    if (!formResult.ok) return;

    const merged = mergeFormProfile(pasted.profile, formResult.profile);
    expect(merged.location).toStrictEqual({ country: "CO", city: "Bogotá" });
    expect(merged.target_titles).toStrictEqual(["Updated title"]);
  });

  it("clears an owned field down to absent when the form submits it empty", () => {
    const pasted = parseProfilePaste(JSON.stringify(VALID_DOCUMENT));
    expect(pasted.ok).toBe(true);
    if (!pasted.ok) return;

    const formResult = profileFromForm(EMPTY_PROFILE_FORM);
    expect(formResult.ok).toBe(true);
    if (!formResult.ok) return;

    const merged = mergeFormProfile(pasted.profile, formResult.profile);
    expect(merged.target_titles).toBeUndefined();
  });
});
