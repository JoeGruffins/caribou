import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { getJSON, postJSON } from '@caribou/shared/http'
import app from '@caribou/shared/application'
import ws from '@caribou/shared/ws'
import { makeUser, resetApp } from '@caribou/shared/testUtils'
import { reportActivity } from './activity'
import { App } from './App'

vi.mock('@caribou/shared/http', () => ({ postJSON: vi.fn(), getJSON: vi.fn() }))
vi.mock('./components/MainFrame', () => ({ default: () => <div>main frame</div> }))
vi.mock('./components/UnlockForm', () => ({ default: () => <div>unlock form</div> }))
vi.mock('./components/InitWizard', () => ({ default: () => <div>init wizard</div> }))

beforeEach(() => {
  resetApp()
  vi.spyOn(ws, 'connect').mockImplementation(() => {})
  vi.spyOn(ws, 'disconnect').mockImplementation(() => {})
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.mocked(postJSON).mockReset()
  vi.mocked(getJSON).mockReset()
})

describe('App', () => {
  it('shows the unlock form when the server ends the session, but not on a failed request', async () => {
    const state = { ok: true, inited: true, termsAccepted: true, lang: app.lang, langs: [app.lang] }
    let user: any = { ...state, user: makeUser([]) }
    vi.mocked(getJSON).mockImplementation(async (addr: string) => addr === '/api/user' ? user : { ok: true, revision: 'abcdef0123' })
    render(<App />)
    expect(await screen.findByText('main frame')).toBeDefined()

    user = { ok: false, errMsg: 'network error' }
    await act(async () => { await app.fetchAppState() })
    expect(screen.queryByText('main frame')).not.toBeNull()

    user = { ...state, user: makeUser([]) }
    await act(async () => { await app.fetchAppState() })
    user = { ...state, user: null }
    await act(async () => { await app.fetchAppState() })
    expect(screen.queryByText('unlock form')).not.toBeNull()
  })
})

describe('reportActivity', () => {
  it('reports at most every 30 seconds, and only unlocked with auto-lock on', () => {
    vi.useFakeTimers()
    app.authed = true
    app.appSettings.autoLockMinutes = 0
    const stop = reportActivity()
    fireEvent.mouseMove(window)
    expect(postJSON).not.toHaveBeenCalled()

    app.appSettings.autoLockMinutes = 15
    fireEvent.mouseMove(window)
    fireEvent.keyDown(window)
    expect(postJSON).toHaveBeenCalledTimes(1)
    expect(postJSON).toHaveBeenCalledWith('/api/activity')

    vi.advanceTimersByTime(30 * 1000)
    fireEvent.keyDown(window)
    expect(postJSON).toHaveBeenCalledTimes(2)

    vi.advanceTimersByTime(30 * 1000)
    app.authed = false
    fireEvent.keyDown(window)
    app.authed = true
    stop()
    fireEvent.keyDown(window)
    expect(postJSON).toHaveBeenCalledTimes(2)
  })
})
