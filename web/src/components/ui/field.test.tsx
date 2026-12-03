import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { Field } from "./field";
import { Input } from "./input";

describe("Field", () => {
  it("makes its control reachable by label text", () => {
    render(
      <Field label="Full name">
        <Input />
      </Field>,
    );
    expect(screen.getByLabelText("Full name")).not.toBeNull();
  });

  it("associates a description via aria-describedby", () => {
    render(
      <Field label="Full name" description="As it appears on your ID.">
        <Input />
      </Field>,
    );
    const input = screen.getByLabelText("Full name");
    const describedBy = input.getAttribute("aria-describedby") ?? "";
    expect(describedBy).toContain(screen.getByText("As it appears on your ID.").id);
  });

  it("associates and announces an error", () => {
    render(
      <Field label="Full name" error="This field is required.">
        <Input />
      </Field>,
    );
    const input = screen.getByLabelText("Full name");
    const error = screen.getByRole("alert");
    expect(input.getAttribute("aria-describedby")).toContain(error.id);
    expect(input.getAttribute("aria-invalid")).toBe("true");
  });

  it("references the description before the error, in that stable order", () => {
    render(
      <Field label="Full name" description="As it appears on your ID." error="This field is required.">
        <Input />
      </Field>,
    );
    const input = screen.getByLabelText("Full name");
    const describedBy = input.getAttribute("aria-describedby") ?? "";
    const descriptionId = screen.getByText("As it appears on your ID.").id;
    const errorId = screen.getByRole("alert").id;
    expect(describedBy.indexOf(descriptionId)).toBeLessThan(describedBy.indexOf(errorId));
  });

  it("keeps a visually hidden label as the control's accessible name", () => {
    render(
      <Field label="Search" hideLabel>
        <Input />
      </Field>,
    );
    expect(screen.getByLabelText("Search")).not.toBeNull();
  });

  it("announces required to assistive technology, not just the visible marker", () => {
    render(
      <Field label="Full name" required>
        <Input />
      </Field>,
    );
    // Not getByLabelText("Full name"): the visible marker's text is part of
    // the label's textContent ("Full name *"), even though it is
    // aria-hidden. getByRole's accessible-name computation correctly
    // excludes aria-hidden descendants, which is the point of this test.
    const input = screen.getByRole("textbox", { name: "Full name" });
    expect(input.hasAttribute("required")).toBe(true);
    expect(input.getAttribute("aria-required")).toBe("true");
  });

  it("leaves required and aria-required unset when the field is optional", () => {
    render(
      <Field label="Full name">
        <Input />
      </Field>,
    );
    const input = screen.getByLabelText("Full name");
    expect(input.hasAttribute("required")).toBe(false);
    expect(input.hasAttribute("aria-required")).toBe(false);
  });
});
