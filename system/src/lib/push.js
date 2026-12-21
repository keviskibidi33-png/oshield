import { Capacitor } from '@capacitor/core'
import { PushNotifications } from '@capacitor/push-notifications'
import { api } from './api'
import { getRegisteredDeviceId } from './deviceKey'

export async function initPushNotifications({ onIncidentPush, onVMDownPush }) {
  if (!Capacitor.isNativePlatform()) return

  const perm = await PushNotifications.requestPermissions()
  if (perm.receive !== 'granted') return

  await PushNotifications.register()

  PushNotifications.addListener('registration', async (token) => {
    try {
      await api.post('/devices/fcm', {
        device_id: getRegisteredDeviceId(),
        fcm_token: token.value,
      })
    } catch {
      // retry next foreground if offline
    }
  })

  PushNotifications.addListener('pushNotificationActionPerformed', (event) => {
    const data = event?.notification?.data || {}
    if (data.type === 'vm_down' && onVMDownPush) {
      onVMDownPush(data.id)
    } else if (data.id && onIncidentPush) {
      onIncidentPush(data.id)
    }
  })
}
