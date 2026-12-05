import type { ScreenRow } from "../lib/rows";

// docs/design/pages/OnboardingList.dc.html: step 3. The seeded "user" holds a profile and preferences, so the list
// is the mock's ranked jobs (the first three, through Today's job card). The design's pills and the "[N]" count
// need job fields and a total the contract does not carry; see OnboardingList.md.
const row: ScreenRow = {
  screen: "onboarding-list",
  design: "OnboardingList.dc.html",
  checklist: "OnboardingList.md",
  reference: "OnboardingList.png",
  route: "/en/onboarding/list",
  states: [{ name: "default" }],
};

export default row;
