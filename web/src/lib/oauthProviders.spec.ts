import { describe, expect, it } from 'vitest';
import { PROVIDER_LABELS } from './oauthProviders';

describe('OAuth provider labels', () => {
  it('labels the WeChat Open Platform provider', () => {
    expect(PROVIDER_LABELS.wechat).toBe('WeChat');
  });
});
