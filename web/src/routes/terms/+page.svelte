<script lang="ts">
  import { page } from '$app/state';
  import { resolve } from '$app/paths';
  import Seo from '#lib/components/Seo.svelte';

  // Monitored support address. Replace with a mailbox on taproothq.work once one exists.
  const contactEmail = '212164693@qq.com';
  const site = 'https://taproothq.work';

  const canonical = $derived(`${page.url.origin}/terms`);

  // Static effective date — bump whenever the terms change.
  const lastUpdated = 'December 20, 2026';

  const link = 'font-medium text-foreground underline-offset-4 hover:underline';
</script>

<Seo
  title="Terms of Service — taproot"
  description="The terms for using taproot: your account, acceptable use, job listings, paid plans and renewals, cancellation and refunds, AI features, and liability."
  {canonical}
/>

<div class="mx-auto w-full max-w-3xl px-4 py-6">
  <div class="flex flex-col gap-8">
    <header class="flex flex-col gap-3">
      <p class="font-mono text-xs text-muted-foreground">// legal</p>
      <h1 class="text-4xl font-semibold leading-[1.0] tracking-tighter sm:text-5xl">Terms of Service</h1>
      <p class="text-sm text-muted-foreground">Last updated: {lastUpdated}</p>
    </header>

    <p class="text-base leading-relaxed text-muted-foreground">
      taproot (<a href={site} class={link}>taproothq.work</a>) is a search engine for tech jobs. By using it, you agree
      to these terms. If you do not agree, don't use the service.
    </p>

    <p class="text-sm leading-relaxed text-muted-foreground">
      taproot is operated from Hong Kong. Questions about these terms go to
      <a href="mailto:{contactEmail}" class={link}>{contactEmail}</a>.
    </p>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">The service</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        We aggregate job postings from public company career boards and other public sources, normalise and deduplicate
        them, and let you search, filter, save, and track them. We also offer optional AI features — CV matching, match
        analysis and related tools — that you choose to run. Some features require a paid plan, as described below.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">Your account</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        You're responsible for the activity on your account and for keeping your credentials secure. You can delete your
        account at any time from account settings — see <a
          href={resolve('/delete-account')}
          class={link}>Account Deletion</a
        > for how.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">Acceptable use</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Don't misuse the service: no scraping beyond our documented API (and within it, the data licence below), no
        attempting to bypass rate limits or authentication, no uploading unlawful content, and no using the service to
        harass or defraud anyone. We may suspend or terminate accounts that violate this.
      </p>
      <p class="text-sm leading-relaxed text-muted-foreground">
        In interview buddies, don't send spam, harass or threaten members, or use chat to scam people. You can block or
        report a conversation.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">Job listings</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Job postings are aggregated from third-party sources. We don't control their content or accuracy, we don't
        guarantee a listing is still open, and applying is between you and the employer — we're not a party to that
        relationship.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">Plans, billing and automatic renewal</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Search, alerts, tracking and basic account features are free. Pro, Ultra and the Jobs API are paid plans; the
        current plans and prices are listed on the <a href={resolve('/pricing')} class={link}>pricing page</a>, and the
        price you are charged is the one shown at checkout.
      </p>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Paid plans are subscriptions billed in advance through our payment processor, Stripe: monthly plans every month
        and annual plans every year from the date you subscribe, until you cancel. By subscribing you authorise us to
        charge the payment method on file at the start of each billing period, at the then-current price plus any
        applicable taxes. Your subscription renews automatically unless you cancel before the renewal date.
      </p>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Prices are in US dollars unless checkout shows a converted local currency. Prices exclude taxes unless stated
        otherwise; where tax applies it is calculated from your billing address at checkout and added to the invoice.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">Cancellation and refunds</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        You can cancel a paid plan at any time from your account settings (<span class="text-foreground"
          >Manage subscription</span
        >, which opens Stripe's customer portal) or by writing to us. Cancelling stops future renewals; you keep the paid
        features until the end of the period you have already paid for, after which the account returns to the Free
        plan.
      </p>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Except where required by law, payments are non-refundable. We do not refund partial periods or unused quotas
        after cancellation. If you believe you were charged in error — a duplicate charge, the wrong plan, or a charge
        you did not authorise — contact us within 30 days at
        <a href="mailto:{contactEmail}" class={link}>{contactEmail}</a
        >; confirmed billing errors are refunded to the original payment method.
      </p>
      <p class="text-sm leading-relaxed text-muted-foreground">
        If you are a consumer in the EU, UK or another jurisdiction with a statutory right of withdrawal, you normally
        have 14 days to withdraw from a purchase. By starting to use paid digital features you ask us to begin supplying
        them immediately and acknowledge that the right of withdrawal is lost once they have been fully supplied. To
        exercise any right you do have, contact us before using the paid features.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">Price changes and failed payments</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        We may change subscription prices. A change applies to your next renewal, and we will give reasonable advance
        notice by email or on the site; you can cancel before the change takes effect.
      </p>
      <p class="text-sm leading-relaxed text-muted-foreground">
        If a renewal payment fails, Stripe retries the charge. While a payment is overdue paid features may be limited
        or suspended until the payment succeeds; you can update your payment method in the customer portal. If the
        payment remains unpaid, the subscription is cancelled and the account returns to the Free plan.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">Promo codes and referrals</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Promo codes are personal, single-use per account, have no cash value, cannot be combined unless we say so, and
        apply to the first payment unless stated otherwise. We may modify or withdraw any offer at any time. Referral
        credits work the same way and are not payable in cash.
      </p>
    </section>

    <section id="data-licence" class="flex scroll-mt-20 flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">Data licence for API plans</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        While your account holds an
        <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- resolve() is applied; the rule cannot see through the appended section anchor -->
        <a href={resolve('/pricing') + '#api'} class={link}>API plan</a
        >, you may store the data you read through our API and show it in your own product, including a commercial one.
        You may also keep a history of it for analysis over time and use it to build, train and evaluate statistical or
        machine-learning models. You may not resell or redistribute the raw data — as a download, a dataset, or an API
        or feed whose purpose is to hand the postings on to other services. When the plan ends, stop showing the
        postings in your product; you may keep what you stored for your own internal analysis. What you derived from the
        data — aggregated figures, trends, indicators and the models you trained — stays yours, and you may keep using
        it, commercially too, as long as it does not reproduce the postings themselves.
      </p>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Without a plan, the API is for personal and non-commercial use — your own job search, research, or a tool you
        run for yourself. Showing our postings in a product or service you offer to others, paid or not, needs a plan.
        The postings themselves still belong to the employers who published them, and these terms do not grant rights an
        employer or original source has not given us.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">AI features</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Features like match analysis and CV matching use a language model and can be wrong. They're a research aid, not
        career or legal advice — use your own judgment before acting on them.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">No warranty, limited liability</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        The service is provided "as is," without warranties of any kind. To the extent permitted by law, we're not
        liable for indirect, incidental, or consequential damages arising from your use of it.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">Changes</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        We may update these terms as the product changes. Material changes will be reflected here with a new "last
        updated" date.
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold tracking-tight">Contact</h2>
      <p class="text-sm leading-relaxed text-muted-foreground">
        Questions about these terms? Reach us at
        <a href="mailto:{contactEmail}" class={link}>{contactEmail}</a>.
      </p>
    </section>
  </div>
</div>
