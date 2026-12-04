# Outpost Design System — Implementation Plan

Vue 3 design system for the Outpost web app. Linear-style neutrals, a deep lime primary, crisp UI with a light spring on entrances. Built on Tailwind v4 + Reka UI + shadcn-vue (restyled), following Emil Kowalski's design-engineering rules.

---

## 1. Decisions (locked)

| Area | Decision |
|---|---|
| Framework | Vue 3 + Vite + TypeScript |
| Styling | Tailwind CSS v4, tokens in `@theme` + CSS variables |
| Primitives | Reka UI (accessibility, focus, keyboard) |
| Component source | shadcn-vue, copied into the repo and restyled as Outpost |
| Variants | `class-variance-authority` (cva) + `tailwind-merge` |
| Code location | Inside the web app: `src/components/ui/` |
| Showcase | `/design` route in the app, dev builds only |
| UI font | Inter (wordmark stays Archivo Black) |
| Icons | Hugeicons free: `@hugeicons/vue` + `@hugeicons/core-free-icons`, stroke-rounded, 1.5 stroke |
| Primary button | White text on deep lime `#5E9E12`, weight 500 |
| Radius | Tight: 6px controls, 8px cards, 10px dialogs |
| Neutrals | Linear-style cool neutrals, light and dark |
| Dark mode | Built now, alongside light. Not pure black |
| Density | Both. Per-component `size` prop + app-wide `data-density` default |
| Motion | Crisp UI, light bounce on entrances, fast exits without bounce |
| Focus ring | Soft lime glow |
| Toasts | `vue-sonner`, bottom right |
| Respondent forms | Owner picks an accent color; fallback is Outpost lime |
| Serif | None. Inter everywhere (Archivo Black only in the wordmark) |
| Primary button style | Glossy: white top highlight, darker edge ring, lime glow underneath |
| Hairlines | 0.5px borders on cards, popovers, menus and dividers (from Quality) |
| Floating surfaces | "Smooth" stacked shadows, 5–7 faint layers (from Quality) |
| Tabs | Underline tabs for page sections; pill segmented control for 2–3 options |
| Tooltip | Dark (`#121212`) with an optional shortcut hint |
| Marketing CTA | Pill-shaped buttons on the marketing site only; app stays 6px |

### Scope note
We take Quality's **components** (tabs, popovers, dialogs, cards, tags, tip bubbles, setting and checklist rows), not its page layouts. Outpost's screens get designed separately.

### References
- **usequality.app** (marketing + signed-in app) — 28px app buttons, hairlines, stacked shadows, dropdown with shortcuts, pill segmented control, dark tooltip, minimal sign-in layout, 160ms `cubic-bezier(0.23,1,0.32,1)`
- **ui.aceternity.com** — glossy layered button shadows, dot-grid backgrounds (marketing)
- **Linear** — neutral greys for light and dark

---

## 2. Tokens

### 2.1 Brand

| Token | Hex | Use |
|---|---|---|
| `--brand-lime` | `#B4F03C` | Logo tile only. Never changes |
| `--primary` | `#5E9E12` | Primary buttons, checked states, active indicators |
| `--primary-hover` | `#66A916` | Primary hover (lighter, glow grows) |
| `--primary-foreground` | `#FFFFFF` | Text on primary |
| `--primary-ring` | `#2E5206` @ 70% | 1px edge ring on primary |
| `--link` | `#4A7F0C` light / `#A6DD5C` dark | Text links |
| `--focus` | `#5E9E12` @ 28% | Focus glow |

### 2.2 Neutrals — light

| Token | Hex | Use |
|---|---|---|
| `--bg` | `#FFFFFF` | Page |
| `--bg-subtle` | `#F9F9FA` | Sidebar, showcase panels |
| `--bg-muted` | `#F3F3F4` | Hover rows, segmented control track |
| `--bg-active` | `#EDEDEF` | Selected nav item |
| `--border` | `#E6E6E8` | Hairlines, cards |
| `--border-input` | `#E0E0E3` | Input and secondary button ring |
| `--fg` | `#222222` | Primary text (soft black, not pure black) |
| `--fg-muted` | `#6B6F76` | Secondary text |
| `--fg-faint` | `#9A9DA3` | Placeholders, disabled |

### 2.3 Neutrals — dark

| Token | Hex | Use |
|---|---|---|
| `--bg` | `#18191B` | Page |
| `--bg-subtle` | `#141516` | Sidebar |
| `--bg-muted` | `#222326` | Hover rows |
| `--bg-active` | `#26272A` | Selected nav item |
| `--border` | `#2A2B2F` | Hairlines |
| `--border-input` | `#2E2F33` | Inputs |
| `--fg` | `#EDEDEF` | Primary text |
| `--fg-muted` | `#8A8F98` | Secondary text |
| `--fg-faint` | `#62666D` | Placeholders, disabled |

