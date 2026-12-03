process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { getMockRole, resetMockState, setMockLatencyMs } from "@/lib/api-mock";

import { DevRoleSwitch } from "./dev-role-switch";

function renderSwitch() {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <DevRoleSwitch locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

afterEach(() => {
  vi.unstubAllEnvs();
});

/**
 * T059: switching the mock's seeded role is a development affordance
 * and must be absent from a production build, never reachable as a
 * production code path. `vi.stubEnv` (rather than assigning
 * `process.env.NODE_ENV` directly) is used because Next's own type
 * augmentation marks `NODE_ENV` as a readonly literal.
 */
describe("DevRoleSwitch", () => {
  it("renders the role switch outside a production build", () => {
    vi.stubEnv("NODE_ENV", "development");
    const { container } = renderSwitch();
    expect(container.querySelector("button")).not.toBeNull();
  });

  it("renders nothing when NODE_ENV is production — absent from a production build", () => {
    vi.stubEnv("NODE_ENV", "production");
    const { container } = renderSwitch();
    expect(container.firstChild).toBeNull();
  });

  it("switching to admin calls the mock's setMockRole and clears the query cache", () => {
    vi.stubEnv("NODE_ENV", "development");
    const client = new QueryClient();
    client.setQueryData(["probe"], { stale: true });
    render(
      <QueryClientProvider client={client}>
        <DevRoleSwitch locale="en" />
      </QueryClientProvider>,
    );

    screen.getByRole("button", { name: "Admin" }).click();

    expect(getMockRole()).toBe("admin");
    expect(client.getQueryCache().getAll()).toHaveLength(0);
  });
});
