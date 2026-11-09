export type Model = {
  id: string;
  name: string;
  description: string;
  custom: boolean;
  enabled: boolean;
  url?: string;
};

export type Profile = {
  name: string;
  email: string;
  department: string;
  grade: string;
  avatar: string;
};

export type Preferences = {
  tasks: boolean;
  services: boolean;
  quota: boolean;
  mail: boolean;
};

export type SettingsSection =
  | "profile"
  | "security"
  | "notifications"
  | "models"
  | "usage";
