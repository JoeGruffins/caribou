import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { postJSON } from '@caribou/shared/http'
import app from '@caribou/shared/application'
import { resetApp } from '@caribou/shared/testUtils'
import Settings from './Settings'

vi.mock('@caribou/shared/http', () => ({ postJSON: vi.fn(), getJSON: vi.fn() }))

beforeEach(() => {
  resetApp()
})

afterEach(() => {
  cleanup()
  vi.mocked(postJSON).mockReset()
})

const toggle = () => screen.getByRole('switch', { name: /require password to send/i })

describe('Settings > SendPasswordRow', () => {
  it('asks for the password to turn it off and stays on until accepted', async () => {
    app.appSettings.sendRequiresPassword = true
    vi.mocked(postJSON).mockResolvedValueOnce({ ok: false, errMsg: 'wrong password' }).mockResolvedValueOnce({ ok: true })
    render(<Settings />)

    fireEvent.click(toggle())
    expect(postJSON).not.toHaveBeenCalled()
    expect(toggle().getAttribute('aria-checked')).toBe('true')

    const enter = (pw: string) => {
      fireEvent.change(screen.getByLabelText('Current password'), { target: { value: pw } })
      fireEvent.click(screen.getByRole('button', { name: 'Turn off' }))
    }
    enter('wrong')
    expect(await screen.findByText('wrong password')).toBeDefined()
    expect(toggle().getAttribute('aria-checked')).toBe('true')

    enter('hunter22')
    await waitFor(() => expect(toggle().getAttribute('aria-checked')).toBe('false'))
    expect(postJSON).toHaveBeenLastCalledWith('/api/setsendrequirespassword', { require: false, pass: 'hunter22' })
    expect(app.appSettings.sendRequiresPassword).toBe(false)
    expect(screen.queryByLabelText('Current password')).toBeNull()
  })
})