### 2.4 Status (form lifecycle + feedback)

| Status | Light bg / text | Dark bg / text |
|---|---|---|
| Live / success | `#E8F5D6` / `#3F6E0A` | `#263318` / `#A6DD5C` |
| Draft / neutral | `#F0F0F1` / `#6B6F76` | `#26272A` / `#8A8F98` |
| Closed / warning | `#FBEFE0` / `#8A5310` | `#33281A` / `#E0A85C` |
| Expired / danger | `#FDECEC` / `#B42318` | `#3A1F1F` / `#F08A8A` |
| Scheduled / info | `#E7EEFC` / `#2952B3` | `#1D2840` / `#8EAEF0` |
| Danger fill | `#DC2626`, hover `#C81E1E`, white text | same |

### 2.5 Typography (Inter)

| Token | Size / line | Weight | Use |
|---|---|---|---|
| `text-xs` | 11 / 16 | 500 | Badges, captions |
| `text-sm` | 12 / 16 | 400–500 | Compact controls, meta |
| `text-base` | 13 / 20 | 400 | Default UI text (Linear-like) |
| `text-md` | 14 / 20 | 400–500 | Comfortable controls, body |
| `text-lg` | 16 / 24 | 600 | Section titles |
| `text-xl` | 20 / 28 | 600, -0.4px | Page titles |
| `text-2xl` | 24 / 30 | 600, -0.5px | Auth and empty-state headings |

Weights: 400, 500, 600 only. Tabular numbers (`font-variant-numeric: tabular-nums`) for counts and tables.

### 2.6 Radius

`--radius-sm: 4px` (badges, kbd, checkbox) · `--radius: 6px` (buttons, inputs, menu items, tooltips) · `--radius-md: 8px` (inline cards) · `--radius-lg: 12px` (popovers, dropdowns, dialogs, toasts) · `--radius-full` (segmented control, switch, avatar, marketing CTAs)

### 2.7 Shadows (Aceternity-style layered)

```css
--shadow-btn-primary: inset 0 1px 0 rgb(255 255 255 / .3), 0 0 0 1px rgb(46 82 6 / .7), 0 1px 2px rgb(0 0 0 / .12), 0 4px 12px -2px rgb(94 158 18 / .4);
--shadow-btn:         0 0 0 1px var(--border-input), 0 1px 2px rgb(0 0 0 / .05);
--shadow-input:       0 0 0 1px var(--border-input), 0 1px 2px rgb(0 0 0 / .04);
--shadow-focus:       0 0 0 1px var(--primary), 0 0 0 3px rgb(94 158 18 / .28);
/* "Smooth" stacked shadows (Quality). Pair with a 0.5px var(--border) border. */
--shadow-card:    0 1px 1px rgb(44 49 55 / .04), 0 2px 2px rgb(44 49 55 / .04), 0 4px 4px rgb(44 49 55 / .04), 0 8px 8px -4px rgb(44 49 55 / .04);
--shadow-popover: 0 1px 1px rgb(44 49 55 / .04), 0 2px 2px rgb(44 49 55 / .04), 0 4px 4px -2px rgb(44 49 55 / .04), 0 8px 8px -4px rgb(44 49 55 / .04), 0 16px 16px -8px rgb(44 49 55 / .04), 0 12px 32px rgb(44 49 55 / .14);
--shadow-dialog:  0 1px 1px rgb(44 49 55 / .04), 0 4px 4px -2px rgb(44 49 55 / .04), 0 8px 8px -4px rgb(44 49 55 / .04), 0 16px 16px -8px rgb(44 49 55 / .1), 0 32px 32px -16px rgb(44 49 55 / .04), 0 6px 10px 5px rgb(0 0 0 / .12);
```

Dark mode replaces the large ambient layer with `0 8px 40px rgb(0 0 0 / .5)` and uses a 0.5px `#2A2B2F` border.

In dark mode, drop shadows get stronger (`/ .4`) and the top inset highlight drops to `/ .08`.

### 2.8 Motion

```css
--ease-out:    cubic-bezier(0.23, 1, 0.32, 1);     /* UI default */
--ease-spring: cubic-bezier(0.34, 1.18, 0.64, 1);  /* light bounce, entrances only */
--ease-in-out: cubic-bezier(0.77, 0, 0.175, 1);    /* on-screen movement */

--dur-press: 120ms;  /* button :active scale(.97) */
--dur-fast:  150ms;  /* exits, tooltips, hover */
--dur-base:  200ms;  /* dropdowns, popovers, overlays */
--dur-enter: 340ms;  /* dialogs, sheets (with --ease-spring) */
```

