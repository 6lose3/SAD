import { useState } from "react";
import { ArrowRight, ChevronRight, MessageSquare, Search } from "lucide-react";
import { Icon } from "../../shared/ui/Icon";
import { Modal } from "../../shared/ui/Modal";
import type { Page } from "../../shared/types/navigation";
import { useConversations } from "../chat/useConversations";

type Props = {
  open: boolean;
  userId: string | null;
  pages: { page: Page; title: string; icon: string }[];
  navigate: (page: Page, id?: string) => void;
  onClose: () => void;
};

export default function SearchDialog({
  open,
  userId,
  pages,
  navigate,
  onClose,
}: Props) {
  const [query, setQuery] = useState("");
  const conversations = useConversations(userId, query, open);
  const chats = conversations.data?.pages.flatMap((page) => page.items) ?? [];

  function closeSearch() {
    onClose();
    setQuery("");
  }

  if (!open) return null;

  return (
    <Modal
      title="搜索你的工作空间"
      subtitle="查找历史对话，或快速前往校园服务。"
      onClose={closeSearch}
    >
      <div className="command-search">
        <Search size={20} />
        <input
          aria-label="搜索工作空间"
          placeholder="输入关键词…"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          autoFocus
        />
        <kbd>ESC</kbd>
      </div>
      <div className="command-results">
        <span className="small-label">快捷入口</span>
        {pages
          .filter((page) => page.title.includes(query))
          .map((page) => (
            <button
              key={page.page}
              onClick={() => {
                navigate(page.page);
                closeSearch();
              }}
            >
              <Icon name={page.icon} size={17} />
              {page.title}
              <ChevronRight size={15} />
            </button>
          ))}
        <span className="small-label">历史对话</span>
        {chats.map((chat) => (
          <button
            key={chat.id}
            onClick={() => {
              navigate("chat", chat.id);
              closeSearch();
            }}
          >
            <MessageSquare size={17} />
            <span>{chat.title}</span>
            <ArrowRight size={15} />
          </button>
        ))}
        {conversations.isLoading && <p role="status">正在搜索…</p>}
        {conversations.error && (
          <p role="alert">{conversations.error.message}</p>
        )}
        {conversations.isSuccess && !chats.length && (
          <p className="muted">没有匹配的历史对话</p>
        )}
        {conversations.hasNextPage && (
          <button
            disabled={conversations.isFetchingNextPage}
            onClick={() => void conversations.fetchNextPage()}
          >
            更多结果
          </button>
        )}
      </div>
    </Modal>
  );
}
