/**
 * `ApiError` lives here (not in `api-client.ts`) purely to keep the
 * dependency graph a single direction: `api-client.ts` imports the mock
 * transport from `api-mock/**`, so if the error class lived in
 * `api-client.ts` too, the mock's handlers (which also need to throw it)
 * would import back from `api-client.ts` and create a module cycle. Both
 * transports — real and mock — throw this same class so a caller's
 * `error instanceof ApiError` check never depends on which mode is active.
 */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}
