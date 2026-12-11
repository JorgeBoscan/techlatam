process.env.NEXT_PUBLIC_API_MOCK = "1";

import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createEvent, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, type MockInstance, vi } from "vitest";

import { ProfileView } from "@/app/[locale]/(app)/profile/profile-view";
import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { ProfileForm } from "./profile-form";

// The maintainer's rule (2026-12-05): the onboarding "Upload CV" card is drawn disabled (the Profile page's links to the
// AI run page since v0-42), and no code path
// that handles a CV exists behind them. Never store CV files, raw CV text or contact details (AGENTS.md).
const pushMock = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock, replace: vi.fn() }),
  usePathname: () => "/en/onboarding",
  useSearchParams: () => new URLSearchParams(),
}));

const SRC = join(__dirname, "..", "..", "..");
const UI_DIRS = [
  join(SRC, "components", "app", "forms"),
  join(SRC, "app", "[locale]", "(app)", "profile"),
  join(SRC, "app", "[locale]", "(app)", "onboarding"),
];
const UI_FILES = [
  join(SRC, "components", "app", "account", "profile-preferences-fields.tsx"),
  join(SRC, "components", "app", "account", "profile-skills-languages.tsx"),
];

function sourceFiles(dir: string): string[] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- fixed directories of this repository.
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sourceFiles(path);
    return /\.tsx?$/.test(entry.name) && !/\.test\.tsx?$/.test(entry.name) ? [path] : [];
  });
}

const SOURCES = [...UI_DIRS.flatMap(sourceFiles), ...UI_FILES];