Rules (from Emil):
- Exits are faster than entrances and never bounce.
- No animation on keyboard-triggered actions (⌘K opens instantly).
- Never animate from `scale(0)`. Dialogs start at `scale(.92) translateY(10px)`, popovers at `scale(.96)`.
- Popovers and dropdowns scale from their trigger (`transform-origin: var(--reka-popper-transform-origin)`). Dialogs stay centered.
- Tooltips: delayed the first time, then instant while moving between triggers.
- Only animate `transform` and `opacity`. Never `transition: all`.
- Hover effects gated by `@media (hover: hover) and (pointer: fine)`.
- `prefers-reduced-motion`: keep fades, remove movement.

### 2.9 Sizes and density

Every control takes a `size` prop. Heights (from Quality's app: 28px buttons, 26px search, 34px inputs):

| Size | Button / select | Input | Text | Use |
|---|---|---|---|---|
| `xs` | 22px | 24px | 11px | Inline actions in tip bubbles, table rows |
| `sm` | 26px | 28px | 12px | Toolbars, search, dense panels |
| `md` | 28px | 32px | 13px | App default |
| `lg` | 36px | 38px | 14px | Sign-in, onboarding, respondent forms |

- App-wide density: `<html data-density="compact|comfortable">`. When no `size` is passed, `compact` uses `md` and `comfortable` uses `lg`.
- Rows (menus, tables, nav): compact 28px, comfortable 36px.

### 2.10 Respondent form theming

- Form owner picks one accent hex. If none, use `--primary` (`#5E9E12`).
- Set it as `--form-accent` on the form root. Derive hover with `color-mix(in oklch, var(--form-accent), white 8%)` and the focus glow at 28% alpha.
- Choose text on the accent automatically (white or `#222222`) from a contrast check in `useAccentColor()`.
- The layout, fonts and radius stay Outpost. Owners can also add a logo.

---

## 3. Dependencies

```bash
npm install tailwindcss @tailwindcss/vite reka-ui class-variance-authority clsx tailwind-merge
npm install @hugeicons/vue @hugeicons/core-free-icons
npm install vue-sonner vee-validate @vee-validate/zod zod
npm install vue-draggable-plus @vueuse/core
npm install @fontsource-variable/inter
npx shadcn-vue@latest init
```

`motion-v` gets added only if a component needs real springs or drag physics (builder drag, sheets).

---

## 4. File structure

```
src/
  styles/
    tokens.css          # @theme + :root / .dark variables (section 2)
    base.css            # resets, font, focus, reduced motion
  lib/
    cn.ts               # clsx + tailwind-merge
    density.ts          # useDensity(): get/set data-density
    theme.ts            # useTheme(): light | dark | system
    accent.ts           # useAccentColor(): respondent theming + contrast
  components/
    ui/                 # design system (atoms, molecules, organisms)
      button/
        Button.vue
        index.ts        # cva variants exported here
      input/ ...
    brand/
      Logo.vue          # Scout icon + wordmark
  pages/
    design/             # /design showcase (dev only)
      DesignPage.vue
      sections/ButtonSection.vue ...
```

Each component folder has `Component.vue` + `index.ts` (variants and export). Props are typed and every component accepts `class` for placement.

---

## 5. Component inventory

### Atoms
| Component | Variants / states |
|---|---|
| Button | primary, secondary, ghost, danger, link · xs/sm/md/lg + icon-only · loading, disabled |
| Input | text, email, password (show/hide), prefix/suffix icon · error |
| Textarea | auto-grow · error |
| Checkbox | checked, indeterminate, disabled |
| Radio | |
| Switch | |
| Label | with optional and required markers |
| Hint / FieldError | |
| Badge | neutral, success, warning, danger, info · 4px radius, leading status dot · form status presets |
| Avatar | image, initials fallback, sizes |
| Icon | Hugeicons wrapper with fixed sizes (14/16/18/20) |
| Spinner | |
| Kbd | |
| Separator | horizontal, vertical |
| Skeleton | |
| Logo | icon, wordmark, full · sizes |

### Molecules
| Component | Look (approved visual) |
|---|---|
| Field | Label 12px/500 above, 32px input, error text 12px red below |
| Select | Input-style trigger with up/down chevron; list in a popover with a lime check on the chosen item |
| Combobox | Same as Select, with a search input at the top |
| Date picker | Input with calendar icon, calendar in a popover |
| File drop zone | Dashed 0.5px border, icon + hint, lime ring when dragging over |
| Tooltip | Dark `#121212`, 11px/500 white text, optional shortcut in grey |
| Dropdown menu | 12px-radius popover, 4px padding, icon + label + shortcut, hairline separator, danger item in red |
| Popover | 12px-radius, title + hint + content + right-aligned actions |
| Tabs | Underline style: muted labels, active label in ink with a 1.5px underline; optional count pill ("Responses 248") |
| Count pill | Fully rounded, 10px/500, muted background, used in tabs and nav |
| Tag | Outlined 4px-radius label, 10px/500 ("Not connected yet", "Optional") |
| Tip bubble (coach mark) | Colored popover (info blue) with a "New" tag, title, one line, X, and a small "Got it" button; points at its trigger |
| Setting row | Title + grey description on the left, switch/select on the right, hairline between rows; dimmed when it doesn't apply |
| Checklist row | Filled rounded row (`--bg-muted`, 10px radius, 32px): icon, label, tag on the right; done rows go muted with a lime check. Used with a thin progress bar |
| Segmented control | Pill track `#F0F0F0`, white pill on the active option |
| Toast | vue-sonner, 12px-radius popover style, status icon + title + description |
| Alert / banner | Status-tinted background, icon, text, optional action |
| Empty state | Small illustration or icon, heading ("No responses yet"), one helpful line, optional action |
| Copy-link field | Read-only input + copy button with a check-mark swap |
| Pagination | Ghost buttons, current page as a secondary button |

### Organisms
| Component | Look (approved visual) |
|---|---|
| Card | White, 0.5px border, 8px radius, smooth card shadow, optional hairline footer |
| Dialog | 12px radius, title 15px/500 + X, labels 13px/500, right-aligned secondary + primary (`md`); light 20% dim behind it; light-bounce entrance |
| Sheet / drawer | Slides from the right (mobile: bottom), same surface as Dialog |
| Command palette | ⌘K, no animation, grouped results with shortcuts |
| App sidebar | `--bg-subtle` panel, icon + label rows, active row on `--bg-active` |
| Page header | Title, optional badge, actions on the right |
| Data table | Hairline rows, sticky header, compact/comfortable row height |
| Workspace switcher | Dropdown with workspace avatars and "Create workspace" |

### Page patterns
- **Sign-in**: centered 300px column, logo tile, heading, "Continue with Google" (secondary, full width), "Or" divider, email field, full-width primary, small terms line.

### Outpost-specific
Field-type palette, draggable field card, field settings panel, condition-builder row, step navigator, respondent form renderer, share panel

---

## 6. Phases

| Phase | Scope | Done when |
|---|---|---|
| 0 · Setup | Vite app, Tailwind v4, shadcn-vue init, Inter, Hugeicons, `cn`, theme + density composables | App runs, light/dark and density switch on `/design` |
| 1 · Tokens | `tokens.css` with every value in section 2, Foundations pages on `/design` (colors, type, radius, shadow, motion) | Every token visible in both modes |
| 2 · Atoms | All atoms in section 5 | Each atom shown in all variants, sizes and states, light and dark |
| 3 · Overlays | Tooltip, Dropdown, Popover, Dialog, Sheet, Toast | Motion matches section 2.8 |
| 4 · Molecules + organisms | The rest of section 5 | Used in a sample app screen |
| 5 · Outpost pieces | Builder and respondent components | Builder drag works; a themed respondent form renders |
| 6 · Audit | Run `break-ui`, `improve-animations` and an accessibility pass | Issues fixed or logged |

## 7. Per-component workflow

1. Preview: show the component visually (all variants and states) for approval.
2. Build: add it from shadcn-vue (`npx shadcn-vue@latest add <name>`) or write it, then restyle with tokens only. No raw hex in components.
3. Add it to `/design`: all variants × sizes × states, in light and dark, compact and comfortable.
4. Stress test with `break-ui`: long text, empty, huge numbers, non-Latin, emoji.
5. Motion check against the Emil checklist (section 2.8).
6. Accessibility: keyboard only, visible focus, screen reader labels, 4.5:1 text contrast.

## 8. Definition of done (per component)

- [ ] Uses tokens only
- [ ] Works in light and dark
- [ ] Works in compact and comfortable
- [ ] Every state shown on `/design`
- [ ] Keyboard accessible, soft lime focus glow
- [ ] `:active` press scale on anything pressable
- [ ] Button content always centered (`justify-content: center`), with or without icons, including full-width buttons
- [ ] Motion follows section 2.8, including reduced motion
- [ ] Survives `break-ui` worst-case data

## 9. Open items (decide when we reach them)

- Secondary, ghost and danger button looks: preview in Phase 2
- Empty-state illustrations: use Scout, or icons only?
- Marketing-site effects (Inspira UI): later, separate from the app

---

## 10. App structure (shell)

> **Built** (`src/components/app/`). Started from the ElevenLabs layout pattern,
> then made Outpost's own: usage card in the sidebar instead of a striped Upgrade
> button, no centered search bar, a primary "New form" in the nav, and a
> "Start a form" home instead of a text composer. The profile menu matches the
> approved mockup and is locked.

```
┌──────────────┬──────────────────────────────────────────────────────────────┐
│ ◧ outpost    │ [◫] Forms / Customer feedback   [🔍 Search ⌘K] [+ New form] 🔔• (◔SN) │
│              ├──────────────────────────────────────────────────────────────┤
│ ▣ Home       │                                                              │
│ ▤ Forms      │                        page content                          │
│ ▥ Responses 12│                                                             │
│ ▦ Templates  │                                                              │
│ ⚡ Automations│                                                             │
│ ▧ Uploads    │                                                              │
│ Pinned       │                                                              │
│ ■ Customer…  │                                                              │
│ Workspace    │                                                              │
│ ☺ Members    │                                                              │
│ ⚙ Settings   │                                                              │
│┌────────────┐│                                                              │
││Responses   ││                                                              │
││248 / 1,000 ││                                                              │
││▬▬▬──── Upg.││                                                              │
│└────────────┘│                                                              │
└──────────────┴──────────────────────────────────────────────────────────────┘
```

### 10.1 Sidebar (left) — `AppSidebar` + `SidebarUsage`

| Part | Spec |
|---|---|
| Size | 240px, `--bg`, 0.5px right border. Collapse: width animates 250ms on the drawer curve when clicked; the `[` shortcut is instant. State remembered. Below 768px it's a left Sheet. |
| Top | Logo (Scout tile + wordmark), links home. |
| Nav | Home, Forms, Responses (count), Templates, Automations, Uploads. |
| Pinned | Pinned forms with their color square. Hidden when none. |
| Workspace | Members, Settings. |
| Active item | One sliding pill (200ms ease-out), derived from the route (longest matching path). |
| Footer | **Usage card**: "Responses 248 / 1,000", thin lime bar, "25% of Free plan", Upgrade link. |

### 10.2 Top nav (52px) — `TopNav`

| Zone | Contents |
|---|---|
| Left | Sidebar toggle (tooltip "Toggle sidebar", shortcut `[`), breadcrumb with real names ("Forms / Customer feedback"). |
| Right | `SearchTrigger` ("Search ⌘K", opens the command palette), primary **New form** (shortcut `N`), `NotificationsPopover` (bell, lime unread dot, "Mark all read"), avatar in `UsageRing` → `ProfileMenu`. |
| Mobile | Search becomes an icon; New form hides. |

### 10.3 Profile menu (locked to the mockup) — `ProfileMenu`

Avatar in a usage ring (lime → amber above 80% → red at 100%). Menu, 300px, aligned to the right edge:

1. **Usage card**: ring, "Usage", Upgrade (primary xs); Responses this month 248 / 1,000; Forms 3 / 5.
2. **Current workspace card**: caption, name, plan, ⇄ button → submenu with workspaces (check on current) and Create workspace.
3. Settings · Manage workspace · Members · Billing · Theme › (Light/Dark/System) · Density › (Compact/Comfortable)
4. What's new · Docs and resources › · Keyboard shortcuts `?` · Terms and privacy ›
5. Sign out

### 10.4 Main content

- Scrolls on its own; sidebar and nav stay put.
- **Home**: greeting ("Good evening, Samuel" + one-line summary), a **Start a form** card (four choice tiles: Blank, Template, Import, Describe it; then a large title input + Create form), Recent forms (interactive cards), Templates.
- Other pages: `PageHeader` + content, max-width 1200px. Not-yet-built pages use `PlaceholderPage` so navigation works end to end.

### 10.5 Shortcuts and motion

- `⌘K` / `Ctrl+K` command palette, `[` sidebar, `N` new form (single keys ignored while typing).
- Keyboard-triggered open/close never animates (Emil). Menus and popovers grow from their trigger. The usage ring eases to new values; nothing loops.

### 10.6 Files

`src/components/app/`: `AppShell.vue`, `TopNav.vue`, `SearchTrigger.vue`, `NotificationsPopover.vue`, `ProfileMenu.vue`, `UsageRing.vue`, `SidebarUsage.vue`. Placeholder data lives in `src/lib/mock.ts` until the Go API is wired in.
