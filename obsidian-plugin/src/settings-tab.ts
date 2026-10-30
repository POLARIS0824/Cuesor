import { App, DropdownComponent, PluginSettingTab, Setting, Notice } from 'obsidian';
import { launchCuesor, readCuesorSettingsColors } from './cuesor-locator';
import { t } from './i18n';
import type CuesorPlugin from './main';
import { BRIDGE_PORT, DEFAULT_SETTINGS, isDotShape, isIndicatorMode } from './types';

export class CuesorSettingTab extends PluginSettingTab {
  private readonly plugin: CuesorPlugin;
  private pathRefreshTimer: number | null = null;

  constructor(app: App, plugin: CuesorPlugin) {
    super(app, plugin);
    this.plugin = plugin;
  }

  public hide(): void {
    if (this.pathRefreshTimer !== null) {
      window.clearTimeout(this.pathRefreshTimer);
      this.pathRefreshTimer = null;
    }
    super.hide();
  }

  public display(): void {
    const { containerEl } = this;
    containerEl.empty();

    containerEl.createEl('h2', { text: t('settings_title') });

    this.renderStatusCard(containerEl);
    this.renderCoreSettings(containerEl);

    const mode = this.plugin.settings.indicatorMode;
    if (mode === 'color' || mode === 'both') {
      this.renderColorSettings(containerEl);
    }
    if (mode === 'dot' || mode === 'both') {
      this.renderDotSettings(containerEl);
      this.renderLabelSettings(containerEl);
      this.renderBehaviorSettings(containerEl);
      this.renderCornerSettings(containerEl);
    }

    this.renderBridgeSettings(containerEl);
  }

  private renderStatusCard(containerEl: HTMLElement): void {
    const snapshot = this.plugin.store.getSnapshot();
    const isConnected = snapshot.bridgeConnected;
    const resolvedPath = snapshot.cuesorPath;

    const card = containerEl.createDiv({
      cls: `cuesor-status-card ${isConnected ? 'connected' : 'disconnected'}`,
    });

    const header = card.createDiv({ cls: 'cuesor-status-header' });
    header.createSpan({ cls: 'cuesor-status-dot' });
    header.createSpan({
      cls: 'cuesor-status-title',
      text: isConnected ? t('status_title_connected') : t('status_title_disconnected'),
    });

    const desc = card.createDiv({ cls: 'cuesor-status-desc' });
    if (isConnected) {
      desc.setText(t('status_desc_connected', { port: BRIDGE_PORT }));
    } else {
      desc.setText(t('status_desc_disconnected', { port: BRIDGE_PORT }));

      const actions = card.createDiv({ cls: 'cuesor-status-actions' });
      const pathInfo = actions.createDiv({ cls: 'cuesor-detected-path' });

      if (resolvedPath) {
        pathInfo.createSpan({ text: t('status_detected_path') });
        pathInfo.createEl('code', { text: resolvedPath });

        const btnGroup = actions.createDiv({ cls: 'cuesor-btn-group' });
        const launchBtn = btnGroup.createEl('button', {
          text: t('status_btn_launch'),
          cls: 'mod-cta',
        });
        launchBtn.onclick = async () => {
          new Notice(t('notice_launching_cuesor'));
          const result = await launchCuesor(resolvedPath);
          if (result.success) {
            setTimeout(async () => {
              this.plugin.sensor.reconnectBridge();
              setTimeout(() => this.display(), 800);
            }, 1500);
          } else {
            new Notice(t('notice_launch_failed', { error: result.error || t('error_unknown') }));
          }
        };

        const retryBtn = btnGroup.createEl('button', { text: t('status_btn_retry') });
        retryBtn.onclick = () => {
          new Notice(t('notice_reconnecting'));
          this.plugin.sensor.reconnectBridge();
          setTimeout(() => this.display(), 600);
        };
      } else {
        pathInfo.setText(t('status_no_path_found'));
        const btnGroup = actions.createDiv({ cls: 'cuesor-btn-group' });
        const retryBtn = btnGroup.createEl('button', { text: t('status_btn_retry') });
        retryBtn.onclick = () => {
          new Notice(t('notice_reconnecting'));
          this.plugin.sensor.reconnectBridge();
          setTimeout(() => this.display(), 600);
        };
      }
    }
  }

