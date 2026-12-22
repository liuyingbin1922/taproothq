import { describe, expect, it, vi } from 'vitest';
import { submissionsApi } from './submissions';

function setup() {
  const call = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
  const request = vi.fn().mockResolvedValue({ data: { token: 'signed-token', instructions: 'Send it to the bot.' } });
  const requestData = vi.fn().mockResolvedValue({ enabled: true, linked: true, chat_id: 'oc_chat' });
  return { api: submissionsApi({ call, request, requestData, baseUrl: '' }), call, request, requestData };
}

describe('Feishu connection API', () => {
  it('reads the caller link status', async () => {
    const { api, requestData } = setup();
    await expect(api.feishuStatus()).resolves.toEqual({ enabled: true, linked: true, chat_id: 'oc_chat' });
    expect(requestData).toHaveBeenCalledWith('/api/v1/me/feishu');
  });

  it('mints a short-lived link token', async () => {
    const { api, request } = setup();
    await expect(api.feishuLink()).resolves.toEqual({ token: 'signed-token', instructions: 'Send it to the bot.' });
    expect(request).toHaveBeenCalledWith('/api/v1/me/feishu/link', { method: 'POST' });
  });

  it('disconnects only the caller chat', async () => {
    const { api, call } = setup();
    await api.feishuUnlink();
    expect(call).toHaveBeenCalledWith('/api/v1/me/feishu', { method: 'DELETE' });
  });
});
