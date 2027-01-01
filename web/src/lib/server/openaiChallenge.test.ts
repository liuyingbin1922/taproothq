import { describe, expect, it, vi } from 'vitest';

const env = vi.hoisted(() => ({ OPENAI_APPS_CHALLENGE: undefined as string | undefined }));
vi.mock('$app/env/private', () => env);

const { openAIChallengeResponse } = await import('./openaiChallenge');

describe('openAIChallengeResponse', () => {
  it('answers 404 while no challenge token is configured', async () => {
    env.OPENAI_APPS_CHALLENGE = undefined;
    const res = openAIChallengeResponse();
    expect(res.status).toBe(404);
    expect(res.headers.get('content-type')).toBe('text/plain; charset=utf-8');
  });

  it('serves only the exact token as plain text when set', async () => {
    env.OPENAI_APPS_CHALLENGE = '  oai-challenge-abc123\n';
    const res = openAIChallengeResponse();
    expect(res.status).toBe(200);
    expect(res.headers.get('content-type')).toBe('text/plain; charset=utf-8');
    expect(res.headers.get('cache-control')).toBe('no-store');
    expect(await res.text()).toBe('oai-challenge-abc123');
  });
});
