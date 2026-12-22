<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { api } from '#lib/api.js';
  import { loginWithPhone } from '#lib/auth.svelte.js';
  import { gotoPath } from '#lib/gotoPath.js';
  import { errorMessage } from '#lib/utils.js';
  import { Button } from '#lib/ui/index.js';

  let { returnTo = '/' }: { returnTo?: string } = $props();
  let available = $state(false);
  let phone = $state('');
  let code = $state('');
  let sent = $state(false);
  let sending = $state(false);
  let verifying = $state(false);
  let countdown = $state(0);
  let otpSession = $state(0);
  let message = $state('');
  let error = $state('');
  let form = $state<HTMLFormElement>();
  let otpAbort: AbortController | null = null;
  type WebOTPRequest = { otp: { transport: string[] }; signal: AbortSignal };

  function stopOTP() {
    otpAbort?.abort();
    otpAbort = null;
  }

  onMount(async () => {
    try {
      available = (await api.phoneStatus()).enabled;
    } catch {
      available = false;
    }
  });

  $effect(() => {
    if (countdown <= 0) return;
    const timer = window.setInterval(() => (countdown = Math.max(0, countdown - 1)), 1000);
    return () => window.clearInterval(timer);
  });

  $effect(() => {
    void otpSession;
    if (!sent || !form || !('OTPCredential' in window)) return;
    stopOTP();
    const controller = new AbortController();
    otpAbort = controller;
    const getCredential = navigator.credentials.get.bind(navigator.credentials) as unknown as (
      options: WebOTPRequest,
    ) => Promise<unknown>;
    void getCredential({ otp: { transport: ['sms'] }, signal: controller.signal })
      .then(async (credential) => {
        const otp = credential as unknown as { code?: string } | null;
        if (!otp?.code) return;
        code = otp.code;
        await tick();
        form?.requestSubmit();
      })
      .catch(() => undefined);
    return () => {
      controller.abort();
      if (otpAbort === controller) otpAbort = null;
    };
  });

  async function sendCode() {
    if (sending || countdown > 0) return;
    stopOTP();
    sending = true;
    error = '';
    message = '';
    try {
      await api.sendPhoneCode(phone.trim());
      sent = true;
      code = '';
      countdown = 60;
      otpSession += 1;
      message = 'Code sent. It expires in 5 minutes.';
    } catch (e) {
      error = errorMessage(e, 'Could not send the code. Please try again.');
    } finally {
      sending = false;
    }
  }

  async function verify(event: SubmitEvent) {
    event.preventDefault();
    stopOTP();
    if (verifying) return;
    verifying = true;
    error = '';
    try {
      await loginWithPhone(phone.trim(), code);
      await gotoPath(returnTo);
    } catch (e) {
      error = errorMessage(e, 'The code is invalid or expired. Please try again.');
      verifying = false;
    }
  }
</script>

{#if available}
  <details class="rounded-lg border border-border p-4">
    <summary class="cursor-pointer text-sm font-medium">Use a phone number</summary>
    <form
      bind:this={form}
      method="POST"
      action="/api/v1/auth/phone/verify"
      class="mt-4 flex flex-col gap-3"
      aria-label="Phone sign-in"
      onsubmit={verify}
    >
      <div class="flex flex-col gap-1 text-sm">
        <label for="phone-number" class="text-muted-foreground">Phone number</label>
        <span class="flex flex-col gap-2 sm:flex-row">
          <input
            id="phone-number"
            type="tel"
            name="phone"
            bind:value={phone}
            required
            autocomplete="tel"
            autocapitalize="none"
            spellcheck="false"
            placeholder="13800138000"
            class="min-h-12 min-w-0 flex-1 rounded-md border border-border bg-background px-3 py-2 text-base"
          />
          <Button type="button" variant="outline" disabled={sending || countdown > 0} onclick={sendCode}>
            {sending ? 'Sending…' : countdown > 0 ? `${countdown}s` : sent ? 'Resend code' : 'Send code'}
          </Button>
        </span>
      </div>

      {#if sent}
        <div class="flex flex-col gap-1 text-sm">
          <label for="phone-code" class="text-muted-foreground">Verification code</label>
          <span id="phone-code-hint" class="text-xs text-muted-foreground"
            >Enter the 6-digit code sent to your phone.</span
          >
          <input
            id="phone-code"
            type="text"
            name="code"
            bind:value={code}
            required
            inputmode="numeric"
            autocomplete="one-time-code"
            autocapitalize="none"
            spellcheck="false"
            pattern={'\\d{6}'}
            maxlength="6"
            aria-describedby="phone-code-hint"
            class="min-h-12 rounded-md border border-border bg-background px-3 py-2 font-mono text-base tracking-widest"
          />
        </div>
        <Button type="submit" variant="primary" disabled={verifying}>
          {verifying ? 'Signing in…' : 'Verify and sign in'}
        </Button>
      {/if}
      {#if message}<p role="status" class="text-xs text-muted-foreground">{message}</p>{/if}
      {#if error}<p role="alert" class="text-xs text-destructive">{error}</p>{/if}
    </form>
  </details>
{/if}
