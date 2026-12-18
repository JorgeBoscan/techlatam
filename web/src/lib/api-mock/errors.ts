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
  /** The parsed error body when the server sent one: the add-a-job 400 names its field there, its 429 the limit. */
  readonly body: unknown;
  /**
   * Set by the real API client: the request's method and which hand-over of the session token it was sent with (a counter,
   * never the token itself). Absent for a stand-in error or one built elsewhere.
   */
  sent?: { readonly method: string; readonly tokenGeneration: number };

  constructor(status: number, code: string, message: string, body?: unknown) {
    super(message);
    this.body = body;
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}
