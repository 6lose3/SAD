import { api } from "../../shared/api/client";
import { ApiError, type Fault } from "../../shared/api/errors";
import type {
  AgentEvent,
  Conversation,
  ConversationHistory,
  ConversationPage,
  Run,
} from "./types";

export function getConversations(
  offset: number,
  query: string,
  signal: AbortSignal,
) {
  return api<ConversationPage>(
    `conversations?offset=${offset}&limit=30&q=${encodeURIComponent(query)}`,
    undefined,
    signal,
  );
}

export function getMessages(id: string, before = 0, signal?: AbortSignal) {
  return api<ConversationHistory>(
    `conversations/${id}/messages${before ? `?before=${before}` : ""}`,
    undefined,
    signal,
  );
}

export function getRuntime(signal: AbortSignal) {
  return api<{ model: string }>("runtime", undefined, signal);
}

export function createConversation(title: string, signal: AbortSignal) {
  return api<Conversation>("conversations", { title }, signal);
}

export function cancelRun(id: string) {
  return api<Run>(`runs/${id}/cancel`, {});
}

export function deleteConversation(id: string) {
  return api(`conversations/${id}`, undefined, undefined, "DELETE");
}

export function renameConversation(id: string, title: string) {
  return api(`conversations/${id}`, { title }, undefined, "PATCH");
}

export async function runConversation(
  conversationId: string,
  content: string,
  signal: AbortSignal,
  onEvent: (event: AgentEvent) => void,
) {
  const response = await fetch(`/api/conversations/${conversationId}/runs`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ content }),
    signal,
  });
  if (!response.ok) {
    const envelope = (await response.json()) as { error: Fault };
    throw new ApiError(envelope.error);
  }
  if (!response.body) throw new Error("浏览器未提供响应流");
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let pending = "";
  let complete = false;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      pending += decoder.decode(value, { stream: !done });
      let separator: RegExpExecArray | null;
      while ((separator = /\r?\n\r?\n/.exec(pending))) {
        const frame = pending.slice(0, separator.index);
        pending = pending.slice(separator.index + separator[0].length);
        const data = frame
          .split(/\r?\n/)
          .filter((line) => line.startsWith("data:"))
          .map((line) => line.slice(5).trimStart())
          .join("\n");
        if (!data) continue;
        const event = JSON.parse(data) as AgentEvent;
        if (event.type === "error") throw new ApiError(event.error);
        if (event.type === "done") complete = true;
        onEvent(event);
      }
      if (done) break;
    }
    if (!complete) throw new Error("响应连接提前结束，请重新发送");
  } finally {
    await reader.cancel();
    reader.releaseLock();
  }
}
