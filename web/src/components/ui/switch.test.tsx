import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";

import { Switch } from "./switch";
import { SwitchRow } from "./switch-row";

function ControlledSwitch(): React.ReactElement {
  const [checked, setChecked] = useState(false);
  return <Switch aria-label="Email notifications" checked={checked} onCheckedChange={setChecked} />;
}

function ControlledSwitchRow(): React.ReactElement {
  const [checked, setChecked] = useState(false);
  return (
    <SwitchRow
      label="Email notifications"
      description="Get a weekly digest."
      checked={checked}
      onCheckedChange={setChecked}
    />
  );
}

describe("Switch", () => {
  it("toggles by keyboard and exposes its state", async () => {
    const user = userEvent.setup();
    render(<ControlledSwitch />);

    const toggle = screen.getByRole("switch", { name: "Email notifications" });
    expect(toggle.getAttribute("aria-checked")).toBe("false");

    toggle.focus();
    await user.keyboard(" ");
    expect(toggle.getAttribute("aria-checked")).toBe("true");
  });
});

describe("SwitchRow", () => {
  it("is reachable by its label and exposes its description", () => {
    render(<ControlledSwitchRow />);
    const toggle = screen.getByRole("switch", { name: "Email notifications" });
    expect(toggle.getAttribute("aria-describedby")).not.toBeNull();
  });

  it("toggles when its label text is clicked", async () => {
    const user = userEvent.setup();
    render(<ControlledSwitchRow />);

    const toggle = screen.getByRole("switch", { name: "Email notifications" });
    expect(toggle.getAttribute("aria-checked")).toBe("false");

    await user.click(screen.getByText("Email notifications"));
    expect(toggle.getAttribute("aria-checked")).toBe("true");
  });
});
