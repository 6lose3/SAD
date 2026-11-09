import { useInfiniteQuery } from "@tanstack/react-query";
import { getConversations, getMessages } from "./api";

export function useConversations(
  userId: string | null,
  query = "",
  enabled = true,
) {
  return useInfiniteQuery({
    queryKey: ["conversations", userId, query],
    enabled: userId !== null && enabled,
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) =>
      getConversations(pageParam, query, signal),
    getNextPageParam: (lastPage, pages) =>
      lastPage.hasMore
        ? pages.reduce((count, page) => count + page.items.length, 0)
        : undefined,
  });
}

export function useMessages(
  userId: string | null,
  id: string | null,
  sending: boolean,
) {
  return useInfiniteQuery({
    queryKey: ["messages", userId, id],
    enabled: userId !== null && id !== null,
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => getMessages(id!, pageParam, signal),
    getNextPageParam: (lastPage) =>
      lastPage.hasMore ? lastPage.messages[0].sequence : undefined,
    // Follow an active run after a refresh or from another tab; failed requests are not retried.
    refetchInterval: (query) =>
      !sending &&
      !query.state.error &&
      query.state.data?.pages[0].latestRun?.status === "running"
        ? 1000
        : false,
  });
}
