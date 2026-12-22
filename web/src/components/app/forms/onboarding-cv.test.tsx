process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, type MockInstance, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";
import { type AiRunScenario, setMockAiRunScenario, setMockCvReadRefusal } from "@/lib/api-mock/ai-run";
import { contactStore } from "@/lib/contact-store";

import { ProfileForm } from "./profile-form";

// The onboarding "Upload your CV" card (v1-49): its states, its refusal mapping, and what it keeps and when. The API is
// the stand-in (api-mock/ai-run.ts), which answers the way the real routes do.

const pushMock = vi.fn();
const replaceMock = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock, replace: replaceMock }),
  usePathname: () => "/en/onboarding",
  useSearchParams: () => new URLSearchParams("method=upload"),
}));

let requests: MockInstance<typeof apiClient.request>;
let saveContact: MockInstance<ReturnType<typeof contactStore>["save"]>;

function renderForm(scenario: AiRunScenario = "available") {
  setMockAiRunScenario(scenario);
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <ProfileForm locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin"); // the blank account: no profile, no preferences
  pushMock.mockClear();
  replaceMock.mockClear();
  requests = vi.spyOn(apiClient, "request");
  saveContact = vi.spyOn(contactStore(), "save").mockResolvedValue(undefined);
});

afterEach(() => {
  vi.restoreAllMocks();
  setMockCvReadRefusal(undefined);
});

const cv = (name = "cv.pdf") => new File(["%PDF stand-in"], name, { type: "application/pdf" });
const card = () => screen.getByTestId("onboarding-cv");
const calls = (path: string) => requests.mock.calls.filter(([p]) => p === path);

/** Chooses `file` and presses "Read my CV". */
async function readFile(user: ReturnType<typeof userEvent.setup>, file = cv()): Promise<void> {
  await user.upload(await screen.findByLabelText(/Choose your CV/), file);
  await user.click(screen.getByRole("button", { name: "Read my CV" }));
}

describe("the option and the consent (FR-001, FR-002, FR-003)", () => {
  it("opens the card under the options; the consent box is never pre-ticked and Continue waits for it", async () => {
    const user = userEvent.setup();
    renderForm("fresh");

    const option = screen.getByRole<HTMLInputElement>("radio", { name: "Upload CV" });
    expect(option.disabled).toBe(false);
    expect(option.checked).toBe(true);

    expect(await within(card()).findByRole("heading", { name: "First, your consent" })).toBeTruthy();
    const box = within(card()).getByRole<HTMLInputElement>("checkbox");
    const next = within(card()).getByRole<HTMLButtonElement>("button", { name: "Continue" });
    expect(box.checked).toBe(false);
    expect(next.disabled).toBe(true);

    await user.click(box);
    expect(next.disabled).toBe(false);
    expect(calls("/v1/ai-run/consent")).toHaveLength(0);
  });

  it("records the consent on Continue and goes on to the file, with the Privacy center line", async () => {
    const user = userEvent.setup();
    renderForm("fresh");
    await user.click(await within(card()).findByRole("checkbox"));
    await user.click(within(card()).getByRole("button", { name: "Continue" }));

    expect(await within(card()).findByRole("button", { name: "Read my CV" })).toBeTruthy();
    expect(calls("/v1/ai-run/consent")).toHaveLength(1);
    expect(within(card()).getByText("PDF, Word (.docx) or TXT · up to 5 MB")).toBeTruthy();
    expect(within(card()).getByRole("link", { name: "Privacy center" }).getAttribute("href")).toBe(
      "/en/privacy-center",
    );
  });

  it("opens at the file when the consent is current", async () => {
    renderForm("available");
    expect(await within(card()).findByRole("button", { name: "Read my CV" })).toBeTruthy();
    expect(within(card()).queryByRole("checkbox")).toBeNull();
  });

  it("declining goes back to the short form and sends no read", async () => {
    const user = userEvent.setup();
    renderForm("fresh");
    await user.click(await within(card()).findByRole("button", { name: "No thanks, use another way" }));

    expect(replaceMock).toHaveBeenCalledWith(expect.stringContaining("method=form"));
    expect(calls("/v1/ai-run/cv")).toHaveLength(0);
    expect(calls("/v1/ai-run/consent")).toHaveLength(0);
  });

  it("shows one neutral paused card before any read when AI is paused, and 'Fill the form instead' leaves it", async () => {
    const user = userEvent.setup();
    renderForm("paused");

    const paused = await within(card()).findByText("CV reading is paused right now");
    expect(paused.closest("[role=alert]")).toBeNull();
    expect(
      within(card()).getByText(/You can still fill the form, paste a profile or connect your AI assistant/),
    ).toBeTruthy();
    expect(screen.queryByText("Paused this month")).toBeNull();

    await user.click(within(card()).getByRole("button", { name: "Fill the form instead" }));
    expect(replaceMock).toHaveBeenCalledWith(expect.stringContaining("method=form"));
  });
});

