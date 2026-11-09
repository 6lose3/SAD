import { api } from "../../shared/api/client";
export type CampusStatus = {
  configured: boolean;
  connected: boolean;
  studentId: string;
  expiresAt?: string;
};
export type CampusLoginResult = { connected: true; expiresAt: string };
export function getCampusStatus(signal: AbortSignal) {
  return api<CampusStatus>("campus/credentials", undefined, signal);
}
export function saveCampusPassword(password: string) {
  return api<CampusStatus>(
    "campus/credentials",
    { password },
    undefined,
    "PUT",
  );
}
export function connectCampus() {
  return api<CampusLoginResult>("campus/connect", {});
}
