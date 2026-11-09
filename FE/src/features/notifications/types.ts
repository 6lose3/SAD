import type { Page } from "../../shared/types/navigation";

export type Notice = {
  id: string;
  title: string;
  body: string;
  type: "任务通知" | "服务动态" | "模型用量";
  time: string;
  read: boolean;
  target: Page;
  targetId?: string;
  detail?: string;
};
