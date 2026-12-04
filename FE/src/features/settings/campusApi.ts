import { api } from "../../shared/api/client";
export type CampusStatus = {
  configured: boolean;
  studentId: string;
};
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
