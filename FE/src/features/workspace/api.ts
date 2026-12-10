import { api } from "../../shared/api/client";
import { isTaskServiceEnabled } from "../tasks/service";
import type { WorkspaceState } from "./types";

export async function getWorkspace(signal: AbortSignal) {
  const workspace = await api<WorkspaceState>("workspace", undefined, signal);
  return {
    ...workspace,
    tasks: workspace.tasks.map((task) =>
      task.status === "运行中" &&
      !isTaskServiceEnabled(workspace.services, task.service)
        ? { ...task, status: "已暂停" as const, nextRun: undefined }
        : task,
    ),
  };
}

export function saveWorkspace(workspace: WorkspaceState, signal: AbortSignal) {
  const {
    profile: _profile,
    preferences: _preferences,
    usageThreshold: _threshold,
    services,
    ...body
  } = workspace;
  const enabledServices = services
    .filter((service) => service.enabled)
    .map((service) => service.id);
  return api("workspace", { ...body, enabledServices }, signal, "PUT");
}

export function saveAgentService(id: string, enabled: boolean) {
  return api<{ enabled: boolean }>(
    `settings/agent-services/${encodeURIComponent(id)}`,
    { enabled },
    undefined,
    "PUT",
  );
}
