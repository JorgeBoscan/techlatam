import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";

import { TagInput } from "./tag-input";

// Touch-target size (remove buttons must be >= 44px on phones, NFR-003) is
// not asserted here: jsdom has no layout engine, so a size assertion would
// be meaningless. That check belongs to WP02's Playwright helper.

function removeLabel(value: string): string {
  return `Remove ${value}`;
}

function duplicateMessage(value: string): string {
  return `"${value}" is already added.`;
}

function capMessage(max: number): string {
  return `You can add up to ${String(max)} values.`;
}

function lengthMessage(max: number): string {
  return `Values are limited to ${String(max)} characters.`;
}

function ControlledTagInput(props: Readonly<{ maxItems?: number; maxLength?: number }>): React.ReactElement {
  const [value, setValue] = useState<string[]>([]);
  return (
    <TagInput
      label="Languages"
      value={value}
      onChange={setValue}
      removeLabel={removeLabel}
      duplicateMessage={duplicateMessage}
      capMessage={capMessage}
      lengthMessage={lengthMessage}
      maxItems={props.maxItems}
      maxLength={props.maxLength}
    />
  );
}

describe("TagInput", () => {
  it("adds a value on Enter and clears the draft", async () => {
    const user = userEvent.setup();
    render(<ControlledTagInput />);

    const input = screen.getByLabelText<HTMLInputElement>("Languages");
    await user.type(input, "Go{Enter}");

    expect(screen.getByText("Go")).not.toBeNull();
    expect(input.value).toBe("");
  });

  it("adds a value on comma", async () => {
    const user = userEvent.setup();
    render(<ControlledTagInput />);

    const input = screen.getByLabelText<HTMLInputElement>("Languages");
    await user.type(input, "Rust,");

    expect(screen.getByText("Rust")).not.toBeNull();
    expect(input.value).toBe("");
  });

  it("adds every value from a pasted comma-separated list, even with no trailing comma", async () => {
    const user = userEvent.setup();
    render(<ControlledTagInput />);

    const input = screen.getByLabelText<HTMLInputElement>("Languages");
    await user.click(input);
    await user.paste("go, rust, elixir");

    expect(screen.getByText("go")).not.toBeNull();
    expect(screen.getByText("rust")).not.toBeNull();
    expect(screen.getByText("elixir")).not.toBeNull();
    expect(input.value).toBe("");
  });

  it("removes a value individually, by keyboard, and names the value in its remove control", async () => {
    const user = userEvent.setup();
    render(<ControlledTagInput />);

    const input = screen.getByLabelText<HTMLInputElement>("Languages");
    await user.type(input, "Go{Enter}Rust{Enter}");

    const removeGo = screen.getByRole("button", { name: "Remove Go" });
    removeGo.focus();
    await user.keyboard("{Enter}");

    expect(screen.queryByText("Go")).toBeNull();
    expect(screen.getByText("Rust")).not.toBeNull();
  });

  it("removes the last value on Backspace in an empty input, but that is not the only removal route", async () => {
    const user = userEvent.setup();
    render(<ControlledTagInput />);

    const input = screen.getByLabelText<HTMLInputElement>("Languages");
    await user.type(input, "Go{Enter}");
    expect(screen.getByText("Go")).not.toBeNull();

    await user.type(input, "{Backspace}");
    expect(screen.queryByText("Go")).toBeNull();
  });

  it("rejects a duplicate with visible feedback instead of silently", async () => {
    const user = userEvent.setup();
    render(<ControlledTagInput />);

    const input = screen.getByLabelText<HTMLInputElement>("Languages");
    await user.type(input, "Go{Enter}");
    await user.type(input, "Go{Enter}");

    expect(screen.getAllByText("Go")).toHaveLength(1);
    expect(screen.getByRole("status").textContent).toBe('"Go" is already added.');
  });

  it("enforces the cap and explains why when it is reached", async () => {
    const user = userEvent.setup();
    render(<ControlledTagInput maxItems={1} />);

    const input = screen.getByLabelText<HTMLInputElement>("Languages");
    await user.type(input, "Go{Enter}");
    await user.type(input, "Rust{Enter}");

    expect(screen.queryByText("Rust")).toBeNull();
    expect(screen.getByRole("status").textContent).toBe("You can add up to 1 values.");
  });

  it("truncates a value longer than maxLength and explains it, instead of truncating silently", async () => {
    const user = userEvent.setup();
    render(<ControlledTagInput maxLength={4} />);

    const input = screen.getByLabelText<HTMLInputElement>("Languages");
    await user.type(input, "JavaScript{Enter}");

    expect(screen.getByText("Java")).not.toBeNull();
    expect(screen.getByRole("status").textContent).toBe("Values are limited to 4 characters.");
  });

  it("references its feedback element via aria-describedby", () => {
    render(<ControlledTagInput />);
    const input = screen.getByLabelText<HTMLInputElement>("Languages");
    const feedback = screen.getByRole("status");
    expect(input.getAttribute("aria-describedby")).toContain(feedback.id);
  });

  it("does not add on Enter while an IME composition is in progress", async () => {
    render(<ControlledTagInput />);
    const input = screen.getByLabelText<HTMLInputElement>("Languages");

    input.focus();
    await userEvent.type(input, "ねこ");
    input.dispatchEvent(new CompositionEvent("compositionstart"));
    input.dispatchEvent(
      new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true, isComposing: true }),
    );

    expect(screen.queryByText("ねこ")).toBeNull();
  });
});
