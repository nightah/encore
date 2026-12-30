import { ApiError } from "@api/client";

/** Whether an error means the server didn't answer (or answered with a server error), as opposed to the page itself failing. */
export function isServerUnreachable(error: unknown): boolean {
  if (error instanceof ApiError) return error.status === 0 || error.status >= 500;
  // fetch rejects with a TypeError when the server can't be reached at all.
  return error instanceof TypeError && /fetch|network/i.test(error.message);
}
