# QueryFlow Studio landing

Astro, static output, no framework runtime. Icons are Phosphor SVGs
inlined at build time by Astro through `Icon.astro`, so the page ships no
JavaScript for them.

```bash
pnpm dev      # localhost:4321
pnpm build    # → dist/
pnpm check
```

## Design

The page has its own look; what it shares with the app
is the data colours and the green of the mark. In the app green only means
live, local or safe; here it is also the brand colour.

- **Night paper.** A warm charcoal ground with faint specks. No gradients.
- **One solid green** (`--card`) for the lead card in each section and the
  visitor's own download. Every other surface is a neutral. `--accent` is the
  same hue lightened, for text on charcoal.
- **Figtree 800** for headlines only, **Libre Franklin** for text, **Geist
  Mono** for values and code.
- **The signature is the headline selection**: a caret drags across "ask
  questions" once on load. It is flagged "You", not a teammate's name, because
  the app is single-user.
- **Cards start at different heights**, 16px apart, with product windows
  running off an edge.

The hero grid sorts for real, because a landing page showing a grid you cannot
touch is a screenshot with extra steps.
