import { useEffect, useRef, useState } from "react";
import {
  useMutation,
  useQuery,
  useQueryClient,
  type InfiniteData,
} from "@tanstack/react-query";
import type { AgentEvent, ConversationHistory } from "./types";
import type { Page } from "../../shared/types/navigation";
import { ApiError } from "../../shared/api/errors";
import {
  cancelRun,
  createConversation,
  deleteConversation,
  getMessages,
  getRuntime,
  renameConversation,
  runConversation,
} from "./api";
import { notifyAuthChanged } from "../auth/session";
import { useConversations, useMessages } from "./useConversations";

type Options = {
  userId: string | null;
  chatId: string | null;
  routeKey: string;
  navigate: (page: Page, id?: string) => void;
  toast: (message: string, error?: boolean) => void;
};

export function useChatController({
  userId,
  chatId,
  routeKey,
  navigate,
  toast,
}: Options) {
  const cache = useQueryClient();
  const [input, setInput] = useState("");
  const [attachments, setAttachments] = useState<string[]>([]);
  const composerRef = useRef<HTMLTextAreaElement>(null);
  const request = useRef<{
    controller: AbortController;
    conversationId: string | null;
  } | null>(null);
  const conversations = useConversations(userId);
  const runtime = useQuery({
    queryKey: ["runtime"],
    queryFn: ({ signal }) => getRuntime(signal),
  });

  function showError(reason: unknown) {
    if (reason instanceof Error && reason.name === "AbortError") return;
    toast(reason instanceof Error ? reason.message : "请求失败", true);
    if (reason instanceof ApiError && reason.fault.code === "UNAUTHENTICATED") {
      notifyAuthChanged();
    }
  }

  function invalidate(id: string) {
    return Promise.all([
      cache.invalidateQueries({ queryKey: ["conversations", userId] }),
      cache.invalidateQueries({ queryKey: ["messages", userId, id] }),
    ]);
  }

  function receive(id: string, event: AgentEvent) {
    if (event.type === "tool_result" && event.error) {
      toast(event.error.message, true);
      return;
    }
    cache.setQueryData<InfiniteData<ConversationHistory, number>>(
      ["messages", userId, id],
      (previous) => {
        if (!previous) return previous;
        const pages = [...previous.pages];
        const first = { ...pages[0] };
        const draftId = `stream:${first.latestRun?.id}`;
        if (event.type === "message_delta") {
          const draft = first.messages.find(
            (message) => message.id === draftId,
          );
          first.messages = draft
            ? first.messages.map((message) =>
                message.id === draftId
                  ? { ...message, content: message.content + event.content }
                  : message,
              )
            : [
                ...first.messages,
                {
                  id: draftId,
                  role: "assistant",
                  content: event.content,
                  sequence: first.messages.at(-1)!.sequence + 1,
                  createdAt: first.latestRun!.createdAt,
                  runId: first.latestRun!.id,
                },
              ];
        }
        if (event.type === "start" || event.type === "message") {
          first.messages = [
            ...first.messages.filter(
              (message) =>
                message.id !== event.message.id && message.id !== draftId,
            ),
            event.message,
          ].sort((a, b) => a.sequence - b.sequence);
        }
        if (event.type === "start" || event.type === "done")
          first.latestRun = event.run;
        pages[0] = first;
        return { ...previous, pages };
      },
    );
  }

  const sendMutation = useMutation({
    mutationFn: async ({
      content,
      controller,
    }: {
      content: string;
      controller: AbortController;
    }) => {
      let id = chatId;
      if (!id) {
        const conversation = await createConversation(
          content.slice(0, 24),
          controller.signal,
        );
        id = conversation.id;
        cache.setQueryData<InfiniteData<ConversationHistory, number>>(
          ["messages", userId, id],
          {
            pages: [
              { conversation, messages: [], latestRun: null, hasMore: false },
            ],
            pageParams: [0],
          },
        );
        request.current!.conversationId = id;
        navigate("chat", id);
      }
      await cache.cancelQueries({ queryKey: ["messages", userId, id] });
      setInput("");
      setAttachments([]);
      try {
        await runConversation(id, content, controller.signal, (event) =>
          receive(id, event),
        );
      } finally {
        request.current = null;
        await invalidate(id);
      }
    },
    onError: showError,
    onSettled: () => {
      request.current = null;
    },
  });

  const history = useMessages(userId, chatId, sendMutation.isPending);
  const first = history.data?.pages[0];
  const activeChat = first
    ? {
        ...first.conversation,
        messages: [...history.data!.pages]
          .reverse()
          .flatMap((page) => page.messages),
      }
    : undefined;
  const latestRun = first?.latestRun;
  const busy = sendMutation.isPending
    ? (request.current?.conversationId ?? "new")
    : latestRun?.status === "running"
      ? chatId
      : null;

  useEffect(() => {
    setInput("");
    setAttachments([]);
    if (request.current && request.current.conversationId !== chatId)
      request.current.controller.abort();
  }, [routeKey, chatId]);
  useEffect(() => {
    if (!userId) request.current?.controller.abort();
  }, [userId]);
  useEffect(() => () => request.current?.controller.abort(), []);

  const cancelMutation = useMutation({
    mutationFn: async () => {
      if (latestRun?.status === "running") {
        await cancelRun(latestRun.id);
      }
      request.current?.controller.abort();
      if (chatId) await invalidate(chatId);
    },
    onError: showError,
  });

  const deleteMutation = useMutation({
    mutationFn: async (id: string) => {
      const current = await getMessages(id);
      if (current.latestRun?.status === "running")
        await cancelRun(current.latestRun.id);
      await deleteConversation(id);
      if (chatId === id) navigate("chat");
      await cache.invalidateQueries({ queryKey: ["conversations", userId] });
      cache.removeQueries({
        queryKey: ["messages", userId, id],
        type: "inactive",
      });
    },
    onError: showError,
  });

  const renameMutation = useMutation({
    mutationFn: async (title: string) => {
      await renameConversation(chatId!, title);
      await invalidate(chatId!);
    },
    onError: showError,
  });

  function newChat() {
    navigate("chat");
    setInput("");
    setAttachments([]);
    composerRef.current?.focus();
  }

  function send(question = input) {
    const text = question.trim();
    if (!text || busy || request.current) return;
    if (!userId) {
      toast("请先登录济事通账号");
      return;
    }
    const controller = new AbortController();
    request.current = { controller, conversationId: chatId };
    const content =
      text +
      (attachments.length
        ? `\n\n附件名称预览：${attachments.join("、")}（未读取文件内容）`
        : "");
    sendMutation.mutate({ content, controller });
  }

  return {
    activeChat,
    conversations,
    history,
    latestRun,
    busy,
    input,
    setInput,
    attachments,
    setAttachments,
    composerRef,
    activeModel: runtime.data?.model ?? "正在加载模型…",
    ready: runtime.isSuccess && (!chatId || history.isSuccess),
    runtimeError: runtime.error,
    newChat,
    send,
    stop: () => cancelMutation.mutate(),
    stopping: cancelMutation.isPending,
    remove: (id: string, onSuccess: () => void) =>
      deleteMutation.mutate(id, { onSuccess }),
    deleting: deleteMutation.isPending,
    rename: (title: string, onSuccess: () => void) =>
      renameMutation.mutate(title, { onSuccess }),
    renaming: renameMutation.isPending,
  };
}

export type ChatController = ReturnType<typeof useChatController>;