  private renderCoreSettings(containerEl: HTMLElement): void {
    new Setting(containerEl)
      .setName(t('setting_indicator_mode_name'))
      .setDesc(t('setting_indicator_mode_desc'))
      .addDropdown((dropdown) => {
        dropdown
          .addOption('dot', t('setting_indicator_mode_dot'))
          .addOption('color', t('setting_indicator_mode_color'))
          .addOption('both', t('setting_indicator_mode_both'))
          .addOption('none', t('setting_indicator_mode_none'))
          .setValue(this.plugin.settings.indicatorMode)
          .onChange(async (value) => {
            if (!isIndicatorMode(value)) {
              return;
            }
            this.plugin.settings.indicatorMode = value;
            await this.plugin.saveSettings();
            this.display();
          });
      });
  }

  private renderColorSettings(containerEl: HTMLElement): void {
    containerEl.createEl('h3', { text: t('settings_group_color') });

    const effective = this.plugin.store.getEffectiveColors();

    new Setting(containerEl)
      .setName(t('setting_sync_cuesor_name'))
      .setDesc(t('setting_sync_cuesor_desc'))
      .addToggle((toggle) => {
        toggle
          .setValue(this.plugin.settings.colors.syncWithCuesor)
          .onChange(async (value) => {
            this.plugin.settings.colors.syncWithCuesor = value;
            await this.plugin.saveSettings();
            this.display();
          });
      });

    if (this.plugin.settings.colors.syncWithCuesor) {
      const swatchContainer = containerEl.createDiv({ cls: 'cuesor-color-swatches' });

      const zhItem = swatchContainer.createDiv({ cls: 'cuesor-swatch-item' });
      const zhCircle = zhItem.createSpan({ cls: 'cuesor-color-circle' });
      zhCircle.style.backgroundColor = effective.zh;
      zhItem.createSpan({ text: t('setting_swatch_zh', { color: effective.zh }) });

      const enItem = swatchContainer.createDiv({ cls: 'cuesor-swatch-item' });
      const enCircle = enItem.createSpan({ cls: 'cuesor-color-circle' });
      enCircle.style.backgroundColor = effective.en;
      enItem.createSpan({ text: t('setting_swatch_en', { color: effective.en }) });

      const refreshBtn = swatchContainer.createEl('button', {
        text: t('setting_btn_refresh_colors'),
      });
      refreshBtn.onclick = () => {
        const colors = readCuesorSettingsColors();
        if (colors) {
          this.plugin.store.updateCuesorColors(colors);
          new Notice(t('notice_colors_updated', { zh: colors.zh, en: colors.en }));
        } else {
          new Notice(t('notice_reading_config_failed'));
        }
        this.display();
      };
    } else {
      new Setting(containerEl)
        .setName(t('setting_custom_zh_name'))
        .setDesc(t('setting_custom_zh_desc'))
        .addColorPicker((color) => {
          color
            .setValue(this.plugin.settings.colors.zh || effective.zh)
            .onChange(async (value) => {
              this.plugin.settings.colors.zh = value;
              await this.plugin.saveSettings();
            });
        });

      new Setting(containerEl)
        .setName(t('setting_custom_en_name'))
        .setDesc(t('setting_custom_en_desc'))
        .addColorPicker((color) => {
          color
            .setValue(this.plugin.settings.colors.en || effective.en)
            .onChange(async (value) => {
              this.plugin.settings.colors.en = value;
              await this.plugin.saveSettings();
            });
        });
    }
  }

