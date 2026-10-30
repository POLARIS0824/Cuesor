# Cuesor for Obsidian

Cuesor shows the current input method state in the Obsidian editor with a small colored dot at the caret, a label that appears only when the mode changes, and an optional caret tint.

The plugin requires the Cuesor desktop app. IME state arrives over the local WebSocket bridge at `127.0.0.1:23333`. The browser DOM cannot expose the real IME mode, so the plugin does not guess from composition events.

## Features

- **Indicator Modes**:
  - **Caret dot with switch label**: A small dot at the caret encodes the mode by color and shape (orange circle for Chinese, blue square for English). A `中` or `EN` label appears for 800 ms after a switch.
  - **Caret color only**: The CodeMirror cursor changes color with the input mode.
  - **Both**: Dot, transient label, and caret color active together.
  - **Disabled**: Standard Obsidian cursor appearance.
- **Attention rules**: The dot dims while typing, returns to full opacity on a mode switch, and hides while an IME composition candidate window is open.
- **No fake caret**: When the caret cannot be located, nothing is drawn at a guessed position. A short chip in the window corner reports a mode switch instead.
- **Customization**: Dot size, offsets, shapes, idle and typing opacity, label text and duration, typing delay, composition hiding, and the corner chip are all configurable.
- **Colors**: Follow the active Cuesor color scheme, or set custom Chinese and English colors.
- **Tracking**: Handles multi-line editing, scrolling out of view, split editor leaves, and window blur.
- **Reconnect**: Retries the local bridge every 5 seconds when Cuesor is not running.

## Installation

1. Install and start the Cuesor desktop app. The plugin reads IME state from it.
2. Copy `main.js`, `manifest.json`, and `styles.css` to `<Vault>/.obsidian/plugins/cuesor-obsidian/`.
3. Open **Settings -> Community plugins** in Obsidian and enable **Cuesor**.
4. Adjust preferences in the **Cuesor** settings tab.

If Cuesor is installed somewhere unusual, set the executable path in the plugin settings.

The plugin version tracks the Cuesor desktop version. The build reads `../Cargo.toml` and fails when `manifest.json` or `package.json` drift from it.

## Building from source

```bash
cd obsidian-plugin
npm install
npm run build
```
