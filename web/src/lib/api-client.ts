import type { components, operations } from "@/types/api";

// Types come from the contract (web/AGENTS.md): never hand-write an API
// type. This module exists so the generated types are imported by real,
// compiled code — FR-012's "the website and the contract cannot drift"
// is only true if the compiler actually checks a usage of them.

export type HealthResponse = operations["getHealth"]["responses"][200]["content"]["application/json"];

export type ErrorResponse = components["schemas"]["Error"];

/**
 * Fetches `/healthz` and returns it typed by the contract's health
 * response. A `satisfies` check below fails to compile if the contract's
 * shape changes incompatibly.
 */
export async function getHealth(baseUrl: string): Promise<HealthResponse> {
  const response = await fetch(new URL("/healthz", baseUrl));
  const body: unknown = await response.json();
  return body as HealthResponse;
}

// Contract round-trip proof: this literal must satisfy the generated
// response type. A breaking change to the `/healthz` schema in
// api/openapi.yaml turns this into a compile error after `make generate`.
export const exampleHealthResponse = {
  status: "ok",
} satisfies HealthResponse;
