export type Service = {
  id: string;
  name: string;
  subtitle: string;
  category: string;
  icon: string;
  color: string;
  description: string;
  enabled: boolean;
  author: string;
  version: string;
  tools: string[];
  permission: string;
  health: "正常" | "维护中";
  url?: string;
  owned?: boolean;
  review?: "待审核" | "已公开" | "私有" | "已下架";
};
