import { api } from "./api.ts";

export type User = {
  id: string;
  email: string;
  name: string;
  role: "user" | "admin";
};

export type Credentials = { email: string; password: string };

export function register(input: Credentials & { name: string }): Promise<User> {
  return api<User>("/auth/register", { method: "POST", body: input });
}

export function login(input: Credentials): Promise<User> {
  return api<User>("/auth/login", { method: "POST", body: input });
}
