import { api } from "./api";
import { Semester, User } from "../types";

export interface LoginResponse {
  status: string;
  message: string;
  token: string;
  user: User;
  active_semester?: Semester | null;
}

export const authService = {
  async login(identifier: string, password: string): Promise<LoginResponse> {
    const res = await api.post<LoginResponse>("/auth/login", {
      identifier,
      password,
    });
    if (res.token) {
      localStorage.setItem("rapor_token", res.token);
      localStorage.setItem("rapor_user", JSON.stringify(res.user));
      if (res.active_semester) {
        localStorage.setItem("rapor_active_semester", JSON.stringify(res.active_semester));
      } else {
        localStorage.removeItem("rapor_active_semester");
      }
    }
    return res;
  },

  async changePassword(
    oldPassword: string,
    newPassword: string,
  ): Promise<{ message: string }> {
    return api.post("/auth/change-password", {
      old_password: oldPassword,
      new_password: newPassword,
    });
  },

  async getMe(): Promise<{ user: User; active_semester?: Semester | null }> {
    const res = await api.get<{ user: User; active_semester?: Semester | null }>("/auth/me", {
      bypassCache: true,
    });
    localStorage.setItem("rapor_user", JSON.stringify(res.user));
    if (res.active_semester !== undefined) {
      if (res.active_semester) {
        localStorage.setItem("rapor_active_semester", JSON.stringify(res.active_semester));
      } else {
        localStorage.removeItem("rapor_active_semester");
      }
    }
    return res;
  },

  logout(): void {
    localStorage.removeItem("rapor_token");
    localStorage.removeItem("rapor_user");
    localStorage.removeItem("rapor_active_semester");
  },
};