describe("a read, Continue and what is kept (FR-005, FR-009, FR-010)", () => {
  it("reads once with save=false, fills the fields, keeps nothing, then Continue saves and only then keeps the contact", async () => {
    const user = userEvent.setup();
    renderForm();
    await readFile(user);

    const done = await within(card()).findByRole("status");
    expect(done.textContent).toContain("Profile filled. Check the fields below.");
    expect(screen.getByText("Filled from your CV. Check each field and edit anything that’s wrong.")).toBeTruthy();
    expect(screen.getByRole<HTMLSelectElement>("combobox", { name: "Seniority" }).value).toBe("senior");
    expect(screen.getByRole<HTMLInputElement>("textbox", { name: "Years of experience" }).value).toBe("8");
    expect(screen.getByText("Platform Engineer")).toBeTruthy();

    const reads = calls("/v1/ai-run/cv");
    expect(reads).toHaveLength(1);
    expect(reads[0]?.[2]).toMatchObject({ params: { query: { save: false } } });
    // Nothing is stored yet: no profile save, and the contact is not on the device.
    expect(calls("/v1/me/profile").filter(([, method]) => method === "put")).toHaveLength(0);
    expect(saveContact).not.toHaveBeenCalled();

    await user.click(screen.getByTestId("profile-submit"));
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/en/onboarding/preferences");
    });

    const saves = calls("/v1/me/profile").filter(([, method]) => method === "put");
    expect(saves).toHaveLength(1);
    // The fields the form has no control for travel with the save.
    expect(saves[0]?.[2]).toMatchObject({ body: { domains: ["fintech"], seniority: "senior", years_experience: 8 } });
    expect(saveContact).toHaveBeenCalledTimes(1);
    expect(saveContact.mock.calls[0]?.[0]).toMatchObject({ email: "ana.perez@example.test" });
  });

  it("keeps the person's edits: what they change after the read is what is saved", async () => {
    const user = userEvent.setup();
    renderForm();
    await readFile(user);
    await within(card()).findByRole("status");

    const years = screen.getByRole("textbox", { name: "Years of experience" });
    await user.clear(years);
    await user.type(years, "10");
    await user.click(screen.getByTestId("profile-submit"));

    await waitFor(() => {
      expect(pushMock).toHaveBeenCalled();
    });
    expect(calls("/v1/me/profile").find(([, method]) => method === "put")?.[2]).toMatchObject({
      body: { years_experience: 10 },
    });
  });

  it("keeps no contact when the save fails, and does not move on", async () => {
    const user = userEvent.setup();
    renderForm();
    await readFile(user);
    await within(card()).findByRole("status");
    setMockRouteFailure("PUT /v1/me/profile", { status: 500, code: "internal" });

    await user.click(screen.getByTestId("profile-submit"));

    expect((await screen.findAllByRole("alert")).length).toBeGreaterThan(0);
    expect(saveContact).not.toHaveBeenCalled();
    expect(pushMock).not.toHaveBeenCalled();
  });

  it("drops the read when the method changes: no status line and no contact kept after the save", async () => {
    const user = userEvent.setup();
    renderForm();
    await readFile(user);
    await within(card()).findByRole("status");

    await user.click(screen.getByRole("radio", { name: "Short form" }));
    expect(screen.queryByText(/Filled from your CV/)).toBeNull();
    expect(screen.queryByTestId("onboarding-cv")).toBeNull();
  });

  it("'Use a different CV' drops the read and asks for another file", async () => {
    const user = userEvent.setup();
    renderForm();
    await readFile(user);
    await within(card()).findByRole("status");

    await user.click(within(card()).getByRole("button", { name: "Use a different CV" }));

    expect(await within(card()).findByRole("button", { name: "Read my CV" })).toBeTruthy();
    expect(screen.queryByText(/Filled from your CV/)).toBeNull();
    expect(saveContact).not.toHaveBeenCalled();
  });

  it("Cancel stops the read: the form, the stored profile and the contact store are as before", async () => {
    const user = userEvent.setup();
    renderForm("slowCv");
    await readFile(user);

    const reading = await within(card()).findByRole("progressbar");
    expect(reading.closest("[aria-busy=true]")).not.toBeNull();
    const signal = (requests.mock.calls.find(([p]) => p === "/v1/ai-run/cv")?.[2] as { signal: AbortSignal }).signal;

    await user.click(within(card()).getByRole("button", { name: "Cancel" }));

    expect(signal.aborted).toBe(true);
    expect(await within(card()).findByRole("button", { name: "Read my CV" })).toBeTruthy();
    expect(screen.queryByText(/Filled from your CV/)).toBeNull();
    expect(screen.getByRole<HTMLSelectElement>("combobox", { name: "Seniority" }).value).toBe("");
    expect(calls("/v1/me/profile").filter(([, method]) => method === "put")).toHaveLength(0);
    expect(saveContact).not.toHaveBeenCalled();
  });

  it("sends the file nowhere but the one read, and keeps nothing in the URL or the browser's storage", async () => {
    const user = userEvent.setup();
    const before = [JSON.stringify(Object.entries(localStorage)), JSON.stringify(Object.entries(sessionStorage))];
    renderForm();
    await readFile(user, cv("ana-perez-cv.pdf"));
    await within(card()).findByRole("status");

    const withFiles = requests.mock.calls.filter(([, , init]) => {
      const body = (init as { body?: unknown } | undefined)?.body;
      return body instanceof FormData || body instanceof File || JSON.stringify(body ?? "").includes("ana-perez");
    });
    expect(withFiles.map(([path]) => path)).toEqual(["/v1/ai-run/cv"]);
    expect([JSON.stringify(Object.entries(localStorage)), JSON.stringify(Object.entries(sessionStorage))]).toEqual(
      before,
    );
    expect(replaceMock.mock.calls.every(([url]) => !String(url).includes("ana"))).toBe(true);
  });
});

