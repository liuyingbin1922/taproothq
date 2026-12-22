import { render, screen } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import EmailVerificationBanner from './EmailVerificationBanner.svelte';

const user = vi.hoisted(() => ({ current: null as null | { email: string; email_verified: boolean } }));

vi.mock('#lib/auth.svelte.js', () => ({ currentUser: () => user.current }));

beforeEach(() => {
  user.current = null;
});

describe('EmailVerificationBanner', () => {
  it('does not ask an external-only account to confirm an empty email', () => {
    user.current = { email: '', email_verified: false };
    const { container } = render(EmailVerificationBanner);
    expect(container.textContent).toBe('');
  });

  it('offers verification when an actual address is unverified', () => {
    user.current = { email: 'person@example.test', email_verified: false };
    render(EmailVerificationBanner);
    expect(screen.getByRole('button', { name: 'Send code' })).toBeTruthy();
    expect(screen.getAllByText(/person@example.test/).length).toBeGreaterThan(0);
  });
});
