/**
 * Cuesor Obsidian Plugin Domain Types
 */

export type ImeMode = 'zh' | 'en' | 'unknown';

export type IndicatorMode = 'dot' | 'color' | 'both' | 'none';

export type DotShape = 'circle' | 'square' | 'diamond';

export const BRIDGE_HOST = '127.0.0.1';
export const BRIDGE_PORT = 23333;

export interface ColorSchemeConfig {
  syncWithCuesor: boolean;
  zh: string;
  en: string;
  // Legacy fields for backward compatibility migration
  zhLight?: string;
  zhDark?: string;
  enLight?: string;
  enDark?: string;
}

export interface DotConfig {
  sizePx: number;
  offsetX: number;
  offsetY: number;
  zhShape: DotShape;
  enShape: DotShape;
  idleOpacity: number;
  typingOpacity: number;
}

export interface LabelConfig {
  durationMs: number;
  offsetX: number;
  offsetY: number;
  textZh: string;
  textEn: string;
}

export interface BehaviorConfig {
  typingIdleMs: number;
  hideDuringComposition: boolean;
}

export interface CornerConfig {
  enabled: boolean;
  durationMs: number;
}

export interface BridgeConfig {
  cuesorPath: string;
}

export interface CuesorPluginSettings {
  indicatorMode: IndicatorMode;
  colors: ColorSchemeConfig;
  dot: DotConfig;
  label: LabelConfig;
  behavior: BehaviorConfig;
  corner: CornerConfig;
  bridge: BridgeConfig;
}

export const DEFAULT_SETTINGS: CuesorPluginSettings = {
  indicatorMode: 'both',
  colors: {
    syncWithCuesor: true,
    zh: '#F76B15',
    en: '#0090FF',
  },
  dot: {
    sizePx: 8,
    offsetX: 2,
    offsetY: 1,
    zhShape: 'circle',
    enShape: 'square',
    idleOpacity: 0.9,
    typingOpacity: 0.35,
  },
  label: {
    durationMs: 800,
    offsetX: 8,
    offsetY: -22,
    textZh: '中',
    textEn: 'EN',
  },
  behavior: {
    typingIdleMs: 400,
    hideDuringComposition: true,
  },
  corner: {
    enabled: true,
    durationMs: 1200,
  },
  bridge: {
    cuesorPath: '',
  },
};

export function isIndicatorMode(value: unknown): value is IndicatorMode {
  return value === 'dot' || value === 'color' || value === 'both' || value === 'none';
}

export function isDotShape(value: unknown): value is DotShape {
  return value === 'circle' || value === 'square' || value === 'diamond';
}

export function clampNumber(
  value: unknown,
  fallback: number,
  min: number,
  max: number,
  integer = false
): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) {
    return fallback;
  }
  const clamped = Math.min(max, Math.max(min, integer ? Math.round(value) : value));
  return integer ? Math.round(clamped) : clamped;
}
