import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { JobDiscardDialog } from "./discard-dialog";

function renderDialog(onConfirm = vi.fn(), onOpenChange = vi.fn()) {
  render(
    <JobDiscardDialog
      open
      onOpenChange={onOpenChange}
      title="Senior Backend Engineer"
      company="Company A"
      locale="en"
      onConfirm={onConfirm}
    />,
  );
  return { onConfirm, onOpenChange };
}

describe("JobDiscardDialog (DiscardDialog.dc.html)", () => {
  it("is a named dialog with the question, a Close button, Cancel and Discard", () => {
    renderDialog();
    expect(screen.getByRole("dialog", { name: "Discard this job" })).toBeTruthy();
    expect(
      screen.getByText(
        "Why are you discarding Senior Backend Engineer at Company A? Your answer tunes your ranking. It will not come back.",
      ),
    ).toBeTruthy();
    for (const name of ["Close", "Cancel", "Discard"]) {
      expect(screen.getByRole("button", { name })).toBeTruthy();
    }
  });

  it("does not confirm without a reason: it shows the error, flags the group and focuses the first radio (v0-33)", async () => {
    const user = userEvent.setup();
    const { onConfirm, onOpenChange } = renderDialog();
    const group = screen.getByRole("group", { name: "Reason" });
    expect(group.getAttribute("aria-invalid")).toBeNull();
    expect(screen.queryByText("Choose a reason")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Discard" }));

    expect(onConfirm).not.toHaveBeenCalled();
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
    const error = screen.getByText("Choose a reason");
    expect(error.className).toContain("text-danger");
    expect(group.getAttribute("aria-invalid")).toBe("true");
    expect(group.getAttribute("aria-describedby")).toBe(error.id);
    expect(document.activeElement).toBe(screen.getAllByRole("radio")[0]);
  });

  it("clears the error when a reason is chosen, then confirms with it and closes", async () => {
    const user = userEvent.setup();
    const { onConfirm, onOpenChange } = renderDialog();
    await user.click(screen.getByRole("button", { name: "Discard" }));
    await user.click(screen.getByRole("radio", { name: "Not my role" }));
    expect(screen.queryByText("Choose a reason")).toBeNull();
    expect(screen.getByRole("group", { name: "Reason" }).getAttribute("aria-invalid")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Discard" }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(onConfirm).toHaveBeenCalledWith("role");
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("offers the eight reasons with none pre-selected, and confirms with the chosen key", async () => {
    const user = userEvent.setup();
    const { onConfirm } = renderDialog();
    const radios = screen.getAllByRole<HTMLInputElement>("radio");
    expect(radios).toHaveLength(8);
    expect(radios.some((radio) => radio.checked)).toBe(false);
    await user.click(screen.getByRole("radio", { name: "Salary too low" }));
    await user.click(screen.getByRole("button", { name: "Discard" }));
    expect(onConfirm).toHaveBeenCalledWith("salary");
  });

  it("Cancel, Close and Escape close it without confirming", async () => {
    const user = userEvent.setup();
    const { onConfirm, onOpenChange } = renderDialog();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(screen.getByRole("button", { name: "Close" }));
    await user.keyboard("{Escape}");
    expect(onOpenChange).toHaveBeenCalledTimes(3);
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it("is a 480 px card on desktop and full screen on a phone (the primitive's own classes)", () => {
    renderDialog();
    const panel = screen.getByRole("dialog");
    expect(panel.className).toContain("min-[641px]:max-w-[480px]!");
    expect(panel.className).toContain("fixed inset-0");
  });

  it("sets the question at 14 px (the primitive's 15 px default is overridden)", () => {
    renderDialog();
    expect(screen.getByText(/It will not come back/).className).toContain("text-[14px]!");
  });

  it("makes Cancel and Discard 48 px high, radius 12", () => {
    renderDialog();
    for (const name of ["Cancel", "Discard"]) {
      const button = screen.getByRole("button", { name });
      expect(button.className).toContain("min-h-12");
      expect(button.className).toContain("rounded-xl");
    }
  });
});
