import { api } from "../../shared/api/client";
import type { LoginResult, Session } from "./types";

export function getSession(signal: AbortSignal) {
  return api<Session>("session", undefined, signal);
}
export function login(credentials: { studentId: string; password: string }) {
  return api<LoginResult>("auth/login", credentials);
}
export function sendRegistrationCode(studentId: string) {
  return api<{ sent: true; email: string; retryAfter: number }>(
    "auth/register-code",
    { studentId },
  );
}
export function register(credentials: {
  studentId: string;
  password: string;
  code: string;
}) {
  return api<LoginResult>("auth/register", credentials);
}
export function logout() {
  return api("auth/logout", {});
}
