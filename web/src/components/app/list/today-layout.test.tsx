process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type * as Navigation from "next/navigation";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { NoNewMatches } from "./empty-states/no-new-matches";
import { JobList } from "./job-list";
import { stubViewport } from "./stub-viewport";
import { DEFAULT_TODAY_STATE, type TodayState } from "./types";

// JobList redirects an incomplete profile with the router; these accounts are complete, so it is never called.
vi.mock("next/navigation", async (importOriginal) => ({
  ...(await importOriginal<typeof Navigation>()),
  useRouter: () => ({ replace: vi.fn() }),
}));

class FakeIntersectionObserver {
  observe(): void {
    /* no-op */
  }
  disconnect(): void {
    /* no-op */
  }
}

/** The real list, with the state held in React so a click on a filter or a tab changes what the list reads. */
function StatefulList(): React.ReactElement {
  const [state, setState] = useState<TodayState>(DEFAULT_TODAY_STATE);
  return (
    <JobList
      locale="en"
      listState={{
        state,
        setTab: (tab) => {
          setState((prev) => ({ ...prev, tab }));
        },
        setSort: (sort) => {
          setState((prev) => ({ ...prev, sort }));
        },
        setFilters: (filters) => {
          setState((prev) => ({ ...prev, filters }));
        },
      }}
    />
  );
}

