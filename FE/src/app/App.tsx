import { useEffect, useState } from "react";
import { Toast } from "../shared/ui/Toast";
import { emptyWorkspace } from "../features/workspace/initialState";
import { useWorkspaceState } from "../features/workspace/useWorkspaceState";
import { useHashRoute } from "./useHashRoute";
import { useToast } from "../shared/hooks/useToast";
import { useChatController } from "../features/chat/useChatController";
import { useWorkspaceActions } from "../features/workspace/useWorkspaceActions";
import Sidebar from "./layout/Sidebar";
import TopBar from "./layout/TopBar";
import Composer from "../features/chat/Composer";
import AppPages from "./AppPages";
import AboutDialog from "./AboutDialog";
import SearchDialog from "../features/workspace/SearchDialog";
import FeedbackDialog from "../features/workspace/FeedbackDialog";
import DeleteConversationDialog from "../features/chat/DeleteConversationDialog";
import { searchPages } from "./navigation";
import OAuthConsent from "../features/auth/OAuthConsent";
import LoginPage from "../features/auth/LoginPage";

export default function App() {
  const { route, navigate } = useHashRoute();
  const {
    text: toastText,
    error: toastError,
    show: toast,
    dismiss: dismissToast,
  } = useToast();
  const {
    workspace,
    setWorkspace,
    authenticated,
    userId,
    error: workspaceError,
  } = useWorkspaceState();
  const state = workspace || emptyWorkspace;
  const actions = useWorkspaceActions(state, setWorkspace, toast);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [isMobile, setIsMobile] = useState(
    () => window.matchMedia("(max-width: 760px)").matches,
  );
  const [searchOpen, setSearchOpen] = useState(false);
  const [deleteChat, setDeleteChat] = useState<string | null>(null);
  const [about, setAbout] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);
  const unread = state.notices.filter((notice) => !notice.read).length;
  const routeKey = [
    route.page,
    route.chatId,
    route.itemId,
    route.settingsSection,
  ].join(":");
  const chat = useChatController({
    userId,
    chatId: route.chatId,
    routeKey,
    navigate,
    toast,
  });

  useEffect(() => {
    const media = window.matchMedia("(max-width: 760px)");
    const update = () => setIsMobile(media.matches);
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, []);

  useEffect(() => setMobileOpen(false), [routeKey]);

  useEffect(() => {
    const key = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key === "k") {
        event.preventDefault();
        setSearchOpen((current) => !current);
      }
      if (event.key === "Escape") setMobileOpen(false);
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);

  useEffect(() => {
    if (workspace && !authenticated && location.hash) {
      history.replaceState(null, "", location.pathname + location.search);
    }
  }, [authenticated, workspace]);

  useEffect(() => {
    if (
      authenticated &&
      route.page === "settings" &&
      route.itemId &&
      route.itemId !== route.settingsSection
    ) {
      navigate("settings", route.settingsSection);
    }
  }, [authenticated, navigate, route]);

  useEffect(() => {
    if (workspaceError) toast(workspaceError);
  }, [toast, workspaceError]);

  const composer = (
    <Composer
      input={chat.input}
      setInput={chat.setInput}
      send={() => chat.send()}
      busy={!!chat.busy}
      disabled={!chat.ready || chat.stopping}
      stop={chat.stop}
      activeModel={chat.activeModel}
      openServices={() => navigate("services")}
      attachments={chat.attachments}
      setAttachments={chat.setAttachments}
      textareaRef={chat.composerRef}
    />
  );

  if (!workspace) {
    return (
      <div className="app-loading" role={workspaceError ? "alert" : "status"}>
        {workspaceError || "正在加载工作空间…"}
      </div>
    );
  }

  if (!authenticated) return <LoginPage />;

  const oauthRequest = new URLSearchParams(location.search).get(
    "oauth_request",
  );
  if (oauthRequest) return <OAuthConsent requestId={oauthRequest} />;

  return (
    <div
      className={`app-shell ${state.sidebarCollapsed ? "sidebar-collapsed" : ""}`}
    >
      <Sidebar
        route={route}
        conversations={chat.conversations}
        profile={state.profile}
        unread={unread}
        collapsed={state.sidebarCollapsed}
        setCollapsed={actions.setCollapsed}
        isMobile={isMobile}
        mobileOpen={mobileOpen}
        setMobileOpen={setMobileOpen}
        navigate={navigate}
        newChat={chat.newChat}
        openSearch={() => setSearchOpen(true)}
        deleteChat={setDeleteChat}
      />
      <div className="main-shell">
        <TopBar
          page={route.page}
          openMobileNavigation={() => setMobileOpen(true)}
          openAbout={() => setAbout(true)}
        />
        <main
          className={`main-content ${route.page === "chat" && chat.activeChat ? "conversation-mode" : ""}`}
          id="main-content"
        >
          <AppPages
            route={route}
            navigate={navigate}
            state={state}
            actions={actions}
            chat={chat}
            composer={composer}
            toast={toast}
            openFeedback={setFeedback}
            deleteChat={setDeleteChat}
          />
        </main>
      </div>

      {toastText && (
        <Toast text={toastText} error={toastError} onDismiss={dismissToast} />
      )}

      <SearchDialog
        open={searchOpen}
        userId={userId}
        pages={searchPages}
        navigate={navigate}
        onClose={() => setSearchOpen(false)}
      />
      {deleteChat && (
        <DeleteConversationDialog
          conversationId={deleteChat}
          removeConversation={chat.remove}
          deleting={chat.deleting}
          toast={toast}
          onClose={() => setDeleteChat(null)}
        />
      )}
      {about && <AboutDialog onClose={() => setAbout(false)} />}
      {feedback && (
        <FeedbackDialog
          addNotice={actions.addNotice}
          toast={toast}
          onClose={() => setFeedback(null)}
        />
      )}
    </div>
  );
}
