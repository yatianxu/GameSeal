import React, { useRef, useState } from 'react';
import {
  Check,
  CheckCircle2,
  Copy,
  AlertTriangle,
  XCircle,
  Loader2,
  MoveHorizontal,
  UploadCloud,
  Info,
} from 'lucide-react';

export type ToastKind = 'ok' | 'warn' | 'error' | 'info';

export interface ToastItem {
  id: number;
  kind: ToastKind;
  text: string;
}

export function ToastHost({
  toasts,
  onDismiss,
  dismissHint,
}: {
  toasts: ToastItem[];
  onDismiss: (id: number) => void;
  dismissHint: string;
}) {
  return (
    <div className="toast-host" role="status" aria-live="polite">
      {toasts.map((t) => (
        <div key={t.id} className="toast" onClick={() => onDismiss(t.id)} title={dismissHint}>
          {t.kind === 'ok' && <CheckCircle2 size={16} color="var(--ok)" style={{ flexShrink: 0 }} />}
          {t.kind === 'warn' && <AlertTriangle size={16} color="var(--warn)" style={{ flexShrink: 0 }} />}
          {t.kind === 'error' && <XCircle size={16} color="var(--danger)" style={{ flexShrink: 0 }} />}
          {t.kind === 'info' && <Check size={16} color="var(--accent)" style={{ flexShrink: 0 }} />}
          <span>{t.text}</span>
        </div>
      ))}
    </div>
  );
}

/**
 * Tactile Button with built-in feedback when unavailable:
 * Instead of silently ignoring clicks on a native `disabled` control, passing
 * `disabledReason` keeps the button focusable/hoverable with a clear tooltip,
 * shakes subtly on click, and triggers `onUnavailableClick(reason)` so the user
 * ALWAYS gets immediate, actionable feedback.
 */
export function Button({
  variant = 'default',
  size = 'md',
  loading = false,
  icon,
  disabledReason,
  onUnavailableClick,
  children,
  disabled,
  onClick,
  title,
  className = '',
  ...rest
}: React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: 'default' | 'primary' | 'danger' | 'ghost';
  size?: 'md' | 'sm';
  loading?: boolean;
  icon?: React.ReactNode;
  disabledReason?: string;
  onUnavailableClick?: (reason: string) => void;
}) {
  const [shaking, setShaking] = useState(false);
  const unavailable = Boolean(disabledReason) && !loading;

  const cls = [
    'btn',
    variant === 'primary' ? 'btn-primary' : '',
    variant === 'danger' ? 'btn-danger' : '',
    variant === 'ghost' ? 'btn-ghost' : '',
    size === 'sm' ? 'btn-sm' : '',
    className,
  ]
    .filter(Boolean)
    .join(' ');

  const handleClick = (e: React.MouseEvent<HTMLButtonElement>) => {
    if (unavailable && disabledReason) {
      e.preventDefault();
      setShaking(true);
      window.setTimeout(() => setShaking(false), 340);
      onUnavailableClick?.(disabledReason);
      return;
    }
    onClick?.(e);
  };

  return (
    <button
      type={rest.type ?? 'button'}
      className={cls}
      disabled={Boolean(disabled) || loading}
      aria-disabled={unavailable || Boolean(disabled) || loading}
      data-unavailable={unavailable ? 'true' : 'false'}
      data-shake={shaking ? 'true' : 'false'}
      title={unavailable ? disabledReason : title}
      onClick={handleClick}
      {...rest}
    >
      {loading ? <Loader2 size={15} className="spin" /> : unavailable ? <Info size={14} /> : icon}
      {children}
    </button>
  );
}

export function CopyChip({
  value,
  display,
  copiedMsg = 'Copied',
  copyFailedMsg = 'Copy failed',
  onCopied,
}: {
  value: string;
  display?: string;
  copiedMsg?: string;
  copyFailedMsg?: string;
  onCopied?: (msg: string) => void;
}) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async (e: React.MouseEvent) => {
    e.stopPropagation();
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      onCopied?.(copiedMsg);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      onCopied?.(copyFailedMsg);
    }
  };

  return (
    <button
      type="button"
      className="copy-chip"
      data-copied={copied ? 'true' : 'false'}
      onClick={handleCopy}
      title={value}
    >
      <span>{display || value}</span>
      {copied ? <Check size={13} /> : <Copy size={13} />}
    </button>
  );
}

export function SegmentedControl<T extends string>({
  options,
  value,
  onChange,
}: {
  options: Array<{ value: T; label: string }>;
  value: T;
  onChange: (v: T) => void;
}) {
  return (
    <div className="segmented" role="tablist">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="tab"
          aria-selected={value === o.value}
          className="segmented-btn"
          data-active={value === o.value ? 'true' : 'false'}
          onClick={() => onChange(o.value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

export function Dropzone({
  accept,
  multiple = false,
  title,
  subtitle,
  onFiles,
}: {
  accept: string;
  multiple?: boolean;
  title: string;
  subtitle: string;
  onFiles: (files: File[]) => void;
}) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [dragging, setDragging] = useState(false);

  return (
    <div
      className="dropzone"
      data-drag={dragging ? 'true' : 'false'}
      onClick={() => inputRef.current?.click()}
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={(e) => {
        e.preventDefault();
        setDragging(false);
        const list = Array.from(e.dataTransfer.files || []);
        if (list.length > 0) onFiles(list);
      }}
    >
      <input
        ref={inputRef}
        type="file"
        accept={accept}
        multiple={multiple}
        style={{ display: 'none' }}
        onChange={(e) => {
          const list = Array.from(e.target.files || []);
          if (list.length > 0) onFiles(list);
          e.target.value = '';
        }}
      />
      <UploadCloud size={26} color="var(--accent)" style={{ marginBottom: 8 }} />
      <div style={{ fontWeight: 600, fontSize: 14 }}>{title}</div>
      <div style={{ fontSize: 12.5, color: 'var(--ink-muted)', marginTop: 4 }}>{subtitle}</div>
    </div>
  );
}

export function ImageComparator({
  leftSrc,
  rightSrc,
  leftLabel,
  rightLabel,
}: {
  leftSrc: string;
  rightSrc: string;
  leftLabel: string;
  rightLabel: string;
}) {
  const [pos, setPos] = useState(50);
  const frameRef = useRef<HTMLDivElement>(null);

  const updatePos = (clientX: number) => {
    const rect = frameRef.current?.getBoundingClientRect();
    if (!rect || rect.width <= 0) return;
    const pct = ((clientX - rect.left) / rect.width) * 100;
    setPos(Math.max(4, Math.min(96, pct)));
  };

  return (
    <div
      ref={frameRef}
      className="compare-frame"
      onPointerDown={(e) => {
        e.currentTarget.setPointerCapture(e.pointerId);
        updatePos(e.clientX);
      }}
      onPointerMove={(e) => {
        if (e.buttons === 1) updatePos(e.clientX);
      }}
      aria-label={`${leftLabel} / ${rightLabel}`}
    >
      <img src={rightSrc} alt={rightLabel} className="compare-img" draggable={false} />
      <img
        src={leftSrc}
        alt={leftLabel}
        className="compare-img"
        draggable={false}
        style={{ clipPath: `inset(0 ${100 - pos}% 0 0)` }}
      />
      <span className="compare-tag" style={{ left: 10 }}>
        {leftLabel}
      </span>
      <span className="compare-tag" style={{ right: 10 }}>
        {rightLabel}
      </span>
      <div className="compare-handle" style={{ left: `${pos}%` }}>
        <div className="compare-knob">
          <MoveHorizontal size={16} />
        </div>
      </div>
    </div>
  );
}
