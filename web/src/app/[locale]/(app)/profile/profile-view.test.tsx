process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { USER_PROFILE } from "@/lib/api-mock/fixtures/users";

import { ProfileView } from "./profile-view";

function renderProfile() {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <ProfileView locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  window.localStorage.clear();
});

describe("ProfileView (T093)", () => {
  it("shows what is already stored before any editing happens", async () => {
    renderProfile();
    const firstTitle = USER_PROFILE.target_titles?.[0];
    if (!firstTitle) throw new Error("fixture has no target title to assert against");
    expect(await screen.findByText(firstTitle)).toBeTruthy();
  });

  it("persists an edit and shows it without a reload", async () => {
    const user = userEvent.setup();
    renderProfile();
    await screen.findByRole("button", { name: /save profile/i });

    const yearsInput = screen.getByLabelText(/years of experience/i);
    await user.clear(yearsInput);
    await user.type(yearsInput, "9");
    await user.click(screen.getByRole("button", { name: /save profile/i }));

    await screen.findByText(/^saved\.$/i);
    expect((yearsInput as HTMLInputElement).value).toBe("9");
  });
});
