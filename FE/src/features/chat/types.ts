import type { Fault } from "../../shared/api/errors";

export type Message = {
  id: string;
  role: "user" | "assistant";
  content: string;
  source?: string;
  time?: string;
  sequence: number;
  createdAt: string;
  runId?: string;
};

export type Conversation = {
  id: string;
  title: string;
  model: string;
  createdAt: string;
  updatedAt: string;
};

export type Run = {
  id: string;
  conversationId: string;
  model: string;
  status: "running" | "completed" | "failed" | "canceled";
  errorCode?: string;
  createdAt: string;
  finishedAt?: string;
};

export type ConversationPage = {
  items: Conversation[];
  hasMore: boolean;
};

export type ConversationHistory = {
  conversation: Conversation;
  messages: Message[];
  latestRun: Run | null;
  hasMore: boolean;
};

export type AgentEvent =
  | { type: "start"; run: Run; message: Message }
  | { type: "message_delta"; content: string }
  | { type: "message"; message: Message }
  | { type: "tool_start"; tool: string }
  | { type: "tool_result"; tool: string; error?: Fault }
  | { type: "error"; error: Fault; run: Run }
  | { type: "done"; run: Run };
