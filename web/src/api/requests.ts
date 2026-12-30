import {
  infiniteQueryOptions,
  skipToken,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

import {
  dismissUnmatchedPhrase,
  getRequest,
  getRequestStats,
  listRequests,
  listUnmatchedPhrases,
  replayRequest,
} from "@api/generated/endpoints/requests/requests";
import type { RequestPage, RequestSummaryOutcome, UnmatchedPage } from "@api/generated/model";
import { keys } from "@api/keys";

const PAGE_SIZE = 50;
const UNMATCHED_PAGE_SIZE = 20;

/** The request log's filters, as kept in the URL and the query key. */
export interface RequestFilters {
  device?: number | undefined;
  outcome?: RequestSummaryOutcome | undefined;
  q?: string | undefined;
}

export { listRequests };

function requestsQuery(filters: RequestFilters) {
  return infiniteQueryOptions({
    // Typed here rather than inferred from queryFn, so the options can be in any order.
    getNextPageParam: (last: RequestPage) => last.next_before ?? undefined,
    initialPageParam: undefined as number | undefined,
    queryFn: ({ pageParam, signal }) =>
      listRequests(
        {
          limit: PAGE_SIZE,
          ...(pageParam !== undefined ? { before: pageParam } : {}),
          ...(filters.device !== undefined ? { device: filters.device } : {}),
          ...(filters.outcome ? { outcome: filters.outcome } : {}),
          ...(filters.q ? { q: filters.q } : {}),
        },
        { signal },
      ),
    queryKey: keys.requestList(filters),
  });
}

export function useRequests(filters: RequestFilters) {
  return useInfiniteQuery(requestsQuery(filters));
}

export function useRequest(id: number | undefined) {
  return useQuery({
    queryFn: id === undefined ? skipToken : ({ signal }) => getRequest(id, { signal }),
    queryKey: keys.request(id ?? 0),
  });
}

export function useReplayRequest() {
  return useMutation({ meta: { inline: true }, mutationFn: (id: number) => replayRequest(id) });
}

/** Usage stats over the last `days` days of the request log. */
export function useRequestStats(days: number) {
  return useQuery({
    queryFn: ({ signal }) => getRequestStats({ days }, { signal }),
    queryKey: keys.requestStats(days),
  });
}

/** Phrases that didn't match for one library's Kodi instances, a page at a time. */
export function useUnmatched(libraryId: number) {
  return useInfiniteQuery({
    getNextPageParam: (last: UnmatchedPage) => last.next_offset ?? undefined,
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) =>
      listUnmatchedPhrases({ library_id: libraryId, limit: UNMATCHED_PAGE_SIZE, offset: pageParam }, { signal }),
    queryKey: keys.unmatched(libraryId),
  });
}

/** Hides a phrase from one library's list until it goes wrong again. */
export function useDismissUnmatched(libraryId: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (phrase: string) => dismissUnmatchedPhrase({ library_id: libraryId, phrase }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: keys.unmatchedAll }),
  });
}
