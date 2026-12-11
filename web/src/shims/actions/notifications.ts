// Dibuat otomatis dari app/actions/notifications.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const sendNotification = (...args: any[]): Promise<any> => callAction("notifications.sendNotification", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const markNotificationRead = (...args: any[]): Promise<any> => callAction("notifications.markNotificationRead", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const deleteNotification = (...args: any[]): Promise<any> => callAction("notifications.deleteNotification", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const deleteReadNotifications = (...args: any[]): Promise<any> => callAction("notifications.deleteReadNotifications", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const markAllNotificationsRead = (...args: any[]): Promise<any> => callAction("notifications.markAllNotificationsRead", args);
