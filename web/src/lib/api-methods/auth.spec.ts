import { describe, expect, it, vi } from 'vitest';
import { authApi } from './auth';

function setup() {
  const call = vi.fn().mockResolvedValue(new Response(null, { status: 200 }));
  const requestData = vi.fn().mockImplementation((path: string) => {
    if (path.endsWith('/status')) return Promise.resolve({ enabled: true });
    if (path.endsWith('/send')) return Promise.resolve({ sent: true, resend_after_seconds: 60 });
    return Promise.resolve({ id: 42, email: '' });
  });
  return { api: authApi({ call, requestData, request: vi.fn(), baseUrl: '' }), requestData };
}

describe('phone OTP API', () => {
  it('reads availability', async () => {
    const { api, requestData } = setup();
    await expect(api.phoneStatus()).resolves.toEqual({ enabled: true });
    expect(requestData).toHaveBeenCalledWith('/api/v1/auth/phone/status');
  });

  it('sends a code', async () => {
    const { api, requestData } = setup();
    await expect(api.sendPhoneCode('13800138000')).resolves.toEqual({ sent: true, resend_after_seconds: 60 });
    expect(requestData).toHaveBeenCalledWith('/api/v1/auth/phone/send', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ phone: '13800138000' }),
    });
  });

  it('verifies and returns the signed-in user', async () => {
    const { api, requestData } = setup();
    await expect(api.verifyPhoneCode('13800138000', '012345')).resolves.toEqual({ id: 42, email: '' });
    expect(requestData).toHaveBeenCalledWith('/api/v1/auth/phone/verify', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ phone: '13800138000', code: '012345' }),
    });
  });
});
