import type { WorkspaceState } from "./types";

export const emptyWorkspace: WorkspaceState = {
  services: [],
  tasks: [],
  models: [],
  notices: [],
  profile: {
    name: "",
    email: "",
    department: "",
    grade: "",
    avatar: "",
  },
  defaultModel: "",
  sidebarCollapsed: false,
  preferences: {
    tasks: false,
    services: false,
    quota: false,
    mail: false,
  },
  usageThreshold: 80,
};
