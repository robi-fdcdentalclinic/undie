import { describe, expect, it, vi } from 'vitest'
import { ApiError, apiGet, apiPost, getStoredToken, setStoredToken } from './client'

describe('api client', () => {
  it('persists and clears auth tokens in localStorage', () => {
    expect(getStoredToken()).toBe('')
    setStoredToken('sqt_abc123')
    expect(getStoredToken()).toBe('sqt_abc123')
    setStoredToken('')
    expect(getStoredToken()).toBe('')
  })

  it('sends Bearer authorization and JSON Content-Type headers', async () => {
    setStoredToken('tok_xyz')
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ ok: true }), { status: 200 }),
    )

    const res = await apiPost<{ ok: boolean }>('/api/projects/create', { key: 'demo' })
    expect(res.ok).toBe(true)

    const [url, init] = fetchSpy.mock.calls[0]
    expect(url).toBe('/api/projects/create')
    const headers = init?.headers as Headers
    expect(headers.get('Authorization')).toBe('Bearer tok_xyz')
    expect(headers.get('Content-Type')).toBe('application/json')
  })

  it('throws ApiError with parsed server message on non-2xx responses', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ error: 'admin privilege required' }), { status: 403 }),
    )

    await expect(apiGet('/api/audit/logs')).rejects.toEqual(
      expect.objectContaining<Partial<ApiError>>({
        status: 403,
        message: 'admin privilege required',
      }),
    )
  })
})
