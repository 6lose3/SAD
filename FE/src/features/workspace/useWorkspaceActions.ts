import type { Dispatch, SetStateAction } from "react";
import { type Page } from "../../shared/types/navigation";
import { type WorkspaceState } from "./types";
import { type Notice } from "../notifications/types";
import { type Profile } from "../settings/types";
import { type Service } from "../services/types";
import { legacyCampusServiceId } from "../tasks/service";
import { type Task } from "../tasks/types";
import { saveAgentService } from "./api";

type SetWorkspace = Dispatch<SetStateAction<WorkspaceState | undefined>>;

export function useWorkspaceActions(
  state: WorkspaceState,
  setWorkspace: SetWorkspace,
  toast: (message: string) => void,
) {
  function fieldSetter<K extends keyof WorkspaceState>(key: K) {
    return (action: SetStateAction<WorkspaceState[K]>) => {
      setWorkspace((current) => {
        if (!current) return current;
        const value =
          typeof action === "function"
            ? (action as (previous: WorkspaceState[K]) => WorkspaceState[K])(
                current[key],
              )
            : action;
        return { ...current, [key]: value };
      });
    };
  }

  const setServices = fieldSetter("services") as Dispatch<
    SetStateAction<Service[]>
  >;
  const setTasks = fieldSetter("tasks") as Dispatch<SetStateAction<Task[]>>;
  const setNotices = fieldSetter("notices") as Dispatch<
    SetStateAction<Notice[]>
  >;
  const setProfile = fieldSetter("profile") as Dispatch<
    SetStateAction<Profile>
  >;

  function addNotice(
    title: string,
    body: string,
    target: Page,
    type: Notice["type"] = "服务动态",
  ) {
    setNotices((current) => [
      {
        id: crypto.randomUUID(),
        title,
        body,
        type,
        time: "刚刚",
        read: false,
        target,
      },
      ...current,
    ]);
  }

  function toggleService(id: string) {
    const service = state.services.find((item) => item.id === id);
    if (!service) return;
    setServices((current) =>
      current.map((item) =>
        item.id === id ? { ...item, enabled: !item.enabled } : item,
      ),
    );
    if (service.enabled) {
      setTasks((current) =>
        current.map((task) =>
          (task.service === id || task.service === legacyCampusServiceId) &&
          task.status === "运行中"
            ? { ...task, status: "已暂停", nextRun: undefined }
            : task,
        ),
      );
    }
    addNotice(
      `${service.name}已${service.enabled ? "停用" : "启用"}`,
      service.enabled
        ? "关联运行任务已暂停，服务恢复后请手动恢复任务。"
        : "服务配置已更新。",
      "services",
    );
    toast(service.enabled ? "已停用服务，关联任务已暂停" : "服务已启用");
  }

  async function setAgentService(id: string, enabled: boolean) {
    const result = await saveAgentService(id, enabled);
    setWorkspace((current) => {
      if (!current || current.profile.email !== state.profile.email)
        return current;
      return {
        ...current,
        services: current.services.map((service) =>
          service.id === id
            ? { ...service, agentEnabled: result.enabled }
            : service,
        ),
      };
    });
  }

  return {
    fieldSetter,
    setTasks,
    setNotices,
    setProfile,
    setCollapsed: fieldSetter("sidebarCollapsed"),
    addNotice,
    toggleService,
    setAgentService,
  };
}

export type WorkspaceActions = ReturnType<typeof useWorkspaceActions>;
