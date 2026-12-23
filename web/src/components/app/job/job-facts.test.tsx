import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { components } from "@/types/api";

import { cardCompanyLine, companyLine, hasFacts, JobFactRows, JobPills, salaryLabel } from "./job-facts";

type Job = components["schemas"]["Job"];

const SOURCE = {
  name: "Acme",
  type: "ats",
  url: "https://example.org/1",
  attribution: "via Acme",
  retrieved_at: "2026-11-01T00:00:00Z",
} as const;
const SALARY = { min: 3000, max: 4000, currency: "USD", period: "month" } as const;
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

  describe("the 'From the posting' rows (v0-17)", () => {
    const FULL: Job = {
      ...JOB,
      seniority_from_title: true,
      posted_at: "2026-12-01T09:00:00Z",
      salary: { ...SALARY, basis: "gross" },
      hiring_model: { engagement: "contractor", eor: true, pay_currency: "USD" },
      languages: [
        { lang: "en", level: "C1", required: true },
        { lang: "es", required: false },
      ],
      skills_required: ["Go", "PostgreSQL", "AWS"],
      skills_nice_to_have: ["Terraform"],
      employment_type: "full_time",
    };

    /** The rows as "label|value" pairs, in document order. */
    function rows(job: Parameters<typeof JobFactRows>[0]["job"], locale: "en" | "es" | "pt" = "en"): string[] {
      const { container } = render(<JobFactRows job={job} locale={locale} />);
      return Array.from(container.querySelectorAll(":scope > div > div")).map((row) =>
        Array.from(row.children)
          .map((cell) => cell.textContent)
          .join("|"),
      );
    }

    it("draws every known row in the render's order with the suffixes", () => {
      expect(rows(FULL)).toEqual([
        "Location|Buenos Aires, Argentina",
        "Work mode|Remote",
        "Salary|USD 3,000–4,000 per month · gross (as published)",
        "Hiring model|Contractor through an employer of record · paid in USD",
        "Languages|English C1 required",
        "Seniority|senior (from title)",
        "Required skills|Go, PostgreSQL, AWS",
        "Posted|Dec 1, 2026",
      ]);
    });

    it("the detail row spells the period out like the render ('per month'); the card pill keeps '/mo'", () => {
      const row = rows(FULL).find((r) => r.startsWith("Salary|")) ?? "";
      expect(row).toContain("per month");
      expect(row).not.toContain("/mo");
      expect(salaryLabel(SALARY, "en")).toBe("USD 3,000–4,000/mo");
      expect(salaryLabel(SALARY, "en", { longPeriod: true })).toBe("USD 3,000–4,000 per month");
      expect(salaryLabel({ ...SALARY, period: "year" }, "es", { longPeriod: true })).toBe("USD 3000–4000 al año");
      expect(salaryLabel({ ...SALARY, period: "hour" }, "pt", { longPeriod: true })).toBe("USD 3.000–4.000 por hora");
      expect(salaryLabel({ ...SALARY, period: "unknown" }, "en", { longPeriod: true })).toBe("USD 3,000–4,000");
    });

    it("adds the net suffix, and nothing for an unknown basis or an origin that is not a title rule", () => {
      expect(rows({ ...FULL, salary: { ...SALARY, basis: "net" } })).toContain(
        "Salary|USD 3,000–4,000 per month · net (as published)",
      );
      const { unmount } = render(
        <JobFactRows
          job={{ ...FULL, salary: { ...SALARY, basis: "unknown" }, seniority_from_title: false }}
          locale="en"
        />,
      );
      expect(screen.getByText("USD 3,000–4,000 per month")).toBeTruthy();
      expect(screen.getByText("senior")).toBeTruthy();
      unmount();
    });

    it("hides every row whose value is unknown", () => {
      const unknown: Job = {
        ...JOB,
        hiring_model: { engagement: "unknown", eor: false, pay_currency: "unknown" },
        languages: [{ lang: "es", required: false }],
        skills_required: [],
        skills_nice_to_have: ["Terraform"],
        employment_type: "unknown",
      };
      expect(rows(unknown)).toEqual([
        "Location|Buenos Aires, Argentina",
        "Work mode|Remote",
        "Salary|USD 3,000–4,000 per month",
        "Seniority|senior",
      ]);
    });

    it("shows only the known parts of the hiring model, never a guessed engagement", () => {
      const model = (engagement: string, eor: boolean, pay_currency: string) =>
        rows({ ...JOB, hiring_model: { engagement, eor, pay_currency } } as never).find((r) => r.startsWith("Hiring"));
      expect(model("unknown", true, "USD")).toBe("Hiring model|Through an employer of record · paid in USD");
      expect(model("employee", false, "unknown")).toBe("Hiring model|Employee");
      expect(model("unknown", false, "EUR")).toBe("Hiring model|Paid in EUR");
      expect(model("contractor", false, "USD")).toBe("Hiring model|Contractor · paid in USD");
    });

    it("lists required languages only, with and without a level", () => {
      const langs = (languages: unknown) => rows({ ...JOB, languages } as never).find((r) => r.startsWith("Languages"));
      expect(
        langs([
          { lang: "en", required: true },
          { lang: "pt", level: "B2", required: true },
        ]),
      ).toBe("Languages|English required, Portuguese B2 required");
    });

    it("reads in the page locale: labels, phrases, language names and the date", () => {
      const es = rows(FULL, "es");
      expect(es.map((r) => r.split("|")[0])).toEqual([
        "Ubicación",
        "Modalidad",
        "Salario",
        "Contratación",
        "Idiomas",
        "Nivel",
        "Habilidades requeridas",
        "Publicada",
      ]);
      expect(es).toContain("Contratación|Contratista a través de un Employer of Record (EOR) · pago en USD");
      expect(es).toContain("Idiomas|Inglés C1 obligatorio");
      expect(es).toContain("Nivel|senior (por el título)");
      expect(es.find((r) => r.startsWith("Salario"))).toMatch(/ · bruto \(según la oferta\)$/);
      expect(es).toContain("Publicada|1 dic 2026");
      const pt = rows(FULL, "pt");
      expect(pt).toContain("Idiomas|Inglês C1 obrigatório");
      expect(pt).toContain(
        "Contratação|Prestador de serviços (PJ) por meio de um Employer of Record (EOR) · pagamento em USD",
      );
      expect(pt).toContain("Nível|senior (pelo título)");
      expect(pt.find((r) => r.startsWith("Salário"))).toMatch(/ · bruto \(conforme a vaga\)$/);
      expect(pt).toContain("Publicada|1 de dez. de 2026");
    });

    it("counts the posting's own facts when deciding whether the card exists", () => {
      expect(hasFacts({ id: JOB.id, title: "x", company: "A", source: SOURCE })).toBe(false);
      expect(hasFacts({ id: JOB.id, title: "x", company: "A", source: SOURCE, skills_required: ["Go"] })).toBe(true);
    });

    it("never renders nice-to-have skills or employment type as a row", () => {
      const { container } = render(<JobFactRows job={FULL} locale="en" />);
      expect(within(container).queryByText("Terraform")).toBeNull();
      expect(within(container).queryByText(/full.time/i)).toBeNull();
    });

    describe("the converted line (v1-59: maintainer-approved 2026-12-23, no render shows it)", () => {
      const converted = (extra: object = {}): Job => ({
        ...FULL,
        salary: {
          ...SALARY,
          basis: "gross",
          converted: { currency: "BRL", min: 16500, max: 22000, period: "month", rate_date: "2026-12-22", ...extra },
        },
      });
      /** The salary row's value; its label is the third row's ("Location", "Work mode", then the salary). */
      const line = (job: Job, locale: "en" | "es" | "pt" = "en"): string => rows(job, locale)[2]?.split("|")[1] ?? "";

      it("adds one muted line under the published salary, in the same row", () => {
        const { container } = render(<JobFactRows job={converted()} locale="en" />);
        const note = screen.getByText("≈ BRL 16,500–22,000 per month · ECB rate of Dec 22, 2026");
        expect(note.className).toContain("text-muted");
        expect(note.closest("div")).toBe(screen.getByText("Salary").parentElement);
        expect(container.textContent).toContain("USD 3,000–4,000 per month · gross (as published)");
      });

      it("shows one number for a single bound, and no period words for an unknown period", () => {
        expect(line(converted({ max: undefined }))).toContain(
          "≈ BRL 16,500 per month · ECB rate of Dec\u00a022,\u00a02026",
        );
        expect(line(converted({ min: null, max: 22000 }))).toContain("≈ BRL 22,000 per month");
        expect(line(converted({ period: "unknown" }))).toContain("≈ BRL 16,500–22,000 · ECB rate of");
      });

      it("is in the page locale, numbers and date included", () => {
        expect(line(converted(), "es")).toContain("≈ BRL 16.500–22.000 al mes · tipo de cambio del BCE del");
        expect(line(converted(), "pt")).toContain("≈ BRL 16.500–22.000 por mês · taxa do BCE de");
      });

      it("never splits the rate date: its spaces are non-breaking, in every locale", () => {
        for (const locale of ["en", "es", "pt"] as const) {
          const [, date = ""] = line(converted(), locale).split(/BCE del |ECB rate of |BCE de /);
          expect(date.length, locale).toBeGreaterThan(6);
          expect(date, locale).not.toMatch(/ /);
          expect(date, locale).toMatch(/\u00a0/);
        }
      });

      it("is absent without `converted`, with a null one, or when the job has no salary", () => {
        const withoutSalary: Job = { ...FULL };
        delete withoutSalary.salary;
        expect(line(FULL)).not.toContain("≈");
        expect(line({ ...FULL, salary: { ...SALARY, converted: null } })).not.toContain("≈");
        expect(rows(withoutSalary).join("\n")).not.toContain("≈");
      });
    });
  });
});
