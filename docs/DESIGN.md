# Design system: Eneba look & feel

Extracted from three eneba.com screenshots (homepage, search/store results, cart), taken 2026-11-26 at 1860 px wide in the Lithuanian locale. Our app uses English copy.

**How values were obtained**
- **Measured:** pixel-sampled from the cart screenshot with ImageMagick. These are exact hex values.
- **Estimated:** read by eye from the homepage and store screenshots (compressed images). Re-check these against eneba.com during the day-6 styling pass.

All values live as CSS variables in [`frontend/src/styles/tokens.css`](../frontend/src/styles/tokens.css). Components must use the tokens and never raw values.

## Confidence: what's measured vs guessed

Only the **cart** screenshot was available as a file, so only its values could be pixel-sampled.

**Measured (exact)**
- page / panel / sunken / input colours
- CTA amber and the text on it
- link yellow, teal step colour, cashback green, inactive-step colour
- all four text colours, input border and checkbox border
- divider (1 px, page colour)
- panel padding and panel gap (20 px), container widths (1200 / 1010 px)
- type sizes from glyph heights:
  - panel title 18 px
  - item title 14 px
  - labels 12 px
  - button 14 px
  - total 30 px
  - cart-row price 14 px

**Pink warning `#E0638D`:** measured from anti-aliased 12 px text, so it's approximate.

**Measured from screenshot coordinates (±1–2 px):** header heights 92 / 50 px, search 550×56 px, sidebar 220 px, card 224 px with a 20 px gap.

**Measured on eneba.com (day 6).** These were read from the live store and homepage with a headless browser (`getComputedStyle`), so they are exact:
- font family **Metropolis** (was substituted with Montserrat)
- `--color-surface-raised` `#5825CC` (filter panels; the guess was `#5224C0`)
- `--color-surface-deep` `#1F0A4D` (card info area; it had been reusing the sunken colour)
- `--color-overlay-strip` `rgba(0,0,0,0.55)` (platform strip on covers)
- `--color-yellow-bright` `#FAD318` (header Register button; the guess was `#FFDD00`)
- `--color-badge-cashback-bg` `#63E3C2`
- page title and homepage section titles 30 px / 700; nav links 16 px / 600; search 19 px
- card: title 12 px / 800 on an 18 px line, region 12 px / 800 teal, "From" 12 px, price 22 px / 800
- filter group titles 16 px / 800, options 14 px / 600

**Still guesses**
- promo pill colours
- `--color-border-card` (Eneba's plain cards seem borderless; the teal border is only on cashback cards, which we don't have)
- the **offer row** on the product page: the Elden Ring page was sold out when measured, so there was no offer table to compare

**Corrected after re-checking against the screenshot**
| Token | Was (guess) | Now (measured) |
|---|---|---|
| text on amber | navy `#1A0B3D` | warm near-black `#1D1402` |
| dividers | invented `#4A2A9E` | 1 px of page colour `#4618AC` |
| order total | 28 px | 30 px |
| button text | 15 px | 14 px |

> **Branding:** we copy the *look* (palette, type, layout), **not** Eneba's logo or trademarks. The app uses its own wordmark.

---

## 1. Visual character

- **One dark theme**, saturated violet everywhere. There's no light mode.
- **Depth by colour, not shadow.** Layers get *darker* as they nest: page → panel → inner card → input. The UI is almost entirely flat.
- **Square corners.** Cards, panels, inputs and buttons have radius 0. That's a strong part of Eneba's identity. Only chips, step dots and small badges are rounded.
- **Yellow/amber is reserved for "do something"**: primary CTAs, checkboxes, links. Green means money back or success. Pink means a warning.
- Dense, information-rich product cards with small bold text and a big price.

## 2. Colour palette

### Backgrounds & surfaces (darker = deeper nesting)
| Token | Hex | Source | Used for |
|---|---|---|---|
| `--color-bg` | `#4618AC` | measured | page background |
| `--color-surface` | `#351183` | measured | header bar, nav bar, panels (cart, summary, delivery) |
| `--color-surface-sunken` | `#2F0F73` | measured | item card inside a panel (cart row, offer row) |
| `--color-surface-deep` | `#1F0A4D` | measured (eneba.com) | product-card info area under the cover |
| `--color-input-bg` | `#2A0E69` | measured | text inputs, selects, active chips |
| `--color-surface-raised` | `#5825CC` | measured (eneba.com) | filter sidebar groups (slightly *lighter* than the page) |

