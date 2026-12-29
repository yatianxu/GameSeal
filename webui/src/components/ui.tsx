import React, { useRef, useState } from 'react';
import { Check, CheckCircle2, Copy, AlertTriangle, XCircle, Loader2, MoveHorizontal, UploadCloud } from 'lucide-react';

export type ToastKind = 'ok' | 'warn' | 'error' | 'info';

export interface ToastItem {
  id: number;
  kind: ToastKind;
  text: string;
}

export function ToastHost({ toasts, onDismiss }: { toasts: ToastItem[]; onDismiss: (id: number) => void }) {
  return (
    <div className="toast-host" role="status" aria-live="polite">
      {toasts.map((t) => (
        <div key={t.id} className="toast" onClick={() => onDismiss(t.id)} title="点击关闭">
          {t.kind === 'ok' && <CheckCircle2 size={16} color="var(--ok)" />}
          {t.kind === 'warn' && <AlertTriangle size={16} color="var(--warn)" />}
          {t.kind === 'error' && <XCircle size={16} color="var(--danger)" />}
          {t.kind === 'info' && <Check size={16} color="var(--accent)" />}
          <span>{t.text}</span>
        </div>
      ))}
    </div>
  );
}

export function Button({
  variant = 'default',
  size = 'md',
  loading = false,
  icon,
  children,
  disabled,
  className = '',
  ...rest
}: React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: 'default' | 'primary' | 'danger' | 'ghost';
  size?: 'md' | 'sm';
  loading?: boolean;
  icon?: React.ReactNode;
}) {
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
  return (
    <button className={cls} disabled={disabled || loading} {...rest}>
      {loading ? <Loader2 size={15} className="spin" /> : icon}
      {children}
    </button>
  );
}

export function CopyChip({
  value,
  display,
  onCopied,
}: {
  value: string;
  display?: string;
  onCopied?: (msg: string) => void;
}) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async (e: React.MouseEvent) => {
    e.stopPropagation();
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      onCopied?.('已复制到剪贴板');
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      onCopied?.('复制失败，请手动选中');
    }
  };

  return (
    <button
      type="button"
      className="copy-chip"
      data-copied={copied ? 'true' : 'false'}
      onClick={handleCopy}
      title={`点击复制: ${value}`}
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
      aria-label="左右拖动对比图像"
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