// What a CV handler would need: a file input, a file object, a form upload, a multipart body, or an upload/CV API.
const FORBIDDEN: readonly [string, RegExp][] = [
  ['type="file"', /type\s*=\s*["']file["']/],
  ['type: "file"', /type:\s*["']file["']/],
  ["FormData", /\bFormData\b/],
  ["FileReader", /\bFileReader\b/],
  ["Blob", /\bBlob\b/],
  ["multipart", /multipart/i],
  ["the file picker API", /showOpenFilePicker|\.files\b/],
  ["a file-type accept list", /\baccept\s*=\s*["'][^"']*(pdf|docx?|\.)/i],
  ["an import of an upload or CV API", /from\s+["'][^"']*(upload|\/cvs?["'/]|cv-api|cv-upload)[^"']*["']/i],
  ["a CV or upload API path", /["'`]\/v1\/(me\/)?(cv|cvs|upload|uploads)\b/],
  ["a drop or drag handler", /\bonDrop\b|\bonDragOver\b|\bonDragEnter\b|\bdataTransfer\b/],
  ["a paste handler or clipboard read", /\bonPaste\b|\bclipboardData\b|\bgetAsFile\b/],
  ["a dynamic import of an upload or CV module", /\bimport\s*\(\s*["'`][^"'`]*(upload|\bcv)/i],
];

describe("no CV handling code exists behind the Upload CV cards", () => {
  it("reads the real sources: a UI file list that is not empty", () => {
    expect(SOURCES.length).toBeGreaterThan(10);
    expect(SOURCES.some((path) => path.endsWith("profile-view.tsx"))).toBe(true);
    expect(SOURCES.some((path) => path.endsWith("profile-form.tsx"))).toBe(true);
  });

  it.each(FORBIDDEN)("no onboarding or Profile source contains %s", (_name, pattern) => {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- paths come from the fixed directories above.
    const offenders = SOURCES.filter((path) => pattern.test(readFileSync(path, "utf8")));
    expect(offenders).toEqual([]);
  });
});

function wrap(element: React.ReactElement): ReturnType<typeof render> {
  return render(<QueryClientProvider client={new QueryClient()}>{element}</QueryClientProvider>);
}

describe("the Upload CV cards do nothing", () => {
  let requests: MockInstance<typeof apiClient.request>;
  let fetches: MockInstance<typeof fetch>;
  let pickers: MockInstance<typeof HTMLInputElement.prototype.click>;

  beforeEach(() => {
    resetMockState();
    setMockLatencyMs(0);
    setMockRole("admin");
    pushMock.mockClear();
    requests = vi.spyOn(apiClient, "request");
    fetches = vi.spyOn(globalThis, "fetch");
    pickers = vi.spyOn(HTMLInputElement.prototype, "click");
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  async function pressEverything(user: ReturnType<typeof userEvent.setup>, control: HTMLElement): Promise<void> {
    await user.click(control);
    control.focus();
    await user.keyboard("{Enter}");
    await user.keyboard(" ");
  }

  // A CV dragged onto an Upload card (or the card's own children) must be ignored by every ancestor too.
  function dropCv(...targets: Element[]): void {
    const file = new File(["%PDF-1.4 secret"], "cv.pdf", { type: "application/pdf" });
    const dataTransfer = { files: [file], items: [{ kind: "file", getAsFile: () => file }], types: ["Files"] };
    for (const target of targets) {
      for (const create of [createEvent.dragEnter, createEvent.dragOver, createEvent.drop]) {
        const event = create(target, { dataTransfer });
        fireEvent(target, event);
        expect(event.defaultPrevented).toBe(false);
      }
    }
  }

  // A CV pasted from the clipboard (a copied file) must be ignored by the card and every ancestor too.
  function pasteCv(...targets: Element[]): void {
    const file = new File(["%PDF-1.4 secret"], "cv.pdf", { type: "application/pdf" });
    const clipboardData = { files: [file], items: [{ kind: "file", getAsFile: () => file }], types: ["Files"] };
    for (const target of targets) {
      const event = createEvent.paste(target, { clipboardData });
      fireEvent(target, event);
      expect(event.defaultPrevented).toBe(false);
    }
  }

  it("step 1: the radio is disabled, no file input is in the page, and click, Enter and Space send and open nothing", async () => {
    const user = userEvent.setup();
    wrap(<ProfileForm locale="en" />);
    const upload = screen.getByRole<HTMLInputElement>("radio", { name: "Upload CV" });
    await screen.findByLabelText("Target titles");
    const before = requests.mock.calls.length;

    expect(upload.disabled).toBe(true);
    expect(document.querySelector("input[type=file]")).toBeNull();
    await pressEverything(user, upload);

    expect(upload.checked).toBe(false);
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Short form" }).checked).toBe(true);
    expect(requests.mock.calls).toHaveLength(before);
    expect(fetches).not.toHaveBeenCalled();
    expect(pickers).not.toHaveBeenCalled();
    expect(pushMock).not.toHaveBeenCalled();
    expect("showOpenFilePicker" in window).toBe(false);
  });

  it("step 1: dropping a CV file on the Upload card sends, reads and opens nothing", async () => {
    wrap(<ProfileForm locale="en" />);
    const upload = screen.getByRole<HTMLInputElement>("radio", { name: "Upload CV" });
    await screen.findByLabelText("Target titles");
    const before = requests.mock.calls.length;
    const card = upload.closest("label") ?? upload.parentElement ?? upload;

    dropCv(upload, card, card.parentElement ?? card, document.body);

    expect(requests.mock.calls).toHaveLength(before);
    expect(fetches).not.toHaveBeenCalled();
    expect(pickers).not.toHaveBeenCalled();
    expect(pushMock).not.toHaveBeenCalled();
    expect(upload.checked).toBe(false);
  });

  it("step 1: pasting a CV file on the Upload card sends, reads and opens nothing", async () => {
    wrap(<ProfileForm locale="en" />);
    const upload = screen.getByRole<HTMLInputElement>("radio", { name: "Upload CV" });
    await screen.findByLabelText("Target titles");
    const before = requests.mock.calls.length;
    const card = upload.closest("label") ?? upload.parentElement ?? upload;

    pasteCv(upload, card, card.parentElement ?? card, document.body);

    expect(requests.mock.calls).toHaveLength(before);
    expect(fetches).not.toHaveBeenCalled();
    expect(pickers).not.toHaveBeenCalled();
    expect(pushMock).not.toHaveBeenCalled();
    expect(upload.checked).toBe(false);
  });

  it("Profile: pasting a CV file on the Upload card sends, reads and opens nothing", async () => {
    wrap(<ProfileView locale="en" />);
    const upload = await screen.findByRole<HTMLInputElement>("radio", { name: "Upload CV" });
    await screen.findByLabelText("Target titles");
    const before = requests.mock.calls.length;
    const card = upload.closest("label") ?? upload;

    pasteCv(upload, upload.parentElement ?? upload, card, card.parentElement ?? card, document.body);

    expect(requests.mock.calls).toHaveLength(before);
    expect(fetches).not.toHaveBeenCalled();
    expect(pickers).not.toHaveBeenCalled();
    expect(pushMock).not.toHaveBeenCalled();
  });

  it("Profile: dropping a CV file on the Upload card sends, reads and opens nothing", async () => {
    wrap(<ProfileView locale="en" />);
    const upload = await screen.findByRole<HTMLInputElement>("radio", { name: "Upload CV" });
    await screen.findByLabelText("Target titles");
    const before = requests.mock.calls.length;
    const card = upload.closest("label") ?? upload;

    dropCv(upload, upload.parentElement ?? upload, card, card.parentElement ?? card, document.body);

    expect(requests.mock.calls).toHaveLength(before);
    expect(fetches).not.toHaveBeenCalled();
    expect(pickers).not.toHaveBeenCalled();
    expect(pushMock).not.toHaveBeenCalled();
  });

  // v0-42 (Profile.dc.html:46): the Profile page's Upload CV card is live and links to the AI run page; the upload
  // itself (the file input, the multipart request) lives only on that page, never behind the Profile page.
  it("Profile: the Upload CV tab is enabled and links to the AI run page, with no file input and no request of its own", async () => {
    const user = userEvent.setup();
    wrap(<ProfileView locale="en" />);
    const upload = await screen.findByRole<HTMLInputElement>("radio", { name: "Upload CV" });
    await screen.findByLabelText("Target titles");
    const before = requests.mock.calls.length;

    expect(upload.disabled).toBe(false);
    expect(screen.queryByText("Coming soon")).toBeNull();
    await user.click(upload);

    expect(upload.checked).toBe(true);
    expect(screen.getByTestId("profile-upload-link").getAttribute("href")).toMatch(/\/ai-run$/);
    expect(document.querySelector("input[type=file]")).toBeNull();
    expect(requests.mock.calls).toHaveLength(before);
    expect(fetches).not.toHaveBeenCalled();
    expect(pickers).not.toHaveBeenCalled();
    expect(pushMock).not.toHaveBeenCalled();
  });
});
