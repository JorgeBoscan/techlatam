process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { at, jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock/store";

import { ApplicationCard } from "./application-card";

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("ApplicationCard (T082/T083)", () => {
  it("renders WP15's JobCard (the source badge) and the status move menu, never a second card implementation", () => {
    const job = at(jobRecords, 19).job;
    const client = new QueryClient();
    render(
      <QueryClientProvider client={client}>
        <ApplicationCard job={job} status="saved" locale="en" />
      </QueryClientProvider>,
    );

    expect(screen.getByRole("article")).toBeTruthy();
    // eslint-disable-next-line security/detect-non-literal-regexp -- `job.source.name` is fixture data in a test file, never external input.
    expect(screen.getByRole("link", { name: new RegExp(`View on ${job.source.name}`, "i") })).toBeTruthy();
    expect(screen.getByRole("button", { name: /saved/i })).toBeTruthy();
  });
});
