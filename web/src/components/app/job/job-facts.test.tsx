import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { cardCompanyLine, companyLine, JobFactRows, JobPills, salaryLabel } from "./job-facts";

const SOURCE = {
  name: "Acme",
  type: "ats",
  url: "https://example.org/1",
  attribution: "via Acme",
  retrieved_at: "2026-11-01T00:00:00Z",
} as const;
const JOB = {
  id: "00000000-0000-4000-8000-000000000001",
  title: "Engineer",
  company: "Acme",
  source: SOURCE,
  work_mode: "remote",
  location: "Buenos Aires, Argentina",
  eligibility: "eligible",
  seniority: "senior",
  salary: { min: 3000, max: 4000, currency: "USD", period: "month" },
} as const;

describe("job facts (Today.dc.html pills, JobDetail.dc.html facts list)", () => {
  it("draws the pills and rows from the job's own facts", () => {
    render(<JobPills job={JOB} locale="en" />);
    expect(screen.getByText("Remote · Eligible")).toBeTruthy();
    expect(screen.getByText("USD 3,000–4,000/mo")).toBeTruthy();
    render(<JobFactRows job={JOB} locale="en" />);
    expect(screen.getByText("Seniority")).toBeTruthy();
    expect(companyLine(JOB, "en")).toBe("Acme · Remote · Buenos Aires, Argentina");
  });

  it("draws nothing for a missing fact, and one-sided salaries read honestly", () => {
    const bare = { id: JOB.id, title: "x", company: "Acme", source: SOURCE };
    const { container } = render(<JobPills job={bare} locale="en" />);
    expect(container.innerHTML).toBe("");
    expect(companyLine(bare, "en")).toBe("Acme");
    expect(salaryLabel({ min: 3000, max: null, currency: "USD", period: "unknown" }, "en")).toBe("USD 3,000+");
    expect(salaryLabel({ max: 900, currency: "BRL", period: "hour" }, "en")).toBe("Up to BRL 900/hr");
    expect(salaryLabel({ currency: "USD", period: "year" }, "en")).toBeUndefined();
  });

  it("reads '[Country] eligible' with the list's country, and 'Eligible' without one", () => {
    const { unmount } = render(<JobPills job={JOB} locale="en" country="CL" />);
    expect(screen.getByText("Remote · Chile eligible")).toBeTruthy();
    unmount();
    const second = render(<JobPills job={JOB} locale="en" />);
    expect(screen.getByText("Remote · Eligible")).toBeTruthy();
    second.unmount();
    // Eligibility unknown: the posting's own place takes its spot.
    render(<JobPills job={{ ...JOB, eligibility: "unknown" }} locale="en" />);
    expect(screen.getByText("Remote · Buenos Aires, Argentina")).toBeTruthy();
  });

  it("names the place for a hybrid or onsite job and eligibility for a remote one (Today.dc.html Company D)", () => {
    const hybrid = { ...JOB, work_mode: "hybrid", location: "Santiago" } as const;
    render(<JobPills job={hybrid} locale="en" country="CL" />);
    expect(screen.getByText("Hybrid · Santiago")).toBeTruthy();
    expect(cardCompanyLine(hybrid, "en")).toBe("Acme · Hybrid · Santiago");
    expect(cardCompanyLine({ ...hybrid, work_mode: "onsite" }, "en")).toBe("Acme · On-site · Santiago");
    expect(cardCompanyLine(JOB, "en")).toBe("Acme · Remote");
    expect(cardCompanyLine({ ...hybrid, location: "" }, "en")).toBe("Acme · Hybrid");
  });
});
