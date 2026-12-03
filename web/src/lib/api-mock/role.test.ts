import { afterEach, describe, expect, it, vi } from "vitest";

const STORAGE_KEY = "tl.e2eRole";

/**
 * `role.ts`'s e2e seed runs once, at module load (`let activeRole =
 * seedRoleFromE2eStorage() ?? "user"`), so exercising it needs a fresh
 * module instance per case — `vi.resetModules()` plus a dynamic `import()`
 * after the env var and storage are in place, not the static import every
 * other test in this tree uses.
 */
async function freshGetMockRole(): Promise<() => "user" | "admin"> {
  vi.resetModules();
  const mod = await import("@/lib/api-mock/role");
  return mod.getMockRole;
}

afterEach(() => {
  vi.unstubAllEnvs();
  window.localStorage.clear();
});

interface Case {
  readonly description: string;
  readonly mockBuildFlag: string;
  readonly storedValue: string | undefined;
  readonly expected: "user" | "admin";
}

const CASES: readonly Case[] = [
  {
    description: "defaults to user when nothing is stored",
    mockBuildFlag: "1",
    storedValue: undefined,
    expected: "user",
  },
  {
    description: "seeds admin when the flag is set and storage says admin",
    mockBuildFlag: "1",
    storedValue: "admin",
    expected: "admin",
  },
  {
    description: "ignores a stored value that isn't exactly 'admin'",
    mockBuildFlag: "1",
    storedValue: "superadmin",
    expected: "user",
  },
  {
    description: "never seeds admin without the flag — the production/dev-build case",
    mockBuildFlag: "",
    storedValue: "admin",
    expected: "user",
  },
];

describe("seedRoleFromE2eStorage (review cycle 5's blank-account access mechanism)", () => {
  it.each(CASES)("$description", async ({ mockBuildFlag, storedValue, expected }) => {
    vi.stubEnv("NEXT_PUBLIC_E2E_MOCK_BUILD", mockBuildFlag);
    if (storedValue !== undefined) window.localStorage.setItem(STORAGE_KEY, storedValue);

    const getMockRole = await freshGetMockRole();

    expect(getMockRole()).toBe(expected);
  });
});
