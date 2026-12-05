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

// No v0 page draws a Switch (Settings' Email card is out of v0; Profile and Applications draw checkboxes), so these
// stand where the browser specs for it were: toggling with a click and the drawn size and tap area of Settings.dc.html
// `input#dig` (40 x 22, grown to 44 px high by an invisible ::after).
describe("Switch drawing", () => {
  it("toggles with a click", async () => {
    const user = userEvent.setup();
    render(<ControlledSwitch />);
    const toggle = screen.getByRole("switch", { name: "Email notifications" });
    await user.click(toggle);
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    await user.click(toggle);
    expect(toggle.getAttribute("aria-checked")).toBe("false");
  });

  it("is drawn 40 x 22 with a 44 px tap area around it", () => {
    render(<ControlledSwitch />);
    const classes = screen.getByRole("switch", { name: "Email notifications" }).className.split(/\s+/);
    expect(classes).toEqual(expect.arrayContaining(["h-[22px]", "w-10", "after:-inset-y-[11px]", "after:-inset-x-1"]));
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
