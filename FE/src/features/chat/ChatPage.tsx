import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  Copy,
  LoaderCircle,
  MessageSquare,
  Pencil,
  Sparkles,
  ThumbsDown,
  Trash2,
} from "lucide-react";
import { MarkdownReply } from "./MarkdownReply";
import { Icon } from "../../shared/ui/Icon";
import { Modal } from "../../shared/ui/Modal";
import type { Conversation, Message, Run } from "./types";
import type { Profile } from "../settings/types";

type Props = {
  activeChat?: Conversation & { messages: Message[] };
  busy: string | null;
  profile: Profile;
  composer: ReactNode;
  send: (question: string) => void;
  toast: (message: string) => void;
  openFeedback: (id: string) => void;
  deleteChat: (id: string) => void;
  ready: boolean;
  latestRun?: Run | null;
  hasMore: boolean;
  loadingMore: boolean;
  loadMore: () => void;
  rename: (title: string, onSuccess: () => void) => void;
  renaming: boolean;
};

const suggestions = [
  { icon: "calendar", title: "查询当前学期", question: "查询当前学期" },
  { icon: "graduation", title: "查询我的成绩", question: "查询我的成绩" },
  { icon: "graduation", title: "查询课表", question: "查询我的课表" },
];

export default function ChatPage({
  activeChat,
  busy,
  profile,
  composer,
  send,
  toast,
  openFeedback,
  deleteChat,
  ready,
  latestRun,
  hasMore,
  loadingMore,
  loadMore,
  rename,
  renaming,
}: Props) {
  const messageEnd = useRef<HTMLDivElement>(null);
  const [editingTitle, setEditingTitle] = useState<string | null>(null);

  useEffect(() => {
    messageEnd.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [
    activeChat?.messages.at(-1)?.id,
    activeChat?.messages.at(-1)?.content,
    busy,
  ]);

  if (!activeChat) {
    return (
      <div className="home-page">
        <section className="home-assistant" aria-labelledby="welcome-title">
          <h1 id="welcome-title">今天有什么可以帮你？</h1>
          {composer}
          <div className="suggestion-list" aria-label="推荐提问">
            {suggestions.map((suggestion) => (
              <button
                className="suggestion-button"
                key={suggestion.title}
                disabled={!!busy || !ready}
                onClick={() => send(suggestion.question)}
              >
                <Icon name={suggestion.icon} size={16} />
                <span>{suggestion.title}</span>
              </button>
            ))}
          </div>
        </section>
        <footer className="home-footer">
          <span>查询结果由当前教务会话提供</span>
          <button onClick={() => openFeedback("产品反馈")}>意见反馈</button>
        </footer>
      </div>
    );
  }

  return (
    <div className="conversation">
      <div className="conversation-heading">
        <div>
          <MessageSquare size={18} />
          <h2>{activeChat.title}</h2>
        </div>
        <button
          className="icon-button"
          aria-label="重命名对话"
          onClick={() => setEditingTitle(activeChat.title)}
        >
          <Pencil size={16} />
        </button>
        <button
          className="icon-button danger"
          aria-label="删除当前对话"
          onClick={() => deleteChat(activeChat.id)}
        >
          <Trash2 size={17} />
        </button>
      </div>
      <div className="messages">
        {hasMore && (
          <button className="button" disabled={loadingMore} onClick={loadMore}>
            {loadingMore ? "正在加载…" : "加载更早的消息"}
          </button>
        )}
        {activeChat.messages.map((message) => (
          <article className={`message ${message.role}`} key={message.id}>
            {message.role === "assistant" && (
              <span className="assistant-avatar">
                <Sparkles size={19} />
              </span>
            )}
            <div className="message-body">
              {message.role === "assistant" && (
                <div className="message-author">
                  济事通 <span>{activeChat.model}</span>
                </div>
              )}
              {message.role === "assistant" ? (
                <MarkdownReply content={message.content} />
              ) : (
                <div className="message-text">{message.content}</div>
              )}
              {message.source && (
                <div className="message-source">
                  <span>{message.source}</span>
                  <span>
                    获取于{" "}
                    {message.time ||
                      new Date(message.createdAt).toLocaleString("zh-CN")}
                  </span>
                </div>
              )}
              {message.role === "assistant" && (
                <div className="message-actions">
                  <button
                    className="icon-button"
                    aria-label="复制回复"
                    onClick={() => {
                      navigator.clipboard
                        ?.writeText(message.content)
                        .then(() => toast("回复已复制"))
                        .catch(() => toast("浏览器未允许剪贴板访问"));
                    }}
                  >
                    <Copy size={14} />
                  </button>
                  <button
                    className="icon-button"
                    aria-label="反馈此回复"
                    onClick={() => openFeedback(message.id)}
                  >
                    <ThumbsDown size={14} />
                  </button>
                  <small>
                    {message.time ||
                      new Date(message.createdAt).toLocaleString("zh-CN")}
                  </small>
                </div>
              )}
            </div>
            {message.role === "user" && (
              <span className="avatar small">
                {profile.name.slice(0, 1) || "我"}
              </span>
            )}
          </article>
        ))}
        {busy === activeChat.id && (
          <div className="generating">
            <LoaderCircle size={17} className="spin" />
            正在查询并生成回复…
          </div>
        )}
        {latestRun?.status === "failed" && (
          <p role="status">
            上次生成失败（{latestRun.errorCode}），已保存你的问题。
          </p>
        )}
        {latestRun?.status === "canceled" && (
          <p role="status">
            {latestRun.errorCode === "SERVER_RESTARTED"
              ? "服务重启，上次生成已中断。"
              : "上次生成已停止。"}
          </p>
        )}
        <div ref={messageEnd} />
      </div>
      {editingTitle !== null && (
        <Modal title="重命名对话" onClose={() => setEditingTitle(null)}>
          <form
            onSubmit={(event) => {
              event.preventDefault();
              rename(editingTitle.trim(), () => setEditingTitle(null));
            }}
          >
            <label className="field">
              对话标题
              <input
                autoFocus
                required
                maxLength={100}
                value={editingTitle}
                onChange={(event) => setEditingTitle(event.target.value)}
              />
            </label>
            <div className="modal-footer">
              <button
                className="button primary"
                disabled={renaming || !editingTitle.trim()}
              >
                保存
              </button>
            </div>
          </form>
        </Modal>
      )}
      <div className="conversation-composer">
        {composer}
        <p>重要信息请结合数据来源并以学校官方通知为准。</p>
      </div>
    </div>
  );
}
