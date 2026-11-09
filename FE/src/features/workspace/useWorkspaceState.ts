import { useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { getSession } from "../auth/api";
import { AUTH_CHANGED_EVENT } from "../auth/session";
import { getWorkspace, saveWorkspace } from "./api";
import { ApiError } from "../../shared/api/errors";
import { emptyWorkspace } from "./initialState";
import { type WorkspaceState } from "./types";

export function useWorkspaceState() {
  const queryClient = useQueryClient();
  const [workspace, setWorkspace] = useState<WorkspaceState>();
  const [authenticated, setAuthenticated] = useState(false);
  const [userId, setUserId] = useState<string | null>(null);
  const [error, setError] = useState("");
  const loaded = useRef(false);

  useEffect(() => {
    let controller = new AbortController();
    const load = () => {
      queryClient.clear();
      setError("");
      setWorkspace(undefined);
      setAuthenticated(false);
      setUserId(null);
      controller.abort();
      controller = new AbortController();
      loaded.current = false;
      void getSession(controller.signal)
        .then(async (session) => {
          setAuthenticated(session.authenticated);
          setUserId(session.authenticated ? session.user.studentId : null);
          if (!session.authenticated) return emptyWorkspace;
          return getWorkspace(controller.signal);
        })
        .then((state) => {
          loaded.current = true;
          setWorkspace(state);
        })
        .catch((reason: unknown) => {
          if (reason instanceof Error && reason.name === "AbortError") return;
          setError(
            reason instanceof ApiError
              ? reason.fault.message
              : "无法从服务器加载工作空间。",
          );
        });
    };
    load();
    window.addEventListener(AUTH_CHANGED_EVENT, load);
    return () => {
      controller.abort();
      window.removeEventListener(AUTH_CHANGED_EVENT, load);
    };
  }, [queryClient]);

  useEffect(() => {
    if (!workspace || !authenticated || !loaded.current) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      void saveWorkspace(workspace, controller.signal)
        .then(() => setError(""))
        .catch((reason: unknown) => {
          if (reason instanceof Error && reason.name === "AbortError") return;
          setError(
            reason instanceof ApiError
              ? reason.fault.message
              : "工作空间保存失败。",
          );
        });
    }, 250);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [authenticated, workspace]);

  return { workspace, setWorkspace, authenticated, userId, error };
}
