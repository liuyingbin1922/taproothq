# Design — FreeHire Forest

A locked visual system for the fork. Preserve the existing routes, information
architecture, component ownership, and product behavior. Extend this file only
when a new surface needs a rule the system does not already provide.

## Genre

Modern-minimal, professional, and global. Dense candidate workflows stay quiet
and readable; brand character comes from the forest palette and precise states,
not decorative dashboards.

## Macrostructure family

- Marketing pages: editorial search-led compositions with a single primary action.
- App pages: workbench layouts with visible filters, content, and task actions.
- Content pages: long-document layouts with readable measure and clear headings.

## Theme

The source of truth is `design-system/tokens/color.tokens.json` and
`design-system/tokens/color-dark.tokens.json`. Generated CSS belongs in
`design-system/dist/`; never hand-edit it.

- Brand anchor: `#255a41` (`oklch(42.388% 0.070913 160.608)`).
- Light surfaces: green-tinted paper, cards, secondary fills, and borders.
- Light actions: forest fill with `#f2f7f4` text.
- Dark surfaces: deep forest neutrals with lighter elevations.
- Dark actions: lighter sage green with deep forest text.
- Semantic destructive, warning, and success colors remain distinct from brand.
- Never communicate state through color alone; retain text, icons, and shape.

## Typography

Keep the existing system-native sans and mono stacks for fast, familiar product
UI. Body text uses weight 400; headings use weight 700; buttons and labels use
600. Do not add a webfont without a product-level decision and fallback metrics.

## Spacing and shape

Use the existing four-point spacing scale and radius tokens. Do not introduce
per-page inline values where a semantic token already exists.

## Motion

Use the existing motion tokens. Focus and state changes are immediate. Modal and
drawer movement must retain the existing reduced-motion fallbacks.

## Microinteractions stance

- Visible `:focus-visible` treatment using the ring token.
- Quiet hover and selected states using accent and brand-muted fills.
- No celebratory motion for routine saves or status changes.
- Native controls use the page color scheme in both appearances.

## CTA voice

- Primary: forest fill, light foreground, existing medium radius.
- Secondary: neutral or forest-tinted surface with readable foreground.
- Destructive: the destructive token family, never the brand color.

## What pages MUST share

- The existing FreeHire wordmark and product identity.
- Semantic tokens from the design system, including extension and mobile.
- Light and dark appearance support with readable contrast.
- Existing accessibility labels, keyboard behavior, and reduced-motion support.

## What pages MAY differ on

- Layout density and composition within their page-type family.
- Marketing enrichment, provided it does not delay or obscure job search.
- App views may differ by task, but must not invent local color systems.

## Exports

- Web, Storybook, and extension: `design-system/dist/tokens-light.css` and
  `design-system/dist/tokens-dark.css` through `design-system/src/theme.css`.
- React Native: `freehire-mobile/src/constants/tokens.generated.ts`, regenerated
  by `npm run sync-tokens` from this repository's token JSON.
