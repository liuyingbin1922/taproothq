import { browser } from 'wxt/browser';
import type { RevealRequest, RuntimeMessage } from '../../lib/protocol';

/** Scrolls the page to one question and hands it the cursor, reporting a label that has gone. */
export async function sendRevealField(request: RevealRequest, onMissing: (label: string) => void): Promise<void> {
  const reply = (await browser.runtime.sendMessage({
    kind: 'REVEAL_FIELD',
    request: { ...request, focus: true },
  } satisfies RuntimeMessage)) as RuntimeMessage | undefined;
  if (reply?.kind === 'REVEAL_RESULT' && !reply.found) onMissing(request.label);
}
