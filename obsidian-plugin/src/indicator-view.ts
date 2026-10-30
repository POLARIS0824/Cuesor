import type { CaretAnchor, CaretRect } from './caret-geometry';
import type { CuesorPluginSettings, DotShape, ImeMode } from './types';

export interface IndicatorInputs {
  readonly mode: ImeMode;
  readonly anchor: CaretAnchor | null;
  readonly windowFocused: boolean;
  readonly composing: boolean;
  readonly now: number;
  readonly lastModeChangeAt: number | null;
  readonly lastKeystrokeAt: number | null;
  readonly settings: CuesorPluginSettings;
  readonly colors: { zh: string; en: string };
}

export interface IndicatorDotView {
  readonly x: number;
  readonly y: number;
  readonly size: number;
  readonly opacity: number;
  readonly color: string;
  readonly shape: DotShape;
}

export interface IndicatorLabelView {
  readonly text: string;
  readonly x: number;
  readonly y: number;
  readonly color: string;
}

export interface IndicatorCornerView {
  readonly text: string;
  readonly color: string;
}

export interface IndicatorView {
  readonly dot: IndicatorDotView | null;
  readonly label: IndicatorLabelView | null;
  readonly corner: IndicatorCornerView | null;
  readonly nextDeadlineAt: number | null;
}

const HIDDEN: IndicatorView = {
  dot: null,
  label: null,
  corner: null,
  nextDeadlineAt: null,
};

// The pure view cannot measure the label pill, so edge flipping uses its compact CSS height.
const LABEL_HEIGHT_ESTIMATE = 20;

function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), Math.max(min, max));
}

function modeText(mode: 'zh' | 'en', settings: CuesorPluginSettings): string {
  return mode === 'zh' ? settings.label.textZh : settings.label.textEn;
}

function modeColor(mode: 'zh' | 'en', colors: { zh: string; en: string }): string {
  return mode === 'zh' ? colors.zh : colors.en;
}

function modeShape(mode: 'zh' | 'en', settings: CuesorPluginSettings): DotShape {
  return mode === 'zh' ? settings.dot.zhShape : settings.dot.enShape;
}

function labelPosition(
  rect: CaretRect,
  clip: CaretRect,
  settings: CuesorPluginSettings,
  text: string
): { x: number; y: number } {
  const estimatedWidth = 18 + Array.from(text).length * 8;
  const x = clamp(rect.left + settings.label.offsetX, clip.left, clip.right - estimatedWidth);

  let y = rect.top + settings.label.offsetY;
  if (y < clip.top) {
    y = rect.bottom + Math.max(0, -settings.label.offsetY - LABEL_HEIGHT_ESTIMATE);
  }
  y = clamp(y, clip.top, clip.bottom - LABEL_HEIGHT_ESTIMATE);

  return { x, y };
}

export function computeIndicatorView(input: IndicatorInputs): IndicatorView {
  const { mode, anchor, windowFocused, composing, now, settings, colors } = input;
  const { indicatorMode, dot, label, behavior, corner } = settings;

  const dotEnabled = indicatorMode === 'dot' || indicatorMode === 'both';
  if (!dotEnabled || mode === 'unknown') {
    return HIDDEN;
  }

  if (composing && behavior.hideDuringComposition) {
    return HIDDEN;
  }

  if (!windowFocused) {
    return HIDDEN;
  }

  const switchDeadline =
    input.lastModeChangeAt === null ? null : input.lastModeChangeAt + label.durationMs;
  const switchActive = switchDeadline !== null && now < switchDeadline;
  const cornerDeadline =
    input.lastModeChangeAt === null ? null : input.lastModeChangeAt + corner.durationMs;
  const cornerActive = cornerDeadline !== null && corner.enabled && now < cornerDeadline;

  if (!anchor) {
    if (!cornerActive || cornerDeadline === null) {
      return HIDDEN;
    }
    return {
      dot: null,
      label: null,
      corner: {
        text: modeText(mode, settings),
        color: modeColor(mode, colors),
      },
      nextDeadlineAt: cornerDeadline,
    };
  }

  const size = dot.sizePx;
  const x = clamp(anchor.rect.left + dot.offsetX, anchor.clip.left, anchor.clip.right - size);
  const y = clamp(anchor.rect.bottom - size + dot.offsetY, anchor.clip.top, anchor.clip.bottom - size);

  const typing =
    input.lastKeystrokeAt !== null && now - input.lastKeystrokeAt < behavior.typingIdleMs;
  const typingDeadline =
    typing && input.lastKeystrokeAt !== null
      ? input.lastKeystrokeAt + behavior.typingIdleMs
      : null;

  if (switchActive && switchDeadline !== null) {
    const text = modeText(mode, settings);
    const labelPos = labelPosition(anchor.rect, anchor.clip, settings, text);
    return {
      dot: {
        x,
        y,
        size,
        opacity: 1,
        color: modeColor(mode, colors),
        shape: modeShape(mode, settings),
      },
      label: {
        text,
        x: labelPos.x,
        y: labelPos.y,
        color: modeColor(mode, colors),
      },
      corner: null,
      nextDeadlineAt: switchDeadline,
    };
  }

  return {
    dot: {
      x,
      y,
      size,
      opacity: typing ? dot.typingOpacity : dot.idleOpacity,
      color: modeColor(mode, colors),
      shape: modeShape(mode, settings),
    },
    label: null,
    corner: null,
    nextDeadlineAt: typingDeadline,
  };
}
