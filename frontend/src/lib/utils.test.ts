import { describe, expect, it } from 'vitest'
import { extractErrorMessage, isTimeoutError, runWithConcurrency, safePromise } from './utils'

describe('extractErrorMessage', () => {
  it('keeps the message a caller can act on', () => {
    expect(extractErrorMessage(new Error('port in use'))).toBe('port in use')
    expect(extractErrorMessage(Object.assign(new Error(''), { cause: 'inner' }))).toBe('inner')
    expect(extractErrorMessage('plain failure')).toBe('plain failure')
    expect(extractErrorMessage(null)).toBe('')
  })
})

describe('isTimeoutError', () => {
  it('classifies the backend timeout prefix and not other failures', () => {
    expect(isTimeoutError('timeout: dial tcp 127.0.0.1')).toBe(true)
    expect(isTimeoutError('read: i/o timeout')).toBe(true)
    expect(isTimeoutError('connection refused')).toBe(false)
  })
})

describe('safePromise', () => {
  it('falls back on Android stub rejection and keeps a resolved value', async () => {
    await expect(safePromise(Promise.reject(new Error('stub')), { Enabled: false }))
      .resolves.toEqual({ Enabled: false })
    await expect(safePromise(Promise.resolve(7), 0)).resolves.toBe(7)
  })
})

describe('runWithConcurrency', () => {
  it('never runs more tasks than the limit and runs every task', async () => {
    let active = 0
    let peak = 0
    let completed = 0
    const tasks = Array.from({ length: 8 }, () => async () => {
      active++
      peak = Math.max(peak, active)
      await Promise.resolve()
      active--
      completed++
    })

    await runWithConcurrency(tasks, 2)

    expect(completed).toBe(8)
    expect(peak).toBeLessThanOrEqual(2)
  })

  it('stops scheduling when cancelled', async () => {
    let started = 0
    const tasks = Array.from({ length: 8 }, () => async () => { started++ })
    await runWithConcurrency(tasks, 1, () => started >= 2)
    expect(started).toBeLessThanOrEqual(3)
  })
})
