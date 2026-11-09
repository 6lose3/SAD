export type Identity = {
  id: string;
  studentId: string;
  expiresAt: string;
  mode: string;
};
export type Session =
  | { authenticated: false }
  | { authenticated: true; user: Identity };
export type LoginResult = { authenticated: true; user: Identity };
