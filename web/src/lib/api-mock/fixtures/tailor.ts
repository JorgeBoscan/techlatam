import type { components } from "@/types/api";

// An invented tailoring, for the stand-in only (never a real person's CV). The changes name the original item they come
// from (`origin`), like the server's trace-back check requires.

type Tailoring = components["schemas"]["Tailoring"];

export const MOCK_TAILOR_ALLOWANCE_LIMIT = 3;

export const MOCK_TAILORED_CONTENT: Tailoring["content"] = {
  schema: "cv_content.v1",
  summary: "Backend engineer focused on payment APIs in Go and PostgreSQL.",
  roles: [
    {
      title: "Senior Backend Engineer",
      company: "Zorblax Payments",
      industry: "Fintech",
      start_year: 2020,
      duration_months: 48,
      bullets: [
        "Built a Go ledger service for 2M daily transactions.",
        "Cut settlement API p95 latency from 900 ms to 180 ms.",
        "Led a migration to Kubernetes. [confirm]",
      ],
    },
    {
      title: "Backend Developer",
      company: "Quillfeather Labs",
      industry: "E-commerce",
      start_year: 2016,
      duration_months: 48,
      bullets: ["Moved the checkout flow of a PHP monolith to Go."],
    },
  ],
  education: [{ degree: "BSc Computer Science", field: "Computing", year: 2015 }],
  certifications: [{ name: "Certified Kubernetes Application Developer", year: 2022 }],
};

/** The stored CV the tailoring above was made from: the bullets it reworded, dropped or kept as they were. */
export const MOCK_ORIGINAL_CONTENT: Tailoring["original"] = {
  ...MOCK_TAILORED_CONTENT,
  summary: "Backend engineer with eight years of experience building payment systems.",
  roles: [
    {
      title: "Senior Backend Engineer",
      company: "Zorblax Payments",
      industry: "Fintech",
      start_year: 2020,
      duration_months: 48,
      bullets: [
        "Built a ledger service handling 2M daily transactions.",
        "Cut settlement API latency from 900 ms to 180 ms.",
        "Mentored two junior developers.",
      ],
    },
    MOCK_TAILORED_CONTENT.roles?.[1] ?? {},
  ],
};

export const MOCK_TAILOR_CHANGES: Tailoring["changes"] = [
  { origin: "summary", kind: "summary", description: "Focused the summary on payment APIs." },
  { origin: "roles[0].bullets[0]", kind: "rewritten", description: "Named the language and the volume." },
  { origin: "roles[0].bullets[2]", kind: "removed", description: "Dropped the mentoring bullet." },
  { origin: "roles[0].bullets[1]", kind: "confirm", description: "The CV does not back this wording up." },
];

export const MOCK_TAILOR_UNCOVERED: Tailoring["uncovered_requirements"] = ["Terraform", "Kubernetes"];