function renderList(phone: boolean) {
  stubViewport(phone);
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <StatefulList />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

async function loaded(): Promise<void> {
  await waitFor(() => {
    expect(screen.getAllByRole("article").length).toBeGreaterThan(0);
  });
}

// Lighthouse `aria-valid-attr-value`: a tab's `aria-controls` must name an element that exists. Radix mounts only the
// active panel, so only the selected tab may carry `aria-controls`.
describe.each([
  ["desktop", false],
  ["phone", true],
])("Today's tabs control a real tabpanel (%s)", (_name, phone) => {
  it("every tab's aria-controls resolves in every tab state, and the list is inside the labelled panel", async () => {
    const user = userEvent.setup();
    renderList(phone);
    await loaded();

    const checkState = (): void => {
      const tabs = screen.getAllByRole("tab");
      expect(tabs).toHaveLength(3);
      for (const tab of tabs) {
        const controls = tab.getAttribute("aria-controls");
        if (controls !== null) {
          expect(document.getElementById(controls), `${tab.textContent} aria-controls ${controls}`).not.toBeNull();
        }
      }
      const selected = screen.getByRole("tab", { selected: true });
      const panel = screen.getByRole("tabpanel");
      expect(document.getElementById(selected.getAttribute("aria-controls") ?? "")).toBe(panel);
      expect(panel.getAttribute("aria-labelledby")).toBe(selected.id);
    };

    checkState();
    expect(within(screen.getByRole("tabpanel")).getAllByRole("article").length).toBeGreaterThan(0);

    for (const name of [/^Saved/, phone ? /^All$/ : /^All matches/, /^New/]) {
      await user.click(screen.getByRole("tab", { name }));
      await waitFor(() => {
        expect(screen.getByRole("tab", { name }).getAttribute("aria-selected")).toBe("true");
      });
      checkState();
    }
  });
});

describe("Today, desktop (Today.dc.html tl-only-d)", () => {
  it("shows the filters aside with the design's five fieldsets, the salary fieldset and Reset filters", async () => {
    renderList(false);
    await loaded();

    const aside = screen.getByRole("complementary", { name: "Filters" });
    const legends = within(aside)
      .getAllByRole("group")
      .map((group) => group.querySelector("legend")?.textContent);
    expect(legends).toEqual([
      "Work mode",
      "Role family",
      "Seniority",
      "Employment type",
      "Languages required",
      "Salary",
    ]);
    expect(within(aside).getByRole("heading", { name: "Filters", level: 2 })).toBeTruthy();
    expect(within(aside).getByRole("button", { name: "Reset filters" })).toBeTruthy();
    // The design's option lists: DevOps / SRE and Lead / Staff are there, Junior is not.
    expect(within(aside).getByRole("checkbox", { name: "DevOps / SRE" })).toBeTruthy();
    expect(within(aside).getByRole("checkbox", { name: "Lead / Staff" })).toBeTruthy();
    expect(within(aside).queryByRole("checkbox", { name: "Junior" })).toBeNull();
  });

  it("has the three pill tabs, Sort with its label, and no Filters button or dialog", async () => {
    renderList(false);
    await loaded();

    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual([
      expect.stringMatching(/^New \(\d+\)$/),
      expect.stringMatching(/^Saved \(\d+\)$/),
      "All matches",
    ]);
    // The summary line under the title, from the list response (Today.dc.html).
    expect(screen.getByText(/^\d+ new jobs for you · updated .+ · eligibility checked for Colombia$/)).toBeTruthy();
    expect(screen.getByRole("tab", { name: /^New/ }).getAttribute("aria-selected")).toBe("true");
    expect(screen.getByLabelText("Sort")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Filters/ })).toBeNull();
  });

  it("applies a filter, and Reset filters clears it", async () => {
    const user = userEvent.setup();
    renderList(false);
    await loaded();
    const before = screen.getAllByRole("article").length;

    const aside = screen.getByRole("complementary", { name: "Filters" });
    await user.click(within(aside).getByRole("checkbox", { name: "Remote" }));
    await waitFor(() => {
      expect(screen.getAllByRole("article").length).toBeLessThan(before);
    });
    expect(within(aside).getByRole<HTMLInputElement>("checkbox", { name: "Remote" }).checked).toBe(true);

    await user.click(within(aside).getByRole("button", { name: "Reset filters" }));
    await waitFor(() => {
      expect(screen.getAllByRole("article")).toHaveLength(before);
    });
    expect(within(aside).getByRole<HTMLInputElement>("checkbox", { name: "Remote" }).checked).toBe(false);
  });

  it("'Only jobs whose languages I have' filters by the profile's languages (en and es, not pt)", async () => {
    const user = userEvent.setup();
    renderList(false);
    await loaded();
    const titles = (): string[] => screen.getAllByRole("article").map((card) => card.textContent);
    const before = titles();

    const box = screen.getByRole<HTMLInputElement>("checkbox", { name: "Only jobs whose languages I have" });
    await user.click(box);
    await waitFor(() => {
      expect(titles()).not.toEqual(before);
    });
    expect(box.checked).toBe(true);

    await user.click(box);
    await waitFor(() => {
      expect(titles()).toEqual(before);
    });
  });

  it("sort changes the order of the list", async () => {
    const user = userEvent.setup();
    renderList(false);
    await loaded();
    const first = (): string | undefined => screen.getAllByRole("article")[0]?.textContent;
    const bestMatch = first();

    await user.selectOptions(screen.getByLabelText("Sort"), "newest");
    await waitFor(() => {
      expect(first()).not.toBe(bestMatch);
    });
  });
});

