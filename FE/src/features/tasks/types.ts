export type Task = {
  id: string;
  title: string;
  description: string;
  schedule: string;
  type: string;
  service: string;
  model: string;
  status: "运行中" | "已暂停" | "已完成";
  runs: number;
  notify: boolean;
  nextRun?: string;
  lastResult?: string;
};
