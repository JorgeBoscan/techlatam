process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock/store";
import type { components } from "@/types/api";

import { ApplyKitBody, ApplyKitSections } from "./apply-kit";

type Job = components["schemas"]["Job"];
type Kit = components["schemas"]["ApplyKit"];

// The mock gives questions to the jobs at odd positions and none to the others.
function jobAt(index: number): Job {
  const job = jobRecords.at(index)?.job;
  if (!job) throw new Error(`no fixture job ${String(index)}`);
  return job;
}
const WITH_QUESTIONS = jobAt(9);
const WITHOUT_QUESTIONS = jobAt(10);

function kit(over: Partial<Kit>): Kit {
  return {
    job: WITH_QUESTIONS,
    official_url: "https://example.com/job",
    meets: [],
    to_confirm: [],
    questions: [],
    checklist: ["Not shown"],
    ...over,
  };
}

function renderBody(job: Job): void {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ApplyKitBody job={job} locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("ApplyKitSections (JobDetail.dc.html Apply kit card)", () => {
  it("shows each section with its items and hides every empty one", () => {
    render(
      <ApplyKitSections
        locale="en"
        kit={kit({ meets: [{ kind: "skill", label: "Go" }], to_confirm: [], questions: [] })}
      />,
    );
    expect(screen.getByText("You meet")).toBeTruthy();
    expect(screen.getByRole("checkbox", { name: "Go" })).toHaveProperty("checked", true);
    expect(screen.queryByText("Missing or to confirm")).toBeNull();
    expect(screen.queryByText("Application questions (from the source)")).toBeNull();
  });

  it("draws the missing items unticked and the questions numbered, in the render's order", () => {
    render(
      <ApplyKitSections
        locale="en"
        kit={kit({
          meets: [{ kind: "skill", label: "Go" }],
          to_confirm: [{ kind: "skill", label: "Kubernetes" }],
          questions: [
            { label: "Why this role?", required: true },
            { label: "Years of Go?", required: false },
          ],
        })}
      />,
    );
    expect(screen.getByRole("checkbox", { name: "Kubernetes" })).toHaveProperty("checked", false);
    const list = screen.getByRole("list");
    expect(
      within(list)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual(["1. Why this role?", "2. Years of Go?"]);
    const order = ["You meet", "Missing or to confirm", "Application questions (from the source)"].map((text) =>
      screen.getByText(text),
    );
    expect(order[0]?.compareDocumentPosition(order[1] as Node)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(order[1]?.compareDocumentPosition(order[2] as Node)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  });

  it("shows job text as plain text and never the checklist", () => {
    const { container } = render(
      <ApplyKitSections
        locale="en"
        kit={kit({ questions: [{ label: "<img src=x onerror=alert(1)> Why?", required: true }] })}
      />,
    );
    expect(container.querySelector("img")).toBeNull();
    expect(screen.getByRole("listitem").textContent).toBe("1. <img src=x onerror=alert(1)> Why?");
    expect(screen.queryByText("Not shown")).toBeNull();
  });
});

describe("ApplyKitSections, localized lines (v0-40)", () => {
  const items = [
    { kind: "seniority", label: "Senior level", value: "senior" },
    { kind: "language", label: "English C1", value: "en", level: "C1" },
    { kind: "eligibility", label: "Open to your location", value: "eligible" },
    { kind: "eligibility", label: "Location or work authorization to confirm", value: "restricted" },
    { kind: "eligibility", label: "Contractor arrangement", value: "contractor" },
    { kind: "skill", label: "Go" },
  ] as const;

  it.each([
    [
      "es",
      [
        "Nivel Senior",
        "Inglés C1",
        "Abierto a tu ubicación",
        "Ubicación o autorización de trabajo por confirmar",
        "Modalidad de contratista",
        "Go",
      ],
    ],
    [
      "pt",
      [
        "Nível Sênior",
        "Inglês C1",
        "Aberto à sua localização",
        "Localização ou autorização de trabalho a confirmar",
        "Regime de prestador de serviços",
        "Go",
      ],
    ],
    [
      "en",
      [
        "Senior level",
        "English C1",
        "Open to your location",
        "Location or work authorization to confirm",
        "Contractor arrangement",
        "Go",
      ],
    ],
  ] as const)("shows every seniority, language and eligibility line in %s", (locale, expected) => {
    render(<ApplyKitSections locale={locale} kit={kit({ meets: [...items], to_confirm: [] })} />);
    expect(screen.getAllByRole("checkbox").map((box) => box.closest("label")?.textContent)).toEqual([...expected]);
  });

  it("falls back to the label when the API sent no value or the value is unknown", () => {
    render(
      <ApplyKitSections
        locale="es"
        kit={kit({
          meets: [
            { kind: "seniority", label: "Senior level" },
            { kind: "eligibility", label: "Odd", value: "mystery" },
          ],
          to_confirm: [],
        })}
      />,
    );
    expect(screen.getAllByRole("checkbox").map((box) => box.closest("label")?.textContent)).toEqual([
      "Senior level",
      "Odd",
    ]);
  });
});

describe("ApplyKitBody", () => {
  it("fetches the kit and shows the three sections above the three actions", async () => {
    renderBody(WITH_QUESTIONS);
    expect(await screen.findByText("Application questions (from the source)")).toBeTruthy();
    expect(
      screen.getByText("Prepare here, then apply on the official posting. techlatam never submits applications."),
    ).toBeTruthy();
    expect(screen.getAllByRole("listitem")).toHaveLength(3);
    expect(screen.getByRole("link", { name: "Open official posting" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Mark as applied" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Tailor my CV for this job" })).toBeTruthy();
  });

  it("hides the questions section for a job without questions", async () => {
    renderBody(WITHOUT_QUESTIONS);
    expect(await screen.findByText("You meet")).toBeTruthy();
    expect(screen.queryByText("Application questions (from the source)")).toBeNull();
  });

  it("keeps the intro and the actions, and says so, when the kit can't load", async () => {
    setMockRouteFailure("GET /v1/jobs/{id}/apply-kit", { status: 500 });
    renderBody(WITH_QUESTIONS);
    expect((await screen.findByRole("alert")).textContent).toContain("We couldn't load the checklist");
    expect(screen.getByRole("link", { name: "Open official posting" })).toBeTruthy();
    expect(screen.queryByText("You meet")).toBeNull();
  });
});
