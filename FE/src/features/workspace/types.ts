import type { Service } from "../services/types";
import type { Task } from "../tasks/types";
import type { Model, Profile, Preferences } from "../settings/types";
import type { Notice } from "../notifications/types";

export type WorkspaceState = {
  services: Service[];
  tasks: Task[];
  models: Model[];
  notices: Notice[];
  profile: Profile;
  defaultModel: string;
  sidebarCollapsed: boolean;
  preferences: Preferences;
  usageThreshold: number;
};
