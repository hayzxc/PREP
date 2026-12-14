export function browserNotificationsSupported(): boolean {
  return typeof window !== 'undefined' && 'Notification' in window
}

export function browserNotificationPermission(): NotificationPermission | 'unsupported' {
  return browserNotificationsSupported() ? Notification.permission : 'unsupported'
}

export async function requestBrowserNotifications(): Promise<NotificationPermission | 'unsupported'> {
  if (!browserNotificationsSupported()) {
    return 'unsupported'
  }
  return Notification.requestPermission()
}

export function showBrowserNotification(title: string, body: string, tag: string): void {
  if (!browserNotificationsSupported() || Notification.permission !== 'granted') {
    return
  }
  if (document.visibilityState === 'visible' && document.hasFocus()) {
    return
  }
  const notification = new Notification(title, { body, tag })
  notification.onclick = () => {
    window.focus()
    notification.close()
  }
}
