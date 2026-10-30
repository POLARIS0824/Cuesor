/**
 English translations for Cuesor Obsidian Plugin
 */
export const en = {
  // Commands
  command_toggle_indicator_mode: 'Toggle indicator mode (Dot / Color / Both / Disabled)',
  command_launch_cuesor: 'Launch Cuesor desktop app',
  command_reconnect_bridge: 'Reconnect to Cuesor desktop',

  // Notices
  notice_indicator_mode_changed: 'Cuesor indicator mode changed to: {mode}',
  notice_already_connected: 'Cuesor desktop is already running and connected.',
  notice_launching_cuesor: 'Launching Cuesor desktop app...',
  notice_launch_failed: 'Launch failed: {error}',
  notice_reconnected_success: 'Successfully connected to Cuesor desktop.',
  notice_disconnected_header: 'Not connected to Cuesor desktop. ',
  notice_click_to_launch: 'Click to launch Cuesor',
  notice_disconnected_guide: 'Please configure the executable path in settings or start Cuesor manually.',
  notice_reading_config_failed: 'Failed to read Cuesor settings file. Please ensure Cuesor is installed and running.',
  notice_colors_updated: 'Updated Cuesor colors: Chinese {zh}, English {en}',
  notice_reconnecting: 'Reconnecting to Cuesor...',

  // Settings tab headers
  settings_title: 'Cuesor - Cursor & IME Status Indicator',
  settings_group_color: 'Caret Color Settings',
  settings_group_dot: 'Caret Dot Settings',
  settings_group_label: 'Switch Label Settings',
  settings_group_behavior: 'Typing Behavior',
  settings_group_corner: 'Corner Fallback Chip',
  settings_group_bridge: 'Desktop Bridge Settings',

  // Status card
  status_title_connected: 'Cuesor Desktop: Connected',
  status_title_disconnected: 'Cuesor Desktop: Disconnected',
  status_desc_connected: 'Connected to Cuesor on port {port}. Reading the system IME state over the local bridge.',
  status_desc_disconnected: 'Cuesor desktop is not running or port {port} is unavailable. This plugin depends on Cuesor for IME state, so start the desktop app first.',
  status_detected_path: 'Detected executable path: ',
  status_btn_launch: 'Launch Cuesor',
  status_btn_retry: 'Retry Connection',
  status_no_path_found: 'Cuesor installation path was not detected automatically. You can specify it manually in advanced settings below, or start Cuesor manually.',

  // Core settings
  setting_indicator_mode_name: 'Indicator display mode',
  setting_indicator_mode_desc: 'Choose how to indicate Chinese/English input mode: a caret dot with a transient label, the caret color, or both.',
  setting_indicator_mode_dot: 'Caret dot with switch label',
  setting_indicator_mode_color: 'Caret color only',
  setting_indicator_mode_both: 'Dot and caret color',
  setting_indicator_mode_none: 'Disable indicator',

  // Color settings
  setting_sync_cuesor_name: 'Sync with Cuesor colors',
  setting_sync_cuesor_desc: 'Enabled by default. Automatically syncs with the active color scheme in the Cuesor desktop app.',
  setting_swatch_zh: 'Chinese mode: {color}',
  setting_swatch_en: 'English mode: {color}',
  setting_btn_refresh_colors: 'Reload colors from Cuesor',
  setting_custom_zh_name: 'Custom Chinese mode color',
  setting_custom_zh_desc: 'Caret and dot color when in Chinese IME mode.',
  setting_custom_en_name: 'Custom English mode color',
  setting_custom_en_desc: 'Caret and dot color when in English IME mode.',

  // Dot settings
  setting_dot_size_name: 'Dot size',
  setting_dot_size_desc: 'Dot diameter in pixels.',
  setting_dot_offset_x_name: 'Dot horizontal offset',
  setting_dot_offset_x_desc: 'Offset from the caret left edge, in pixels.',
  setting_dot_offset_y_name: 'Dot vertical offset',
  setting_dot_offset_y_desc: 'Offset from the caret bottom, in pixels.',
  setting_dot_zh_shape_name: 'Chinese mode shape',
  setting_dot_zh_shape_desc: 'Shape of the dot in Chinese mode.',
  setting_dot_en_shape_name: 'English mode shape',
  setting_dot_en_shape_desc: 'Shape of the dot in English mode.',
  setting_dot_idle_opacity_name: 'Idle opacity',
  setting_dot_idle_opacity_desc: 'Dot opacity when the caret is idle.',
  setting_dot_typing_opacity_name: 'Typing opacity',
  setting_dot_typing_opacity_desc: 'Dot opacity while typing.',
  shape_circle: 'Circle',
  shape_square: 'Square',
  shape_diamond: 'Diamond',

  // Label settings
  setting_label_duration_name: 'Label duration',
  setting_label_duration_desc: 'How long the label stays visible after a mode switch, in milliseconds.',
  setting_label_offset_x_name: 'Label horizontal offset',
  setting_label_offset_x_desc: 'Offset from the caret left edge, in pixels.',
  setting_label_offset_y_name: 'Label vertical offset',
  setting_label_offset_y_desc: 'Offset above the caret; the label flips below when it would leave the editor.',
  setting_label_zh_name: 'Chinese label text',
  setting_label_zh_desc: 'Text shown after switching to Chinese mode.',
  setting_label_zh_placeholder: '中',
  setting_label_en_name: 'English label text',
  setting_label_en_desc: 'Text shown after switching to English mode.',
  setting_label_en_placeholder: 'EN',

  // Behavior settings
  setting_typing_idle_name: 'Typing idle delay',
  setting_typing_idle_desc: 'How long after the last keystroke the dot returns to idle opacity, in milliseconds.',
  setting_hide_composition_name: 'Hide during IME composition',
  setting_hide_composition_desc: 'Hide the dot and label while the candidate window is open.',

  // Corner settings
  setting_corner_enabled_name: 'Corner chip',
  setting_corner_enabled_desc: 'Show a small chip in the bottom-right corner when the caret cannot be located during a mode switch.',
  setting_corner_duration_name: 'Corner chip duration',
  setting_corner_duration_desc: 'How long the corner chip stays visible, in milliseconds.',

  // Bridge settings
  setting_cuesor_path_name: 'Custom Cuesor executable path',
  setting_cuesor_path_desc: 'If Cuesor.exe was not detected automatically, enter its full absolute path here.',
  setting_cuesor_path_placeholder: 'e.g. D:\\Code\\Cuesor\\target\\debug\\Cuesor.exe',

  // System errors
  error_windows_only: 'Cuesor only supports Windows.',
  error_process_spawn_failed: 'Unable to invoke system process component.',
  error_executable_not_found: 'Executable does not exist: {path}',
  error_unknown: 'Unknown error',
};
