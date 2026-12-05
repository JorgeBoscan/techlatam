import { describe, expect, it } from "vitest";

import en from "@/locales/en/settings.json";
import es from "@/locales/es/settings.json";
import pt from "@/locales/pt/settings.json";

// The design's sentences (and the email hint) use the curly apostrophe; a straight one in the settings strings
// would put two apostrophes on one page.
describe("settings strings", () => {
  it.each([
    ["en", en],
    ["es", es],
    ["pt", pt],
  ])("%s uses no straight apostrophe", (_locale, strings) => {
    expect(JSON.stringify(strings).match(/.{0,20}'.{0,20}/g) ?? []).toEqual([]);
  });
});
