import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { TabsContent, TabsList, TabsRoot, TabsTrigger } from "./tabs";

function ExampleTabs(): React.ReactElement {
  return (
    <TabsRoot defaultValue="today">
      <TabsList aria-label="Example tabs">
        <TabsTrigger value="today">Today</TabsTrigger>
        <TabsTrigger value="applications">Applications</TabsTrigger>
      </TabsList>
      <TabsContent value="today">Today content</TabsContent>
      <TabsContent value="applications">Applications content</TabsContent>
    </TabsRoot>
  );
}

describe("Tabs", () => {
  it("selects the first tab by default and shows its content", () => {
    render(<ExampleTabs />);
    expect(screen.getByRole("tab", { name: "Today" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.getByText("Today content")).not.toBeNull();
  });

  it("moves selection with arrow keys and switches content", async () => {
    const user = userEvent.setup();
    render(<ExampleTabs />);

    screen.getByRole("tab", { name: "Today" }).focus();
    await user.keyboard("{ArrowRight}");

    const applicationsTab = screen.getByRole("tab", { name: "Applications" });
    expect(document.activeElement).toBe(applicationsTab);
    expect(applicationsTab.getAttribute("aria-selected")).toBe("true");
    expect(screen.getByText("Applications content")).not.toBeNull();
    expect(screen.queryByText("Today content")).toBeNull();
  });
});
