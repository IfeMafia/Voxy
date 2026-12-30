import { useState, useEffect, useCallback } from "react";
import { toast } from "@/components/ui/toast";
import { useUserStore } from "@/store/useUserStore";
import { apiFetch, api } from "@/lib/api";
import { setAuthToken, clearAuthToken } from "@/lib/auth-token";

const getFriendlyErrorMessage = (err, fallback = "An unexpected error occurred") => {
  const message = typeof err === "string" ? err : err?.message;
  if (!message || message.includes("Failed to fetch") || message.includes("NetworkError") || message === "Load failed") {
    return "Network error. Please check your internet connection and try again.";
  }
  return message || fallback;
};

export const useAuth = () => {
  const { user, setUser, clearUser, hasHydrated } = useUserStore();
  const [loading, setLoading] = useState(!user);
  const [error, setError] = useState(null);

  useEffect(() => {
    if (!hasHydrated) return;

    if (user) {
      setLoading(false);
      return;
    }

    const fetchUser = async () => {
      try {
        const data = await apiFetch("/auth/me", { skipAuthRedirect: true });
        if (data?.business || data) {
          const profile = data?.business || data;
          setUser(profile);
        } else {
          clearUser();
        }
      } catch (err) {
        console.warn("Session check notice:", err);
        clearUser();
      } finally {
        setLoading(false);
      }
    };
    fetchUser();
  }, [hasHydrated, user, setUser, clearUser]);

  const register = useCallback(async ({ email, password, name }) => {
    setLoading(true);
    setError(null);
    try {
      const data = await api.post("/auth/signup", { email, password, name });

      if (data?.token) {
        setAuthToken(data.token);
      }
      if (data?.business) {
        setUser(data.business);
      }

      toast.success("Account created successfully!");
      return { success: true, data };
    } catch (err) {
      const errorMsg = getFriendlyErrorMessage(err, "Registration failed");
      setError(errorMsg);
      toast.error(errorMsg);
      return { success: false, error: errorMsg };
    } finally {
      setLoading(false);
    }
  }, [setUser]);

  const login = useCallback(async ({ email, password }) => {
    setLoading(true);
    setError(null);
    try {
      const data = await api.post("/auth/login", { email, password });

      if (data?.token) {
        setAuthToken(data.token);
      }
      if (data?.business) {
        setUser(data.business);
      }

      toast.success("Welcome back!");
      return { success: true, data, user: data?.business };
    } catch (err) {
      const errorMsg = getFriendlyErrorMessage(err, "Login failed");
      setError(errorMsg);
      toast.error(errorMsg);
      return { success: false, error: errorMsg };
    } finally {
      setLoading(false);
    }
  }, [setUser]);

  const logout = useCallback(async () => {
    try {
      await apiFetch("/auth/logout", { method: "POST", skipAuthRedirect: true }).catch(() => {});
      clearAuthToken();
      clearUser();
      toast.success("Logged out successfully");
      window.location.href = "/login";
    } catch (error) {
      toast.error("Error logging out");
    }
  }, [clearUser]);

  const refreshSession = useCallback(async () => {
    try {
      const data = await apiFetch("/auth/me", { skipAuthRedirect: true });
      if (data?.business || data) {
        setUser(data?.business || data);
      } else {
        clearUser();
      }
    } catch (err) {
      clearUser();
    }
  }, [setUser, clearUser]);

  const forgotPassword = useCallback(async (email) => {
    setLoading(true);
    setError(null);
    try {
      const data = await api.post("/auth/forgot-password", { email });

      toast.success("Verification code sent to your email!");
      return { success: true, message: data?.message };
    } catch (err) {
      const errorMsg = getFriendlyErrorMessage(err, "Failed to send verification code");
      setError(errorMsg);
      toast.error(errorMsg);
      return { success: false, error: errorMsg };
    } finally {
      setLoading(false);
    }
  }, []);

  const verifyOtp = useCallback(async ({ email, otp }) => {
    setLoading(true);
    setError(null);
    try {
      await api.post("/auth/verify-otp", { email, otp });

      return { success: true };
    } catch (err) {
      const errorMsg = getFriendlyErrorMessage(err, "Failed to verify code");
      setError(errorMsg);
      toast.error(errorMsg);
      return { success: false, error: errorMsg };
    } finally {
      setLoading(false);
    }
  }, []);

  const resetPassword = useCallback(async ({ email, otp, newPassword }) => {
    setLoading(true);
    setError(null);
    try {
      await api.post("/auth/reset-password", { email, otp, newPassword });

      toast.success("Password reset successfully! You can now sign in.");
      return { success: true };
    } catch (err) {
      const errorMsg = getFriendlyErrorMessage(err, "Failed to reset password");
      setError(errorMsg);
      toast.error(errorMsg);
      return { success: false, error: errorMsg };
    } finally {
      setLoading(false);
    }
  }, []);

  return {
    user,
    loading,
    error,
    register,
    login,
    logout,
    forgotPassword,
    verifyOtp,
    resetPassword,
    setUser,
    refreshSession,
  };
};
