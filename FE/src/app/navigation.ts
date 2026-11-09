import type { Page } from "../shared/types/navigation";
import type { SettingsSection } from "../features/settings/types";

export type AppRoute = {
  page: Page;
  chatId: string | null;
  itemId: string | null;
  settingsSection: SettingsSection;
};

export type Navigate = (page: Page, id?: string) => void;

export const navigation: { page: Page; title: string; icon: string }[] = [
  { page: "services", title: "MCP 服务", icon: "shapes" },
  { page: "tasks", title: "定时任务", icon: "clock" },
];

export const pageNames: Record<Page, string> = {
  chat: "对话助手",
  services: "MCP 服务",
  tasks: "定时任务",
  notifications: "通知中心",
  settings: "个人设置",
};

export function readRoute(): AppRoute {
  const [route, id] = location.hash.replace(/^#\/?/, "").split("/");
  const normalizedRoute = route === "models" ? "settings" : route;
  const page: Page =
    normalizedRoute && Object.hasOwn(pageNames, normalizedRoute)
      ? (normalizedRoute as Page)
      : "chat";
  const sections: SettingsSection[] = [
    "profile",
    "security",
    "notifications",
    "models",
    "usage",
  ];
  const settingsSection: SettingsSection =
    route === "models"
      ? "models"
      : sections.includes(id as SettingsSection)
        ? (id as SettingsSection)
        : "profile";

  return {
    page,
    chatId: page === "chat" && id ? id : null,
    itemId: id || null,
    settingsSection,
  };
}

export const searchPages = (Object.entries(pageNames) as [Page, string][]).map(
  ([page, title]) => ({
    page,
    title,
    icon:
      navigation.find((item) => item.page === page)?.icon ||
      (page === "chat" ? "chat" : page === "settings" ? "settings" : "bell"),
  }),
);
