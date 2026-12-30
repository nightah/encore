import type { RequestDetail } from "@api/generated/model";

/** Whether the Library page lists the request under the phrases that didn't match, unless its phrase was dismissed: the same requests as the server's GET /requests/unmatched. */
export function isUnmatched({ intent, match, note, outcome, simulated }: RequestDetail): boolean {
  if (simulated) return false;
  return (
    outcome === "not_found" ||
    intent === "AMAZON.FallbackIntent" ||
    match?.decision === "ask" ||
    match?.decision === "not_found" ||
    note === "fallback" ||
    (intent === "SessionEndedRequest" && note.startsWith("session ended: EXCEEDED_MAX_REPROMPTS"))
  );
}