  private renderDotSettings(containerEl: HTMLElement): void {
    containerEl.createEl('h3', { text: t('settings_group_dot') });
    const dot = this.plugin.settings.dot;

    this.addSliderSetting(
      containerEl,
      t('setting_dot_size_name'),
      t('setting_dot_size_desc'),
      dot.sizePx,
      2,
      24,
      1,
      async (value) => {
        dot.sizePx = Math.round(value);
        await this.plugin.saveSettings();
      }
    );

    this.addSliderSetting(
      containerEl,
      t('setting_dot_offset_x_name'),
      t('setting_dot_offset_x_desc'),
      dot.offsetX,
      -32,
      32,
      1,
      async (value) => {
        dot.offsetX = Math.round(value);
        await this.plugin.saveSettings();
      }
    );

    this.addSliderSetting(
      containerEl,
      t('setting_dot_offset_y_name'),
      t('setting_dot_offset_y_desc'),
      dot.offsetY,
      -32,
      32,
      1,
      async (value) => {
        dot.offsetY = Math.round(value);
        await this.plugin.saveSettings();
      }
    );

    new Setting(containerEl)
      .setName(t('setting_dot_zh_shape_name'))
      .setDesc(t('setting_dot_zh_shape_desc'))
      .addDropdown((dropdown) => {
        this.addShapeOptions(dropdown);
        dropdown.setValue(dot.zhShape).onChange(async (value) => {
          if (isDotShape(value)) {
            dot.zhShape = value;
            await this.plugin.saveSettings();
          }
        });
      });

    new Setting(containerEl)
      .setName(t('setting_dot_en_shape_name'))
      .setDesc(t('setting_dot_en_shape_desc'))
      .addDropdown((dropdown) => {
        this.addShapeOptions(dropdown);
        dropdown.setValue(dot.enShape).onChange(async (value) => {
          if (isDotShape(value)) {
            dot.enShape = value;
            await this.plugin.saveSettings();
          }
        });
      });

    this.addSliderSetting(
      containerEl,
      t('setting_dot_idle_opacity_name'),
      t('setting_dot_idle_opacity_desc'),
      dot.idleOpacity,
      0,
      1,
      0.05,
      async (value) => {
        dot.idleOpacity = value;
        await this.plugin.saveSettings();
      }
    );

    this.addSliderSetting(
      containerEl,
      t('setting_dot_typing_opacity_name'),
      t('setting_dot_typing_opacity_desc'),
      dot.typingOpacity,
      0,
      1,
      0.05,
      async (value) => {
        dot.typingOpacity = value;
        await this.plugin.saveSettings();
      }
    );
  }

  private renderLabelSettings(containerEl: HTMLElement): void {
    containerEl.createEl('h3', { text: t('settings_group_label') });
    const label = this.plugin.settings.label;

    this.addSliderSetting(
      containerEl,
      t('setting_label_duration_name'),
      t('setting_label_duration_desc'),
      label.durationMs,
      0,
      5000,
      50,
      async (value) => {
        label.durationMs = Math.round(value);
        await this.plugin.saveSettings();
      }
    );

    this.addSliderSetting(
      containerEl,
      t('setting_label_offset_x_name'),
      t('setting_label_offset_x_desc'),
      label.offsetX,
      -32,
      64,
      1,
      async (value) => {
        label.offsetX = Math.round(value);
        await this.plugin.saveSettings();
      }
    );

    this.addSliderSetting(
      containerEl,
      t('setting_label_offset_y_name'),
      t('setting_label_offset_y_desc'),
      label.offsetY,
      -64,
      32,
      1,
      async (value) => {
        label.offsetY = Math.round(value);
        await this.plugin.saveSettings();
      }
    );

    new Setting(containerEl)
      .setName(t('setting_label_zh_name'))
      .setDesc(t('setting_label_zh_desc'))
      .addText((text) => {
        text
          .setPlaceholder(t('setting_label_zh_placeholder'))
          .setValue(label.textZh)
          .onChange(async (value) => {
            label.textZh = value.trim() || DEFAULT_SETTINGS.label.textZh;
            await this.plugin.saveSettings();
          });
      });

    new Setting(containerEl)
      .setName(t('setting_label_en_name'))
      .setDesc(t('setting_label_en_desc'))
      .addText((text) => {
        text
          .setPlaceholder(t('setting_label_en_placeholder'))
          .setValue(label.textEn)
          .onChange(async (value) => {
            label.textEn = value.trim() || DEFAULT_SETTINGS.label.textEn;
            await this.plugin.saveSettings();
          });
      });
  }

