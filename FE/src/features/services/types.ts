export type Service = {
  id: string;
  name: string;
  icon: string;
  color: string;
  description: string;
  enabled: boolean;
  agentEnabled: boolean;
  tools: string[];
  permission: string;
};
