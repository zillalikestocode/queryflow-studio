# Changelog

## 0.2.0

**QueryFlow Studio is now free, with no account.** Sign-in, plans and monthly
limits are gone. The AI features run on your own OpenAI or OpenRouter key.

### If you're updating

- Your saved connections and query history stay as they are.
- AI features stay off until you add a key: open **Settings**, choose OpenAI
  or OpenRouter, and paste your key. Everything else works without one.
- Your provider bills you directly for what you use.

### New

- **Bring your own key.** Ask, Explain and Describe send requests straight
  from your machine to your provider. The key is stored in your system
  keychain and checked when you save it. You can also choose the model.
- **Sample rows for everyone.** Including a few rows with a question no longer
  needs a paid plan. It is still off until you turn it on.
- **Resizable query editor.** Drag its edge to make room for longer queries.
- New icons throughout.

### Fixed

- Results with two columns of the same name, such as `select a.id, b.id`, no
  longer crash the grid.
- Large results open faster, because rows are drawn as you scroll.
- The toolbar and sidebar no longer overlap in small windows, and long names
  are shortened cleanly.
- Durations and row counts are easier to read.

### Good to know

- macOS builds are not notarized by Apple yet. The first time you open the
  app, macOS may say it could not verify it: go to **System Settings →
  Privacy & Security** and click **Open Anyway**.
