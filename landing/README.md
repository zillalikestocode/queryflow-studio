# QueryFlow Studio landing

Astro, static output, no framework runtime. Icons are HugeIcons rendered at
build time — `Icon.astro` walks the icon's array into SVG markup, so the page
ships no JavaScript for them.

```bash
pnpm dev      # localhost:4321
pnpm build    # → dist/
pnpm check
```

## Design

Continuous with the application, not a separate identity. Same tokens, same
rule: green means live and is never decorative. Surfaces and rules are
translucent white, so one hairline sits right on every background.

- **Centred and lit.** One soft green radial glow at the top of the page is
  the light source; a faint dot grid gives the black a surface. Sections are
  centred columns with rounded, glass-like panels — the app's own radius and
  shadow scale.
- **Colour comes from typed data**, not decoration — the palette is the app's
  column-type colours. Primary buttons are a light fill, as in the app.
- **Display face is Archivo** at natural width, weight 600, tight tracking.
- **The signature is the hero window** — the live, sortable grid inside an
  app-shaped frame under the glow. The boundary section (what crosses to the
  service, with a switch that changes the payload) is the argument.

The hero grid sorts for real, because a landing page showing a grid you cannot
touch is a screenshot with extra steps.