### Accents
| Token | Hex | Source | Used for |
|---|---|---|---|
| `--color-cta` | `#F0A613` | measured | primary checkout button ("Proceed to payment") |
| `--color-cta-hover` | `#F5B83A` | derived | hover state |
| `--color-yellow` | `#F7D019` | measured | links, checked checkboxes, highlighted text |
| `--color-yellow-bright` | `#FAD318` | measured (eneba.com) | hero/marketing CTA ("Buy now"), cookie "Accept" |
| `--color-on-yellow` | `#1D1402` | measured | text on yellow/amber buttons (warm near-black) |
| `--color-teal` | `#23C299` | measured | active checkout step, success, "region OK" label |
| `--color-cashback` | `#83E717` | measured | cashback / savings text ("you get back €7.87") |
| `--color-badge-cashback-bg` | `#63E3C2` | measured (eneba.com) | "CASHBACK" badge on card covers |
| `--color-danger` | `#E0638D` | measured* | region warnings, "not activatable" region label |
| `--color-promo-bg` / `--color-promo-border` | `#6B0D1F` / `#E3263B` | estimated | special promo pill in the nav ("BLACK FRIDAY") |

\* Sampled from anti-aliased 12 px text, so the true colour is likely slightly brighter.

### Text
| Token | Hex | Source | Used for |
|---|---|---|---|
| `--color-text` | `#F6F5FA` | measured | headings, titles, prices |
| `--color-text-secondary` | `#DAD3E8` | measured | form labels, secondary info |
| `--color-text-muted` | `#998ABB` | measured | helper text, "From", legal copy |
| `--color-text-disabled` | `#5D419C` | measured | disabled step labels, disabled controls |

### Borders & lines
| Token | Hex | Source | Used for |
|---|---|---|---|
| `--color-border-input` | `#220B53` | measured | input borders (darker than the input) |
| `--color-border-strong` | `#DCD8E6` | measured | empty checkbox border, header search border |
| `--color-border-card` | `rgba(255,255,255,.22)` | estimated | 1 px border around product cards |
| `--color-divider` | = `--color-bg` (`#4618AC`) | measured | separators inside panels are a 1 px line in the *page* colour, so they read as a cut through the panel |
| `--color-step-idle` | `#8670B5` | measured | inactive step circle + connector line |

## 3. Typography

