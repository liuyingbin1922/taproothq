import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import PhoneSignIn from './PhoneSignIn.svelte';

const backend = vi.hoisted(() => ({
  enabled: true,
  status: vi.fn(),
  send: vi.fn(),
  verify: vi.fn(),
  login: vi.fn(),
  go: vi.fn(),
}));

vi.mock('#lib/api.js', () => ({
  api: {
    phoneStatus: backend.status,
    sendPhoneCode: backend.send,
    verifyPhoneCode: backend.verify,
  },
  ApiError: class extends Error {},
}));
vi.mock('#lib/auth.svelte.js', () => ({ loginWithPhone: backend.login }));
vi.mock('#lib/gotoPath.js', () => ({ gotoPath: backend.go }));

beforeEach(() => {
  vi.clearAllMocks();
  backend.enabled = true;
  backend.status.mockResolvedValue({ enabled: true });
  backend.send.mockResolvedValue({ sent: true, resend_after_seconds: 60 });
  backend.verify.mockResolvedValue({ id: 42, email: '' });
  backend.login.mockResolvedValue(undefined);
});

describe('PhoneSignIn', () => {
  it('stays hidden when SMS is not configured', async () => {
    backend.status.mockResolvedValue({ enabled: false });
    const { container } = render(PhoneSignIn, { returnTo: '/jobs' });
    await waitFor(() => expect(backend.status).toHaveBeenCalled());
    expect(container.textContent).toBe('');
  });

  it('sends a code and verifies through the existing session controller', async () => {
    render(PhoneSignIn, { returnTo: '/jobs' });
    const phone = await screen.findByLabelText('Phone number');
    await fireEvent.input(phone, { target: { value: '+86 138-0013-8000' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Send code' }));
    const code = await screen.findByLabelText('Verification code');
    expect(code.getAttribute('type')).toBe('text');
    expect(code.getAttribute('inputmode')).toBe('numeric');
    expect(code.getAttribute('autocomplete')).toBe('one-time-code');
    expect(code.getAttribute('maxlength')).toBe('6');
    await fireEvent.input(code, { target: { value: '012345' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Verify and sign in' }));
    await waitFor(() => expect(backend.login).toHaveBeenCalledWith('+86 138-0013-8000', '012345'));
    expect(backend.go).toHaveBeenCalledWith('/jobs');
  });

  it('aborts a pending WebOTP request on manual submission', async () => {
    let signal: AbortSignal | undefined;
    vi.stubGlobal('OTPCredential', {});
    Object.defineProperty(navigator, 'credentials', {
      configurable: true,
      value: {
        get: vi.fn((options: { signal: AbortSignal }) => {
          signal = options.signal;
          return new Promise(() => {});
        }),
      },
    });
    render(PhoneSignIn, { returnTo: '/jobs' });
    const phone = await screen.findByLabelText('Phone number');
    await fireEvent.input(phone, { target: { value: '13800138000' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Send code' }));
    const code = await screen.findByLabelText('Verification code');
    await fireEvent.input(code, { target: { value: '012345' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Verify and sign in' }));
    expect(signal?.aborted).toBe(true);
    vi.unstubAllGlobals();
  });

  it('shows a server refusal without signing in', async () => {
    backend.send.mockRejectedValue(new Error('too many requests'));
    render(PhoneSignIn, { returnTo: '/jobs' });
    const phone = await screen.findByLabelText('Phone number');
    await fireEvent.input(phone, { target: { value: '13800138000' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Send code' }));
    expect((await screen.findByRole('alert')).textContent).toContain('too many requests');
    expect(backend.login).not.toHaveBeenCalled();
  });
});
