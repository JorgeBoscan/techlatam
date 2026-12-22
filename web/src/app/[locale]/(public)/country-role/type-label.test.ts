import { describe, expect, it } from "vitest";

import { typeInSentence } from "./type-label";

describe("typeInSentence", () => {
  it.each([
    ["en", "Design", "design"],
    ["en", "Customer success and support", "customer success and support"],
    ["en", "People and HR", "people and HR"],
    ["en", "DevOps / SRE", "DevOps / SRE"],
    ["en", "QA", "QA"],
    ["es", "Diseño", "diseño"],
    ["es", "Éxito y soporte al cliente", "éxito y soporte al cliente"],
    ["es", "Personas y RR. HH.", "personas y RR. HH."],
    ["pt", "Jurídico", "jurídico"],
    ["pt", "TI", "TI"],
  ] as const)("%s %s -> %s", (locale, label, expected) => {
    expect(typeInSentence(locale, label)).toBe(expected);
  });
});
