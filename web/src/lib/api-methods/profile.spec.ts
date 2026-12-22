import { describe, expect, it, vi } from 'vitest';
import type { components } from '../generated/api.js';
import { profileApi } from './profile';

type PreferenceConfig = components['schemas']['PreferenceConfig'];

const config: PreferenceConfig = {
  remote_only: true,
  employment_types: ['full_time'],
  seniority: ['senior'],
  locations: ['apac'],
  blocked_locations: ['us-only'],
  exclude: ['php'],
  role_keywords: [{ term: 'AI Engineer', weight: 42 }],
  skills: [{ term: 'Go', weight: 10 }],
  search_queries: ['AI Agent'],
  min_score: 55,
  digest_threshold: 75,
};

function setup() {
  const requestData = vi.fn().mockResolvedValue(config);
  const api = profileApi({ call: vi.fn(), request: vi.fn(), requestData, baseUrl: '' });
  return { api, requestData };
}

describe('preference config API', () => {
  it('reads the signed-in candidate preference config', async () => {
    const { api, requestData } = setup();

    await expect(api.getPreferenceConfig()).resolves.toEqual(config);
    expect(requestData).toHaveBeenCalledWith('/api/v1/me/preference-config');
  });

  it('replaces the whole preference config with a JSON PUT', async () => {
    const { api, requestData } = setup();

    await expect(api.savePreferenceConfig(config)).resolves.toEqual(config);
    expect(requestData).toHaveBeenCalledWith('/api/v1/me/preference-config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(config),
    });
  });
});
