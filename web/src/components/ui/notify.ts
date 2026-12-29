import { Toast } from "@base-ui/react/toast";

/** One manager for the app, so mutation callbacks outside React can show toasts. */
export const toastManager = Toast.createToastManager();

export function notifySuccess(title: string, description?: string) {
  toastManager.add({ description, title, type: "success" });
}

export function notifyError(title: string, description?: string) {
  toastManager.add({ description, priority: "high", timeout: 8000, title, type: "error" });
}
