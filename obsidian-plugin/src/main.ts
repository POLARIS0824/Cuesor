import { Notice, Plugin } from 'obsidian';
import { launchCuesor } from './cuesor-locator';
import { CursorColorManager } from './cursor-color-manager';
import { t } from './i18n';
import { ImeSensor } from './ime-sensor';
import { IndicatorOverlay } from './indicator-overlay';
import { CuesorSettingTab } from './settings-tab';
import { StateStore } from './state-store';
import {
  clampNumber,
  CuesorPluginSettings,
  DEFAULT_SETTINGS,
  IndicatorMode,
  isDotShape,
  isIndicatorMode,
} from './types';

function cloneDefaults(): CuesorPluginSettings {
  return {
    indicatorMode: DEFAULT_SETTINGS.indicatorMode,
    colors: { ...DEFAULT_SETTINGS.colors },
    dot: { ...DEFAULT_SETTINGS.dot },
    label: { ...DEFAULT_SETTINGS.label },
    behavior: { ...DEFAULT_SETTINGS.behavior },
    corner: { ...DEFAULT_SETTINGS.corner },
    bridge: { ...DEFAULT_SETTINGS.bridge },
  };
}

function asRecord(value: unknown): Record<string, unknown> | null {
  return typeof value === 'object' && value !== null ? (value as Record<string, unknown>) : null;
}

function nonEmptyText(value: unknown): string | null {
  return typeof value === 'string' && value.trim().length > 0 ? value.trim() : null;
}

export default class CuesorPlugin extends Plugin {
  public settings: CuesorPluginSettings = cloneDefaults();
  public store!: StateStore;
  public colorManager!: CursorColorManager;
  public overlay!: IndicatorOverlay;
  public sensor!: ImeSensor;

  public async onload(): Promise<void> {
    await this.loadSettings();

    this.store = new StateStore(this.settings);
    this.colorManager = new CursorColorManager();
    this.overlay = new IndicatorOverlay(this.app, this.store);
    this.sensor = new ImeSensor(this.store);

    this.colorManager.initialize();
    this.overlay.initialize();

    // Subscribe visual renderers to state changes
    this.register(
      this.store.subscribe((snapshot) => {
        this.colorManager.render(snapshot);
        this.overlay.render(snapshot);
      })
    );

    this.sensor.initialize();

    // Register user commands
    this.addCommand({
      id: 'toggle-indicator-mode',
      name: t('command_toggle_indicator_mode'),
      callback: () => {
        const modes: IndicatorMode[] = ['dot', 'color', 'both', 'none'];
        const nextIdx = (modes.indexOf(this.settings.indicatorMode) + 1) % modes.length;
        this.settings.indicatorMode = modes[nextIdx];
        this.saveSettings();
        new Notice(t('notice_indicator_mode_changed', { mode: this.settings.indicatorMode }));
      },
    });

    this.addCommand({
      id: 'launch-cuesor',
      name: t('command_launch_cuesor'),
      callback: async () => {
        const snapshot = this.store.getSnapshot();
        if (snapshot.bridgeConnected) {
          new Notice(t('notice_already_connected'));
          return;
        }

        const path = snapshot.cuesorPath;
        if (!path) {
          this.showDisconnectedNotice();
          return;
        }

        new Notice(t('notice_launching_cuesor'));
        const result = await launchCuesor(path);
        if (result.success) {
          setTimeout(() => {
            this.sensor.reconnectBridge();
          }, 1500);
        } else {
          new Notice(t('notice_launch_failed', { error: result.error || t('error_unknown') }));
        }
      },
    });

    this.addCommand({
      id: 'reconnect-cuesor-bridge',
      name: t('command_reconnect_bridge'),
      callback: () => {
        this.sensor.reconnectBridge();
        setTimeout(() => {
          const snapshot = this.store.getSnapshot();
          if (snapshot.bridgeConnected) {
            new Notice(t('notice_reconnected_success'));
          } else {
            this.showDisconnectedNotice();
          }
        }, 800);
      },
    });

    // Add settings tab
    this.addSettingTab(new CuesorSettingTab(this.app, this));
  }

