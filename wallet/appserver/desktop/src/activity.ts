import app from '@caribou/shared/application'
import { postJSON } from '@caribou/shared/http'

const activityEvents = ['mousemove', 'mousedown', 'wheel', 'keydown', 'touchstart']
// reportInterval is the least time between reports, well under the shortest
// auto-lock time that can be picked.
const reportInterval = 30 * 1000

/*
 * reportActivity tells the server when the mouse or keyboard is used, which is
 * what holds off auto-lock. It sends nothing while locked or with auto-lock
 * off. Returns a function that stops it.
 */
export function reportActivity (): () => void {
  let last = 0
  const report = () => {
    if (!app.authed || !app.appSettings.autoLockMinutes) return
    const now = Date.now()
    if (now - last < reportInterval) return
    last = now
    postJSON('/api/activity')
  }
  for (const e of activityEvents) window.addEventListener(e, report, { capture: true, passive: true })
  return () => {
    for (const e of activityEvents) window.removeEventListener(e, report, { capture: true })
  }
}