describe("the refusals (FR-004, FR-011)", () => {
  it("a file of the wrong type is refused in the browser, with no request", async () => {
    const user = userEvent.setup({ applyAccept: false });
    renderForm();
    await user.upload(
      await screen.findByLabelText(/Choose your CV/),
      new File(["x"], "photo.png", { type: "image/png" }),
    );

    const alert = await within(card()).findByRole("alert");
    expect(alert.textContent).toContain("We can’t read this file");
    expect(alert.textContent).toContain("photo.png is not a PDF, Word or TXT file, or it’s larger than 5 MB");
    expect(calls("/v1/ai-run/cv")).toHaveLength(0);
  });

  it("accepts a TXT file", async () => {
    const user = userEvent.setup();
    renderForm();
    await readFile(user, new File(["Ana Perez"], "cv.txt", { type: "text/plain" }));
    expect(await within(card()).findByRole("status")).toBeTruthy();
  });

  it.each([
    [413, "file_too_large"],
    [415, "unreadable_cv"],
  ])("a %i from the server gives the same bad-file state", async (status, code) => {
    const user = userEvent.setup();
    renderForm();
    setMockCvReadRefusal({ status, code });
    await readFile(user, cv("scan.pdf"));

    const alert = await within(card()).findByRole("alert");
    expect(alert.textContent).toContain("scan.pdf is not a PDF, Word or TXT file");
  });

  it.each([
    [503, "paused"],
    [503, "budget"],
    [503, "unavailable"],
  ])("a %i %s is the neutral paused card", async (status, code) => {
    const user = userEvent.setup();
    renderForm();
    setMockCvReadRefusal({ status, code });
    await readFile(user);

    expect(await within(card()).findByText("CV reading is paused right now")).toBeTruthy();
    expect(within(card()).queryByRole("alert")).toBeNull();
  });

  it("a 403 no_consent goes back to the consent, unticked", async () => {
    const user = userEvent.setup();
    renderForm();
    setMockCvReadRefusal({ status: 403, code: "no_consent" });
    await readFile(user);

    expect(await within(card()).findByRole("heading", { name: "First, your consent" })).toBeTruthy();
    expect(within(card()).getByRole<HTMLInputElement>("checkbox").checked).toBe(false);
  });

  it.each(["used", "not_eligible", "new_account_cap", "cv_cooldown"])(
    "a 403 %s is a failure that a retry cannot fix: no 'Try again'",
    async (code) => {
      const user = userEvent.setup();
      renderForm();
      setMockCvReadRefusal({ status: 403, code });
      await readFile(user);

      const alert = await within(card()).findByRole("alert");
      expect(alert.textContent).toContain("We couldn’t read your CV");
      expect(within(card()).queryByRole("button", { name: "Try again" })).toBeNull();
      await user.click(within(card()).getByRole("button", { name: "Use another way" }));
      expect(replaceMock).toHaveBeenCalledWith(expect.stringContaining("method=form"));
    },
  );

  it("any other failure offers 'Try again', which reads the same file again", async () => {
    const user = userEvent.setup();
    renderForm();
    setMockCvReadRefusal({ status: 500, code: "internal" });
    await readFile(user);

    const retry = await within(card()).findByRole("button", { name: "Try again" });
    setMockCvReadRefusal(undefined);
    await user.click(retry);

    expect(await within(card()).findByRole("status")).toBeTruthy();
    const files = calls("/v1/ai-run/cv").map(
      ([, , init]) => ((init as { body: FormData }).body.get("file") as File).name,
    );
    expect(files).toEqual(["cv.pdf", "cv.pdf"]);
  });

  it("the fourth read of a person is refused as used by the stand-in's cap, and the card says so", async () => {
    const user = userEvent.setup();
    renderForm();
    for (let read = 1; read <= 3; read += 1) {
      await readFile(user);
      await user.click(await within(card()).findByRole("button", { name: "Use a different CV" }));
    }
    await readFile(user);

    expect((await within(card()).findByRole("alert")).textContent).toContain("We couldn’t read your CV");
    expect(within(card()).queryByRole("button", { name: "Try again" })).toBeNull();
  });
});