  public showDisconnectedNotice(): void {
    const snapshot = this.store.getSnapshot();
    const path = snapshot.cuesorPath;

    const frag = document.createDocumentFragment();
    frag.appendText(t('notice_disconnected_header'));

    if (path) {
      const launchLink = frag.createEl('a', { text: t('notice_click_to_launch') });
      launchLink.style.textDecoration = 'underline';
      launchLink.style.cursor = 'pointer';
      launchLink.style.fontWeight = 'bold';
      launchLink.onclick = async (e) => {
        e.preventDefault();
        new Notice(t('notice_launching_cuesor'));
        const res = await launchCuesor(path);
        if (res.success) {
          setTimeout(() => this.sensor.reconnectBridge(), 1500);
        }
      };
    } else {
      frag.appendText(t('notice_disconnected_guide'));
    }

    new Notice(frag, 6000);
  }

  public onunload(): void {
    this.sensor.destroy();
    this.colorManager.destroy();
    this.overlay.destroy();
  }

  public async loadSettings(): Promise<void> {
    const loaded = (await this.loadData()) as Record<string, unknown> | null;
    const settings = cloneDefaults();
    if (!loaded) {
      this.settings = settings;
      return;
    }

    if (loaded.indicatorMode === 'badge') {
      settings.indicatorMode = 'dot';
    } else if (isIndicatorMode(loaded.indicatorMode)) {
      settings.indicatorMode = loaded.indicatorMode;
    }

    const colors = asRecord(loaded.colors);
    if (colors) {
      if (typeof colors.syncWithCuesor === 'boolean') {
        settings.colors.syncWithCuesor = colors.syncWithCuesor;
      }
      settings.colors.zh =
        nonEmptyText(colors.zh) ?? nonEmptyText(colors.zhLight) ?? settings.colors.zh;
      settings.colors.en =
        nonEmptyText(colors.en) ?? nonEmptyText(colors.enLight) ?? settings.colors.en;
    }

    const dot = asRecord(loaded.dot);
    if (dot) {
      settings.dot.sizePx = clampNumber(dot.sizePx, settings.dot.sizePx, 2, 24, true);
      settings.dot.offsetX = clampNumber(dot.offsetX, settings.dot.offsetX, -32, 32, true);
      settings.dot.offsetY = clampNumber(dot.offsetY, settings.dot.offsetY, -32, 32, true);
      if (isDotShape(dot.zhShape)) {
        settings.dot.zhShape = dot.zhShape;
      }
      if (isDotShape(dot.enShape)) {
        settings.dot.enShape = dot.enShape;
      }
      settings.dot.idleOpacity = clampNumber(dot.idleOpacity, settings.dot.idleOpacity, 0, 1);
      settings.dot.typingOpacity = clampNumber(
        dot.typingOpacity,
        settings.dot.typingOpacity,
        0,
        1
      );
    }

    const label = asRecord(loaded.label);
    const badge = asRecord(loaded.badge);
    if (label) {
      settings.label.durationMs = clampNumber(
        label.durationMs,
        settings.label.durationMs,
        0,
        5000,
        true
      );
      settings.label.offsetX = clampNumber(label.offsetX, settings.label.offsetX, -32, 64, true);
      settings.label.offsetY = clampNumber(label.offsetY, settings.label.offsetY, -64, 32, true);
    }
    settings.label.textZh =
      nonEmptyText(label?.textZh) ?? nonEmptyText(badge?.textZh) ?? settings.label.textZh;
    settings.label.textEn =
      nonEmptyText(label?.textEn) ?? nonEmptyText(badge?.textEn) ?? settings.label.textEn;

    const behavior = asRecord(loaded.behavior);
    if (behavior) {
      settings.behavior.typingIdleMs = clampNumber(
        behavior.typingIdleMs,
        settings.behavior.typingIdleMs,
        0,
        5000,
        true
      );
      if (typeof behavior.hideDuringComposition === 'boolean') {
        settings.behavior.hideDuringComposition = behavior.hideDuringComposition;
      }
    }

    const corner = asRecord(loaded.corner);
    if (corner) {
      if (typeof corner.enabled === 'boolean') {
        settings.corner.enabled = corner.enabled;
      }
      settings.corner.durationMs = clampNumber(
        corner.durationMs,
        settings.corner.durationMs,
        0,
        10000,
        true
      );
    }

    const bridge = asRecord(loaded.bridge);
    if (bridge) {
      settings.bridge.cuesorPath = nonEmptyText(bridge.cuesorPath) ?? '';
    }

    this.settings = settings;
  }

  public async saveSettings(): Promise<void> {
    await this.saveData(this.settings);
    this.store.updateSettings(this.settings);
  }
}
