import type { Dispatch, ReactNode, SetStateAction } from "react";
import type { WorkspaceState } from "../features/workspace/types";
import type { AppRoute, Navigate } from "./navigation";
import type { ChatController } from "../features/chat/useChatController";
import type { WorkspaceActions } from "../features/workspace/useWorkspaceActions";
import ChatPage from "../features/chat/ChatPage";
import ServicesPage from "../features/services/ServicesPage";
import TasksPage from "../features/tasks/TasksPage";
import NotificationsPage from "../features/notifications/NotificationsPage";
import SettingsPage from "../features/settings/SettingsPage";

type Props = {
  route: AppRoute;
  navigate: Navigate;
  state: WorkspaceState;
  actions: WorkspaceActions;
  chat: ChatController;
  composer: ReactNode;
  toast: (message: string, error?: boolean) => void;
  openFeedback: Dispatch<SetStateAction<string | null>>;
  deleteChat: Dispatch<SetStateAction<string | null>>;
};

export default function AppPages({
  route,
  navigate,
  state,
  actions,
  chat,
  composer,
  toast,
  openFeedback,
  deleteChat,
}: Props) {
  if (route.page === "chat") {
    if (chat.runtimeError)
      return <p role="alert">{chat.runtimeError.message}</p>;
    if (route.chatId && chat.history.isLoading)
      return <p role="status">正在加载对话…</p>;
    if (route.chatId && chat.history.error)
      return <p role="alert">{chat.history.error.message}</p>;
    return (
      <ChatPage
        activeChat={chat.activeChat}
        busy={chat.busy}
        profile={state.profile}
        composer={composer}
        send={chat.send}
        toast={toast}
        openFeedback={openFeedback}
        deleteChat={deleteChat}
        ready={chat.ready}
        latestRun={chat.latestRun}
        hasMore={chat.history.hasNextPage}
        loadingMore={chat.history.isFetchingNextPage}
        loadMore={() => void chat.history.fetchNextPage()}
        rename={chat.rename}
        renaming={chat.renaming}
      />
    );
  }

  if (route.page === "services") {
    return (
      <ServicesPage
        services={state.services}
        setAgentService={actions.setAgentService}
        toast={toast}
        recordFeedback={(service, content) =>
          actions.addNotice(`${service}的问题反馈已记录`, content, "services")
        }
        selectedId={route.itemId}
        onCloseDetail={() => navigate("services")}
      />
    );
  }

  if (route.page === "tasks") {
    return (
      <TasksPage
        tasks={state.tasks}
        setTasks={actions.setTasks}
        services={state.services}
        toggleService={actions.toggleService}
        models={state.models}
        toast={toast}
        selectedId={route.itemId}
        onCloseDetail={() => navigate("tasks")}
      />
    );
  }

  if (route.page === "notifications") {
    return (
      <NotificationsPage
        notices={state.notices}
        setNotices={actions.setNotices}
        navigate={navigate}
      />
    );
  }

  return (
    <SettingsPage
      profile={state.profile}
      setProfile={actions.setProfile}
      section={route.settingsSection}
      onSectionChange={(section) => navigate("settings", section)}
      preferences={state.preferences}
      setPreferences={actions.fieldSetter("preferences")}
      usageThreshold={state.usageThreshold}
      setUsageThreshold={actions.fieldSetter("usageThreshold")}
      toast={toast}
    />
  );
}
