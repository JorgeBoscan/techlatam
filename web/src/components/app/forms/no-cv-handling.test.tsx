process.env.NEXT_PUBLIC_API_MOCK = "1";

import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createEvent, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type MockInstance, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { ProfileForm } from "./profile-form";

// The guardrail of onboarding's "Upload your CV" (v1-49; it replaces the 2026-12-05 rule that no CV code exists there).
// A CV is read once, in memory, by the one request the CV card sends; nothing of it is stored, logged or put in a URL,
// and the contact details reach the device's encrypted store only after the profile is saved (the behaviour is pinned in
// onboarding-cv.test.tsx). Here: where the code that touches a file may live, and that a file dropped or pasted anywhere
// else on the page is ignored. Never store CV files, raw CV text or contact details (AGENTS.md).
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

function sourceFiles(dir: string): string[] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- fixed directories of this repository.
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sourceFiles(path);
    return /\.tsx?$/.test(entry.name) && !/\.test\.tsx?$/.test(entry.name) ? [path] : [];
  });
}

const SOURCES = UI_DIRS.flatMap(sourceFiles);
const read = (path: string): string =>
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- paths come from the fixed directories above.
  readFileSync(path, "utf8");

// What would let a CV or its text be kept or sent from the UI: reading the bytes, building the upload by hand, browser
// storage, the saving read, or a CV API path. The one request is `useReadCvDraft` (lib/queries), the file chooser is
// the AI run page's `FilePicker`; neither is in these directories.
const FORBIDDEN: readonly [string, RegExp][] = [
  ["FormData", /\bFormData\b/],
  ["FileReader", /\bFileReader\b/],
  ["Blob", /\bBlob\b/],
  ["multipart", /multipart/i],
  ["the file picker API", /showOpenFilePicker|\.files\b/],
  ["a CV API path", /["'`]\/v1\/ai-run\/cv/],
  ["the saving read (useReadCv)", /\buseReadCv\b/],
  ["a dynamic import of an upload or CV module", /\bimport\s*\(\s*["'`][^"'`]*(upload|\bcv)/i],
];

describe("where CV handling may live", () => {
  it("reads the real sources: a UI file list that is not empty", () => {
    expect(SOURCES.length).toBeGreaterThan(10);
    expect(SOURCES.some((path) => path.endsWith("onboarding-cv-card.tsx"))).toBe(true);
    expect(SOURCES.some((path) => path.endsWith("profile-view.tsx"))).toBe(true);
  });

  it.each(FORBIDDEN)("no onboarding or Profile source contains %s", (_name, pattern) => {
    expect(SOURCES.filter((path) => pattern.test(read(path)))).toEqual([]);
  });

  it("the CV card's own files never use browser storage (the profile form's draft is the existing one)", () => {
    const cvFiles = SOURCES.filter((path) =>
      /^(use-)?onboarding-cv|^profile-cv-fill/.test(path.split("/").pop() ?? ""),
    );
    expect(cvFiles.length).toBeGreaterThanOrEqual(4);
    expect(cvFiles.filter((path) => /\blocalStorage\b|\bsessionStorage\b|\bindexedDB\b/.test(read(path)))).toEqual([]);
  });

  it("only profile-cv-fill.ts touches the contact store, and only to keep the contact after a save", () => {
    const users = SOURCES.filter((path) => /\bcontactStore\b/.test(read(path)));
    expect(users.map((path) => path.split("/").pop())).toEqual(["profile-cv-fill.ts"]);
    expect(read(users[0] ?? "")).not.toMatch(/\bonSuccess\b|\buseEffect\b/);
  });
});

function wrap(element: React.ReactElement): ReturnType<typeof render> {
  return render(<QueryClientProvider client={new QueryClient()}>{element}</QueryClientProvider>);
}

describe("a CV dropped or pasted anywhere but the CV card's own zone is ignored", () => {
  let requests: MockInstance<typeof apiClient.request>;
  let fetches: MockInstance<typeof fetch>;

  beforeEach(() => {
    resetMockState();
    setMockLatencyMs(0);
    setMockRole("admin");
    pushMock.mockClear();
    requests = vi.spyOn(apiClient, "request");
    fetches = vi.spyOn(globalThis, "fetch");
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("step 1 (the short form): a dropped or pasted file sends and reads nothing, and no ancestor takes it", async () => {
    wrap(<ProfileForm locale="en" />);
    const option = screen.getByRole<HTMLInputElement>("radio", { name: "Upload CV" });
    await screen.findByLabelText("Target titles");
    const before = requests.mock.calls.length;
    const file = new File(["%PDF-1.4 secret"], "cv.pdf", { type: "application/pdf" });
    const targets = [option, option.closest("label") ?? option, screen.getByLabelText("Target titles"), document.body];

    for (const target of targets) {
      const dataTransfer = { files: [file], items: [{ kind: "file", getAsFile: () => file }], types: ["Files"] };
      for (const create of [createEvent.dragEnter, createEvent.dragOver, createEvent.drop]) {
        const event = create(target, { dataTransfer });
        fireEvent(target, event);
        expect(event.defaultPrevented).toBe(false);
      }
      const paste = createEvent.paste(target, { clipboardData: { ...dataTransfer, getData: () => "" } });
      fireEvent(target, paste);
      expect(paste.defaultPrevented).toBe(false);
    }

    expect(requests.mock.calls).toHaveLength(before);
    expect(fetches).not.toHaveBeenCalled();
    expect(document.querySelector("input[type=file]")).toBeNull();
    expect(option.checked).toBe(false);
    expect(pushMock).not.toHaveBeenCalled();
  });
});