describe("Today, phone (Today.dc.html tl-only-p)", () => {
  it("has the segmented tabs (New, Saved, All), a Filters button and Sort with its label off screen, and no aside", async () => {
    renderList(true);
    await loaded();

    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual(["New", "Saved", "All"]);
    expect(screen.getByRole("button", { name: "Filters" })).toBeTruthy();
    expect(screen.getByLabelText("Sort").tagName).toBe("SELECT");
    expect(screen.queryByRole("complementary")).toBeNull();
    expect(screen.getByRole("heading", { name: "Today", level: 1 }).className).toContain("text-[28px]");
  });

  it("opens the filters in a dialog, shows the active count, and closes it again", async () => {
    const user = userEvent.setup();
    renderList(true);
    await loaded();

    await user.click(screen.getByRole("button", { name: "Filters" }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByRole("heading", { name: "Filters" })).toBeTruthy();
    await user.click(within(dialog).getByRole("checkbox", { name: "Remote" }));
    await user.click(within(dialog).getByRole("button", { name: "Show results" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(screen.getByRole("button", { name: "Filters (1)" })).toBeTruthy();

    await user.click(screen.getByRole("button", { name: "Filters (1)" }));
    await user.click(screen.getByRole("button", { name: "Close filters" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });

  it("mounts only the phone card: no Open posting link, icon actions", async () => {
    renderList(true);
    await loaded();
    expect(screen.queryByRole("link", { name: /open (the )?posting/i })).toBeNull();
    expect(screen.getAllByRole("button", { name: /^Save /i })).toHaveLength(screen.getAllByRole("article").length);
  });
});

describe("NoNewMatches (TodayEmpty.dc.html, State: no new matches today)", () => {
  it("shows the title, the three hints and the two buttons; See all matches switches tab", async () => {
    const user = userEvent.setup();
    const seeAll = vi.fn();
    render(<NoNewMatches locale="en" onSeeAll={seeAll} />);

    expect(screen.getByRole("heading", { name: "Nothing new for you today", level: 2 })).toBeTruthy();
    expect(screen.getAllByRole("listitem").map((item) => item.textContent)).toEqual([
      "Include hybrid jobs in your city",
      "Allow contractor roles",
      "Lower the minimum salary or include jobs without a published salary",
    ]);
    expect(screen.getByRole("link", { name: "Edit preferences" }).getAttribute("href")).toBe("/en/profile");
    await user.click(screen.getByRole("button", { name: "See all matches" }));
    expect(seeAll).toHaveBeenCalledOnce();
  });
});

describe("the add-a-job entry points (Today.dc.html, F18)", () => {
  it("desktop: the secondary button links to the dialog and sits on the line under the summary, with Sort", async () => {
    renderList(false);
    await loaded();

    const button = screen.getByRole("link", { name: "+ Add a job from anywhere" });
    expect(button.getAttribute("href")).toBe("/en/add-job?from=today");
    expect(button.className).toContain("min-h-12");
    expect(button.previousElementSibling?.contains(screen.getByRole("combobox", { name: "Sort" }))).toBe(true);
  });

  it('phone: the compact "+ Add job" link is named "Add a job from anywhere" and shares the title\'s row', async () => {
    renderList(true);
    await loaded();

    const link = screen.getByRole("link", { name: "Add a job from anywhere" });
    expect(link.textContent).toBe("+ Add job");
    expect(link.getAttribute("href")).toBe("/en/add-job?from=today");
    // The row holds the title block (h1 and the short summary line) and the link, as Today.dc.html draws it.
    expect(link.parentElement).toBe(screen.getByRole("heading", { level: 1 }).parentElement?.parentElement);
  });

  // Today.dc.html:57-58 (v0-42, FR-014): the link to the monthly AI run, with a populated list and never on an empty state.
  it("desktop: the AI ranking link ends the tab row, pushed right (margin-left: auto)", async () => {
    renderList(false);
    await loaded();

    const link = screen.getByRole("link", { name: "See this month's AI ranking" });
    expect(link.getAttribute("href")).toBe("/en/ai-run");
    expect(link.className).toContain("ml-auto");
    expect(link.parentElement?.contains(screen.getByRole("tablist"))).toBe(true);
    expect(link.previousElementSibling).toBe(screen.getByRole("tablist"));
  });

  it("phone: the AI ranking link is centred under the list", async () => {
    renderList(true);
    await loaded();

    const link = screen.getByRole("link", { name: "See this month's AI ranking" });
    expect(link.className).toContain("justify-center");
    const articles = screen.getAllByRole("article");
    const lastCard = articles[articles.length - 1];
    expect(lastCard?.compareDocumentPosition(link)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  });

  it("is not drawn on an empty state (TodayEmpty has no such link)", async () => {
    setMockRole("admin");
    renderList(false);
    await screen.findByRole("heading", { name: "Today" });
    await waitFor(() => {
      expect(screen.queryAllByRole("article")).toHaveLength(0);
      expect(screen.queryByText("Loading…")).toBeNull();
    });
    expect(screen.queryByRole("link", { name: /AI ranking/i })).toBeNull();
  });
});
