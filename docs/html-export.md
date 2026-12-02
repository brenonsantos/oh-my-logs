# Interactive HTML Export ("Log Capsule")

`oml` can export any live session or saved log file into a **single, self-contained, 100% offline `.html` file** — a **Log Capsule** — that anyone can open in a web browser without installing `oml`.

---

## Exporting from the TUI

1. Press **`s`** to open the **Save Log** picker.
2. Press **`e`** to toggle the output format between **Text (`.txt`)** and **HTML Capsule (`.html`)**.
3. *(Optional)* Press **`p`** to customize the filename prefix, or **`:`** to type a custom path ending in `.html`.
4. Press **`Space`** (or **`Enter`**) to save.

All records in the active buffer — including parsed fields, frozen `Δt` anomaly levels, decoded payloads, bookmarks (`★`), and bench markers — are embedded into the `.html` file.

---

## Exporting from the CLI

Convert any saved `.txt` or `.log` file directly into an HTML Log Capsule:

```bash
# Auto-names output as demo.html
oml export --profile Zephyr demo.log

# Specify custom output path and title
oml export --html bug-report.html --profile Zephyr --title "Wi-Fi Reconnect Trace" demo.log
```

### Flags

| Flag | Description |
|------|-------------|
| `--html <path>` | Output `.html` path (defaults to `<input>.html`). |
| `--profile <name\|path>` | Parser profile name (e.g. `Zephyr`) or `.yaml` path. Omit for raw mode. |
| `--title <text>` | Custom HTML document title. |

---

## Interactive Browser Features

Every exported Log Capsule works completely offline (zero CDN or external assets):

- **Search & Jump (`/`):** Highlights matches in real time with a `1 / N` counter. Use **`▲` / `▼`**, **`Enter` / `Shift+Enter`** (inside search), or **`n` / `N`** (outside search) to jump directly to matches while keeping surrounding context.
- **Filter Mode (`Filter`):** Toggle to hide non-matching rows; combine with regex (**`.*`**), case-sensitivity (**`Aa`**), multi-select level pills (`ERR`, `WRN`, `INF`, `DBG`, `TX`), **`★ Pinned`**, and the **Module** dropdown.
- **Parsed ↔ Raw Toggle (`Raw`):** Switch cleanly between parsed columns and the unmodified raw serial lines.
- **Excel-Style Columns:** Columns auto-fit on load (hiding empty columns automatically). Drag any header divider to resize, or **double-click** a divider to auto-fit. Toggle line wrapping with **`Wrap`**.
- **Keyboard Navigation & Row Inspector:** Use **`↑` / `↓`** (or **`j` / `k`**) to move between rows and click (or press **`Enter`**) to inspect parsed fields, pretty-printed JSON payloads, decoded summaries, and raw bytes with one-click **`Copy Raw`**.
- **Dark / Light Theme:** Switch themes from the top-right toggle button.
