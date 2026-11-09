import { api } from "../../shared/api/client";
import type { WorkspaceState } from "./types";

export function getWorkspace(signal: AbortSignal) {
  return api<WorkspaceState>("workspace", undefined, signal);
}

export function saveWorkspace(workspace: WorkspaceState, signal: AbortSignal) {
  const {
    profile: _profile,
    preferences: _preferences,
    usageThreshold: _threshold,
    ...body
  } = workspace;
  return api("workspace", body, signal, "PUT");
}
