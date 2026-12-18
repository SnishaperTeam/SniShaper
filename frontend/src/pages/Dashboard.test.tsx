import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, waitFor } from '@testing-library/react'
import * as bindings from '../api/bindings'
import { toast } from '../lib/toast'
import Dashboard from './Dashboard'

vi.mock('../api/bindings', () => ({
  GetProxyMode: vi.fn(async () => 'MITM'),
  IsProxyRunning: vi.fn(async () => false),
  GetSystemProxyStatus: vi.fn(async () => ({ Enabled: false, Managed: false })),
  GetListenPort: vi.fn(async () => 8080),
  GetListenAddress: vi.fn(async () => '127.0.0.1'),
  GetPortOccupant: vi.fn(async () => null),
  KillPortOccupant: vi.fn(async () => {}),
  GetTUNConfig: vi.fn(async () => ({ mtu: 9000, dns_hijack: true })),
  GetTUNStatus: vi.fn(async () => ({ supported: true, running: false, enabled: false, message: '' })),
  GetNetworkInterfaces: vi.fn(async () => []),
  SetTUNInterface: vi.fn(async () => {}),
  StartProxy: vi.fn(async () => {}),
  StartTUN: vi.fn(async () => {}),
  StopProxy: vi.fn(async () => {}),
  StopTUN: vi.fn(async () => {}),
  EnableSystemProxy: vi.fn(async () => {}),
  DisableSystemProxy: vi.fn(async () => {}),
  GetCAInstallStatus: vi.fn(async () => ({ Installed: false, CertPath: '', Platform: 'windows' })),
  OpenCAFile: vi.fn(async () => {}),
  GetLastMigrationReport: vi.fn(async () => null),
  GetPostUpdateVersion: vi.fn(async () => ''),
  GetNotices: vi.fn(async () => []),
  OpenURL: vi.fn(async () => {}),
  EventsOn: vi.fn(() => () => {}),
  isAndroid: false,
}))

vi.mock('../App', async () => {
  const React = await import('react')
  return { SettingsCtx: React.createContext({ cache: {} }) }
})

vi.mock('../i18n/I18nContext', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}))

vi.mock('../lib/toast', () => ({
  toast: { error: vi.fn(), success: vi.fn() },
}))

function toggleButton(container: HTMLElement): HTMLButtonElement {
  const button = container.querySelector('[data-tut="proxy-toggle"]')
  if (!button) throw new Error('proxy toggle button not rendered')
  return button as HTMLButtonElement
}

describe('Dashboard proxy controls', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.mocked(bindings.IsProxyRunning).mockResolvedValue(false as never)
    vi.mocked(bindings.GetPortOccupant).mockResolvedValue(null as never)
  })

  it('starts the proxy when the current state is stopped', async () => {
    const { container } = render(<Dashboard />)
    await waitFor(() => expect(bindings.IsProxyRunning).toHaveBeenCalled())

    fireEvent.click(toggleButton(container))

    await waitFor(() => expect(bindings.StartProxy).toHaveBeenCalledTimes(1))
    expect(bindings.StopProxy).not.toHaveBeenCalled()
  })

  it('stops the proxy when the current state is running', async () => {
    vi.mocked(bindings.IsProxyRunning).mockResolvedValue(true as never)
    const { container } = render(<Dashboard />)
    await waitFor(() => expect(bindings.IsProxyRunning).toHaveBeenCalled())

    fireEvent.click(toggleButton(container))

    await waitFor(() => expect(bindings.StopProxy).toHaveBeenCalledTimes(1))
    expect(bindings.StartProxy).not.toHaveBeenCalled()
  })

  it('looks up the port occupant on a port conflict instead of showing a generic error', async () => {
    vi.mocked(bindings.StartProxy).mockRejectedValueOnce(new Error('address already in use'))
    vi.mocked(bindings.GetPortOccupant).mockResolvedValue({ port: 8080, pid: 4242, name: 'other' } as never)

    const { container } = render(<Dashboard />)
    await waitFor(() => expect(bindings.IsProxyRunning).toHaveBeenCalled())

    fireEvent.click(toggleButton(container))

    await waitFor(() => expect(bindings.GetPortOccupant).toHaveBeenCalledWith(8080))
    expect(toast.error).not.toHaveBeenCalled()
    expect(bindings.KillPortOccupant).not.toHaveBeenCalled()
  })

  it('shows an error toast when the proxy toggle fails for another reason', async () => {
    vi.mocked(bindings.StartProxy).mockRejectedValueOnce(new Error('internal backend failure'))

    const { container } = render(<Dashboard />)
    await waitFor(() => expect(bindings.IsProxyRunning).toHaveBeenCalled())

    fireEvent.click(toggleButton(container))

    await waitFor(() => expect(toast.error).toHaveBeenCalledTimes(1))
    expect(bindings.GetPortOccupant).not.toHaveBeenCalled()
  })
})
