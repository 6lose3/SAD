import { api } from "../../shared/api/client";
import type { Preferences, Profile } from "./types";

export type ProfileInput = Pick<Profile, "name" | "department" | "grade">;

export function saveProfile(profile: ProfileInput) {
  return api<ProfileInput>("settings/profile", profile, undefined, "PUT");
}

export function uploadAvatar(file: File) {
  return api<{ avatar: string }>("settings/avatar", file);
}

export function savePreferences(preferences: Preferences) {
  return api<Preferences>(
    "settings/preferences",
    preferences,
    undefined,
    "PUT",
  );
}

export function saveUsageThreshold(usageThreshold: number) {
  return api<{ usageThreshold: number }>(
    "settings/usage-threshold",
    { usageThreshold },
    undefined,
    "PUT",
  );
}
