import type { Dispatch, SetStateAction } from "react";
import {
  Bell,
  ChevronDown,
  Ellipsis,
  PanelLeftClose,
  Plus,
  Search,
  Trash2,
} from "lucide-react";
import { Icon } from "../../shared/ui/Icon";
import type { Page } from "../../shared/types/navigation";
import type { Profile } from "../../features/settings/types";
import type { ChatController } from "../../features/chat/useChatController";
import { navigation, type AppRoute } from "../navigation";

type Props = {
  route: AppRoute;
  conversations: ChatController["conversations"];
  profile: Profile;
  unread: number;
  collapsed: boolean;
  setCollapsed: Dispatch<SetStateAction<boolean>>;
  isMobile: boolean;
  mobileOpen: boolean;
  setMobileOpen: Dispatch<SetStateAction<boolean>>;
  navigate: (page: Page, id?: string) => void;
  newChat: () => void;
  openSearch: () => void;
  deleteChat: (id: string) => void;
};

export default function Sidebar({
  route,
  conversations,
  profile,
  unread,
  collapsed,
  setCollapsed,
  isMobile,
  mobileOpen,
  setMobileOpen,
  navigate,
  newChat,
  openSearch,
  deleteChat,
}: Props) {
  const page = route.page;

  return (
    <>
      {mobileOpen && (
        <button
          className="mobile-backdrop"
          aria-label="关闭导航菜单"
          onClick={() => setMobileOpen(false)}
        />
      )}
      <aside
        id="workspace-sidebar"
        className={`sidebar ${mobileOpen ? "mobile-open" : ""}`}
      >
        <div className="brand-row">
          <button
            className="brand"
            onClick={newChat}
            aria-label="济事通首页"
            tabIndex={collapsed && !isMobile ? -1 : 0}
          >
            <img src="/jishitong.svg" alt="济事通" />
            <span>
              <strong>济事通</strong>
            </span>
          </button>
          <button
            className="brand-search icon-button"
            aria-label="搜索对话"
            title="搜索对话"
            onClick={() => {
              openSearch();
              setMobileOpen(false);
            }}
          >
            <Search size={17} />
          </button>
          <button
            className="collapse-toggle icon-button"
            aria-label={
              isMobile ? "关闭侧栏" : collapsed ? "展开侧栏" : "收起侧栏"
            }
            aria-expanded={isMobile ? mobileOpen : !collapsed}
            aria-controls="workspace-sidebar"
            aria-describedby={isMobile ? undefined : "sidebar-toggle-hint"}
            onClick={() => {
              if (isMobile) setMobileOpen(false);
              else setCollapsed((current) => !current);
            }}
          >
            <PanelLeftClose size={17} />
            <span
              id="sidebar-toggle-hint"
              className="sidebar-toggle-tooltip"
              role="tooltip"
            >
              {collapsed ? "展开侧栏" : "收起侧栏"}
            </span>
          </button>
        </div>
        <button
          className="new-chat-button"
          aria-label="开启新对话"
          onClick={newChat}
        >
          <Plus size={19} />
          <span>新对话</span>
        </button>
        <nav className="main-nav">
          {navigation.map((item) => (
            <button
              key={item.page}
              title={item.title}
              className={page === item.page ? "active" : ""}
              onClick={() => navigate(item.page)}
            >
              <Icon name={item.icon} size={19} />
              <span>{item.title}</span>
            </button>
          ))}
        </nav>
        <div className="history-heading">
          <span>最近对话</span>
          <button
            className="icon-button"
            aria-label="搜索历史对话"
            onClick={openSearch}
          >
            <Ellipsis size={17} />
          </button>
        </div>
        <div className="history-list">
          {conversations.data?.pages
            .flatMap((page) => page.items)
            .map((chat) => (
              <div
                className={`history-item ${route.chatId === chat.id ? "active" : ""}`}
                key={chat.id}
              >
                <button
                  title={chat.title}
                  onClick={() => navigate("chat", chat.id)}
                >
                  <span>{chat.title}</span>
                </button>
                <button
                  className="history-delete icon-button"
                  aria-label={`删除对话${chat.title}`}
                  onClick={() => deleteChat(chat.id)}
                >
                  <Trash2 size={13} />
                </button>
              </div>
            ))}
          {conversations.isLoading && <p role="status">正在加载对话…</p>}
          {conversations.error && (
            <p role="alert">{conversations.error.message}</p>
          )}
          {conversations.hasNextPage && (
            <button
              className="text-link"
              disabled={conversations.isFetchingNextPage}
              onClick={() => void conversations.fetchNextPage()}
            >
              更多对话
            </button>
          )}
          {conversations.isSuccess &&
            !conversations.data.pages[0].items.length && (
              <p className="history-placeholder">新的灵感，从一次对话开始</p>
            )}
        </div>
        <div className="sidebar-bottom">
          <div className="utility-nav">
            <button
              className={page === "notifications" ? "active" : ""}
              onClick={() => navigate("notifications")}
            >
              <Bell size={17} />
              <span>通知中心</span>
              {unread > 0 && <b>{unread}</b>}
            </button>
          </div>
          <button
            className="profile-button"
            aria-label="打开设置"
            title="设置"
            onClick={() => navigate("settings", "profile")}
          >
            <span className="avatar">
              {profile.avatar ? (
                <img src={profile.avatar} alt="" />
              ) : (
                profile.name.slice(0, 1) || "我"
              )}
            </span>
            <span>
              <strong>{profile.name || "同济同学"}</strong>
              <small>个人设置</small>
            </span>
            <ChevronDown size={15} />
          </button>
        </div>
      </aside>
    </>
  );
}