Eneba uses **Metropolis** (confirmed from eneba.com's computed styles). It's free under the OFL licence.
- We bundle it with `@fontsource/metropolis` (weights 400, 500, 600, 700 and 800, imported in `main.tsx`), so there's no request to a font CDN.
- Prices and numbers use `font-variant-numeric: tabular-nums` so columns of prices line up.

| Token | Size / line-height | Weight | Used for |
|---|---|---|---|
| `--text-display` | 30 / 38 px | 700 | page H1 ("Games, gift cards, DLC and more") |
| `--text-h2` | 28 / 36 px | 700 | homepage section headings ("Recommended for you") |
| `--text-h3` | 18 / 24 px | 600 | panel titles ("My cart", "Summary"), filter group titles (16 px) |
| `--text-price-lg` | 30 / 36 px | 700 | order total (measured) |
| `--text-price` | 22 / 28 px | 700 | price on product cards / offer rows (estimated) |
| `--text-price-sm` | 14 / 20 px | 700 | price in a cart row (measured) |
| `--text-nav` | 16 / 24 px | 400 | header nav links |
| `--text-search` | 18 / 24 px | 600 | header search input text |
| `--text-body` | 14 / 20 px | 400 | body, filter options, cart item title (600) |
| `--text-small` | 12 / 16 px | 400–600 | card titles (600), labels, helper text |
| `--text-micro` | 11 / 14 px | 700 | uppercase region label, "From", badges |

The region label ("EUROPE", "UNITED KINGDOM") is uppercase, bold and colour-coded: teal when it can be activated, pink when it can't.

## 4. Spacing, layout, radius, shadow

**Spacing scale** is a 4 px base: `4, 8, 12, 16, 20, 24, 32, 40, 48, 64` → `--space-1 … --space-16`. The workhorse value is **20 px**: panel padding, gap between panels, product-grid gap, image→text gap.

**Layout**
| Token | Value | Notes |
|---|---|---|
| `--container-max` | 1200 px | main content width (header, store, homepage) |
| `--container-narrow` | 1010 px | cart / checkout |
| `--header-height` | 92 px | top bar: logo + search + account |
| `--nav-height` | 50 px | second bar: category links |
| `--sidebar-width` | 220 px | store filter sidebar |
| store grid | 4 columns × ~224 px, 20 px gap | 2 cols on mobile |

**Radius:** `--radius-none: 0` is the default for cards, panels, inputs and buttons. `--radius-sm: 2px` for checkboxes, `--radius-md: 4px` for badges and the promo pill, `--radius-pill: 999px` for chips and step dots.

**Shadows:** basically none. Only floating layers (dropdowns, search suggestions, modals) get `--shadow-popover: 0 8px 24px rgba(17, 4, 48, .55)`.

**Motion:** `--transition-fast: 120ms ease-out` for hover and colour changes. Nothing bouncy.

## 5. Components

### Header
- **Top bar:** height 92 px, background `--color-bg`. Logo on the left. The search bar takes the middle (~550 px). Right side: language/currency, wishlist icon, cart icon, "Log in | Register".
- **Nav bar:** height 50 px, background `--color-surface`. Links are 16 px regular white, 20 px apart, with a hamburger "Categories" first. One optional promo pill with `--color-promo-bg`, a 1 px `--color-promo-border` and bold uppercase text.
- **Checkout header:** a simplified variant on `--color-surface` with a 3-step progress bar.
  - Steps are numbered circles (24 px): `--color-teal` when active, `--color-step-idle` when not.
  - Steps are joined by a 1 px `--color-step-idle` line. Labels are 12 px.

### Search bar
- Height 56 px. **Transparent background**, 1 px `--color-border-strong` border, radius 0.
- Search icon (24 px) on the left, 16 px padding. Text is 18 px semibold white; the placeholder is the same weight in `--color-text-secondary`.
- A clear "×" appears on the right when the field has text.
- Suggestions dropdown: `--color-surface`, `--shadow-popover`, rows 56 px with thumbnail + title + price.

### Product card
- ~224 px wide, 1 px `--color-border-card` border, radius 0, no shadow.
- **Cover:** portrait art, about 3:4 tall, full-bleed.
  - Bottom-left: optional cashback badge (`--color-badge-cashback-bg`, dark text, 11 px bold uppercase, icon).
  - Bottom edge: platform strip, a translucent black band (`rgba(0,0,0,.55)`, measured) with the platform label, 11 px extrabold, centred (Eneba: 10 px).
  - Wishlist heart appears top-right on hover.
- **Info area:** `--color-surface-deep`, padding 16 px:
  1. title: 12 px / 600, 2 lines max with ellipsis
  2. region: 11 px bold uppercase, teal or pink
  3. "From": 11 px muted
  4. price: 22 px bold, with an info icon
  5. cashback line: 11 px bold `--color-cashback`
- Hover: border brightens to `rgba(255,255,255,.5)`.

### Price tag
- Main price: `--text-price` 700 white, tabular numbers, "71.55 €" (currency after the number, as on Eneba).
- Preceded by "From" (`--text-micro`, muted) when it's the lowest of several offers.
- Cart rows use `--text-price-sm` (14 px bold). Optional strikethrough MSRP in `--color-text-muted`, 12 px.
- Savings line in `--color-cashback`.

### Discount badge
- `--color-cashback` background with `--color-on-yellow` text, 11 px / 800, e.g. "-45%".
- Padding 2 px × 6 px, radius `--radius-md`. Sits top-left on the cover or beside the price.
- (Eneba mostly shows cashback rather than % badges; we use the same visual language for our MSRP discount.)

### Buttons
| Variant | Style |
|---|---|
| Primary (checkout, add to cart) | `--color-cta` bg, `--color-on-yellow` text, 14 px / 600, height 40–48 px, radius 0, full width in panels |
| Marketing (hero "Buy now") | `--color-yellow-bright` bg, dark text, 16 px / 800 uppercase |
| Secondary / outline | transparent, 1 px white border, white text 15 px / 600, radius 0 ("Customize" in the cookie dialog) |
| Text link | `--color-yellow`, underline on hover |
| Icon button | 24 px icon, white, no background |

Disabled: `opacity: .4`, `cursor: not-allowed`.

### Filter sidebar
- Width 220 px. Each group is a block in `--color-surface-raised` with 20 px padding and a 2 px gap between groups.
- Group header: 16 px / 600 title with a chevron (collapsible).
- **Price range:** two square inputs (`--color-input-bg`, `--color-border-input`, 40 px tall) separated by "–".
- **Select** ("All countries"): the same input style with a chevron.
- **Checkbox list:** 20 px square checkbox (1.5 px `--color-border-strong`, radius 2 px; checked = `--color-yellow` fill with a dark check), label 14 px, count right-aligned in `--color-text-secondary`.
- **Above the results:** active-filter chips (`--color-input-bg`, pill radius, "Text: gta vi ×") plus a yellow "Clear all" link, "Results: 37", and a sort dropdown on the right ("Most popular ⌄").

### Offer row (product page)
There's no product-page screenshot, so this is derived from the cart item row, which shows the same seller + item + price information.
- Background `--color-surface-sunken` inside a `--color-surface` panel. Padding 20 px, rows separated by 2 px.
- Left: seller line, e.g. "Sold by 🛡 PixelVault". Label 12 px / 700, then seller name 12 px / 700 white, rating ★ 4.9, and "182k sales" muted.
- Middle: stock ("12 in stock", muted 12 px) and cashback line (`--color-cashback`).
- Right: price `--text-price`, then a primary button "Add to cart" (40 px).
- **Best offer:** 2 px `--color-yellow` left border + "Best price" badge.
- **Out of stock:** `opacity: .5`, button disabled, sorted last.

### Panels (cart, summary, auth forms)
`--color-surface` background, 20 px padding, radius 0, title `--text-h3`. Totals row: label 16 px / 600 on the left, price `--text-price-lg` on the right, cashback line underneath.