  private renderBehaviorSettings(containerEl: HTMLElement): void {
    containerEl.createEl('h3', { text: t('settings_group_behavior') });
    const behavior = this.plugin.settings.behavior;

    this.addSliderSetting(
      containerEl,
      t('setting_typing_idle_name'),
      t('setting_typing_idle_desc'),
      behavior.typingIdleMs,
      0,
      5000,
      50,
      async (value) => {
        behavior.typingIdleMs = Math.round(value);
        await this.plugin.saveSettings();
      }
    );

    new Setting(containerEl)
      .setName(t('setting_hide_composition_name'))
      .setDesc(t('setting_hide_composition_desc'))
      .addToggle((toggle) => {
        toggle.setValue(behavior.hideDuringComposition).onChange(async (value) => {
          behavior.hideDuringComposition = value;
          await this.plugin.saveSettings();
        });
      });
  }

  private renderCornerSettings(containerEl: HTMLElement): void {
    containerEl.createEl('h3', { text: t('settings_group_corner') });
    const corner = this.plugin.settings.corner;

    new Setting(containerEl)
      .setName(t('setting_corner_enabled_name'))
      .setDesc(t('setting_corner_enabled_desc'))
      .addToggle((toggle) => {
        toggle.setValue(corner.enabled).onChange(async (value) => {
          corner.enabled = value;
          await this.plugin.saveSettings();
        });
      });

    this.addSliderSetting(
      containerEl,
      t('setting_corner_duration_name'),
      t('setting_corner_duration_desc'),
      corner.durationMs,
      0,
      10000,
      100,
      async (value) => {
        corner.durationMs = Math.round(value);
        await this.plugin.saveSettings();
      }
    );
  }

  private renderBridgeSettings(containerEl: HTMLElement): void {
    containerEl.createEl('h3', { text: t('settings_group_bridge') });

    new Setting(containerEl)
      .setName(t('setting_cuesor_path_name'))
      .setDesc(t('setting_cuesor_path_desc'))
      .addText((text) => {
        text
          .setPlaceholder(t('setting_cuesor_path_placeholder'))
          .setValue(this.plugin.settings.bridge.cuesorPath || '')
          .onChange(async (value) => {
            this.plugin.settings.bridge.cuesorPath = value.trim();
            await this.plugin.saveSettings();

            if (this.pathRefreshTimer !== null) {
              window.clearTimeout(this.pathRefreshTimer);
            }
            this.pathRefreshTimer = window.setTimeout(() => {
              this.pathRefreshTimer = null;
              void this.plugin.sensor.refreshCuesorInfo();
            }, 500);
          });
      });
  }

  private addShapeOptions(dropdown: DropdownComponent): void {
    dropdown.addOption('circle', t('shape_circle'));
    dropdown.addOption('square', t('shape_square'));
    dropdown.addOption('diamond', t('shape_diamond'));
  }

  private addSliderSetting(
    containerEl: HTMLElement,
    name: string,
    desc: string,
    value: number,
    min: number,
    max: number,
    step: number,
    onChange: (value: number) => void | Promise<void>
  ): void {
    new Setting(containerEl)
      .setName(name)
      .setDesc(desc)
      .addSlider((slider) => {
        slider.setLimits(min, max, step).setValue(value).setDynamicTooltip().onChange(onChange);
      });
  }
}
