import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import FeishuConnection from './FeishuConnection.svelte';

const backend = vi.hoisted(() => ({
  enabled: true,
  linked: false,
  linkFeishu: vi.fn(),
  refreshFeishu: vi.fn(),
  unlinkFeishu: vi.fn(),
}));

vi.mock('#lib/notifications.svelte.js', () => ({
  notifications: {
    get feishu() {
      return { enabled: backend.enabled, linked: backend.linked, chat_id: backend.linked ? 'oc_chat' : undefined };
    },
    linkFeishu: backend.linkFeishu,
    refreshFeishu: backend.refreshFeishu,
    unlinkFeishu: backend.unlinkFeishu,
  },
}));
vi.mock('#lib/announce.svelte.js', () => ({ announce: vi.fn() }));

const writeText = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  backend.enabled = true;
  backend.linked = false;
  backend.linkFeishu.mockResolvedValue({ token: 'signed-token', instructions: 'Send it to the bot.' });
  backend.refreshFeishu.mockResolvedValue(undefined);
  backend.unlinkFeishu.mockResolvedValue(undefined);
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });
  writeText.mockResolvedValue(undefined);
});

describe('FeishuConnection', () => {
  it('mints and copies the bot start command', async () => {
    render(FeishuConnection);
    await fireEvent.click(screen.getByRole('button', { name: 'Connect' }));

    const input = await screen.findByRole('textbox', { name: 'Feishu link command' });
    expect((input as HTMLInputElement).value).toBe('/start signed-token');
    await fireEvent.click(screen.getByRole('button', { name: 'Copy command' }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('/start signed-token'));
    expect(screen.getByRole('status').textContent).toBe('Copied');
  });

  it('shows copy failures instead of claiming success', async () => {
    writeText.mockRejectedValue(new Error('denied'));
    render(FeishuConnection);
    await fireEvent.click(screen.getByRole('button', { name: 'Connect' }));
    await fireEvent.click(await screen.findByRole('button', { name: 'Copy command' }));
    await waitFor(() => expect(screen.getByRole('status').textContent).toBe('Copy failed'));
  });

  it('rechecks a pending connection', async () => {
    render(FeishuConnection);
    await fireEvent.click(screen.getByRole('button', { name: 'Connect' }));
    await fireEvent.click(await screen.findByRole('button', { name: 'I’ve connected' }));
    expect(backend.refreshFeishu).toHaveBeenCalledTimes(1);
  });

  it('disconnects a linked chat', async () => {
    backend.linked = true;
    render(FeishuConnection);
    await fireEvent.click(screen.getByRole('button', { name: 'Disconnect' }));
    expect(backend.unlinkFeishu).toHaveBeenCalledTimes(1);
  });

  it('stays hidden when the server has not configured Feishu', () => {
    backend.enabled = false;
    const { container } = render(FeishuConnection);
    expect(container.textContent).toBe('');
  });
});
