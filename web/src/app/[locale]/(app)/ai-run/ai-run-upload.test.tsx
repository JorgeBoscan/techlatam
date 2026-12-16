import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { ConsentCard } from "./ai-run-upload";

const processor = { maker: "Acme", hosts: [{ name: "Host" }], retention_copy: "none" };

function renderCard(over: { given: boolean; pending: boolean }) {
  render(
    <ConsentCard
      locale="en"
      processor={processor}
      grantedAt={over.given ? "2026-12-10T12:00:00Z" : undefined}
      failed={false}
      onGrant={vi.fn()}
      {...over}
    />,
  );
  const box = screen.getByRole("checkbox");
  return { box: box as HTMLInputElement, row: box.closest("label")?.classList };
}

// jsdom does no layout, so the row's Tailwind height class is the check (AIRun.dc.html:45: 36 px once given).
describe("ConsentCard row height", () => {
  it("is the render's 36 px row once consent is given, with the box ticked and disabled", () => {
    const { box, row } = renderCard({ given: true, pending: false });
    expect(row?.contains("min-h-9")).toBe(true);
    expect(row?.contains("min-h-11")).toBe(false);
    expect(box.checked).toBe(true);
    expect(box.disabled).toBe(true);
  });

  it("keeps the 44 px touch-target row while the box can be ticked", () => {
    const { box, row } = renderCard({ given: false, pending: false });
    expect(row?.contains("min-h-11")).toBe(true);
    expect(row?.contains("min-h-9")).toBe(false);
    expect(box.disabled).toBe(false);
    expect(box.checked).toBe(false);
  });

  it("keeps the 44 px row while the grant is pending", () => {
    const { row } = renderCard({ given: false, pending: true });
    expect(row?.contains("min-h-11")).toBe(true);
  });
});
