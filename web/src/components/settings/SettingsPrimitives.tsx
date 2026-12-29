import { ReactNode } from 'react';
import { AlertTriangle, Check, Loader2, RotateCcw, Save } from 'lucide-react';

export interface SectionHeaderProps {
  title: string;
  description: string;
  saveStatus?: 'idle' | 'saving' | 'saved';
  actions?: ReactNode;
}

export function SectionHeader({
  title,
  description,
  saveStatus = 'idle',
  actions,
}: SectionHeaderProps) {
  return (
    <div className="flex flex-col justify-between gap-3 border-b border-slate-800/80 pb-4 sm:flex-row sm:items-end">
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2.5">
          <h2 className="text-base font-semibold tracking-tight text-white">{title}</h2>
          <SaveStatusBadge status={saveStatus} />
        </div>
        <p className="mt-1 text-xs text-slate-400">{description}</p>
      </div>
      {actions && <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}

export function SaveStatusBadge({ status }: { status: 'idle' | 'saving' | 'saved' }) {
  if (status === 'saving') {
    return (
      <span className="inline-flex items-center gap-1.5 rounded-full border border-slate-700/80 bg-slate-900/90 px-2.5 py-0.5 text-[11px] font-medium text-slate-300">
        <Loader2 className="h-3 w-3 animate-spin text-sky-400" />
        <span>Enregistrement…</span>
      </span>
    );
  }
  if (status === 'saved') {
    return (
      <span className="inline-flex items-center gap-1 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-0.5 text-[11px] font-medium text-emerald-300">
        <Check className="h-3 w-3" />
        <span>Enregistré</span>
      </span>
    );
  }
  return null;
}

export interface SettingsCardProps {
  icon?: ReactNode;
  iconBgClass?: string;
  title: string;
  description?: string;
  badge?: ReactNode;
  headerRight?: ReactNode;
  children: ReactNode;
  className?: string;
}

export function SettingsCard({
  icon,
  iconBgClass = 'bg-sky-500/12 text-sky-400',
  title,
  description,
  badge,
  headerRight,
  children,
  className = '',
}: SettingsCardProps) {
  return (
    <section
      className={`cloud-panel rounded-2xl border border-slate-800/80 bg-slate-900/70 p-5 ${className}`}
    >
      <div className="mb-4 flex flex-col justify-between gap-3 border-b border-slate-800/70 pb-3.5 sm:flex-row sm:items-center">
        <div className="flex min-w-0 items-center gap-3">
          {icon && (
            <div
              className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl ${iconBgClass}`}
            >
              {icon}
            </div>
          )}
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-sm font-semibold text-white">{title}</h3>
              {badge}
            </div>
            {description && <p className="mt-0.5 text-[11px] text-slate-400">{description}</p>}
          </div>
        </div>
        {headerRight && (
          <div className="flex shrink-0 flex-wrap items-center gap-2">{headerRight}</div>
        )}
      </div>
      {children}
    </section>
  );
}

export interface SettingsSwitchProps {
  checked: boolean;
  onChange: (checked: boolean) => void;
  disabled?: boolean;
  ariaLabel?: string;
  size?: 'sm' | 'md';
}

export function SettingsSwitch({
  checked,
  onChange,
  disabled = false,
  ariaLabel,
  size = 'md',
}: SettingsSwitchProps) {
  const trackSize = size === 'sm' ? 'h-5 w-9' : 'h-6 w-11';
  const thumbSize = size === 'sm' ? 'h-3.5 w-3.5' : 'h-4 w-4';
  const thumbTranslate =
    size === 'sm'
      ? checked
        ? 'translate-x-4.5'
        : 'translate-x-0.5'
      : checked
        ? 'translate-x-5.5'
        : 'translate-x-1';

  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={ariaLabel}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative inline-flex ${trackSize} shrink-0 items-center rounded-full border transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500/60 disabled:opacity-50 ${
        checked ? 'border-sky-400/50 bg-sky-500' : 'border-slate-700 bg-slate-800/90'
      }`}
    >
      <span
        className={`inline-block ${thumbSize} transform rounded-full bg-white shadow-xs transition-transform ${thumbTranslate}`}
      />
    </button>
  );
}

export interface SettingsRowProps {
  icon?: ReactNode;
  title: string;
  description?: string;
  control: ReactNode;
  disabled?: boolean;
  className?: string;
}

export function SettingsRow({
  icon,
  title,
  description,
  control,
  disabled = false,
  className = '',
}: SettingsRowProps) {
  return (
    <div
      className={`flex flex-col justify-between gap-3 rounded-xl border border-slate-800/75 bg-slate-950/40 px-4 py-3 transition sm:flex-row sm:items-center ${
        disabled ? 'opacity-50' : ''
      } ${className}`}
    >
      <div className="flex min-w-0 items-start gap-3">
        {icon && (
          <div className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-slate-800/80">
            {icon}
          </div>
        )}
        <div className="min-w-0">
          <div className="text-xs font-medium text-slate-100">{title}</div>
          {description && (
            <p className="mt-0.5 text-[11px] leading-relaxed text-slate-400">{description}</p>
          )}
        </div>
      </div>
      <div className="flex shrink-0 items-center justify-end gap-2.5">{control}</div>
    </div>
  );
}

export interface SettingsSliderProps {
  label: string;
  value: number;
  min: number;
  max: number;
  step?: number;
  unit?: string;
  description?: string;
  disabled?: boolean;
  onChange: (value: number) => void;
}

export function SettingsSlider({
  label,
  value,
  min,
  max,
  step = 1,
  unit = '',
  description,
  disabled = false,
  onChange,
}: SettingsSliderProps) {
  const pct = max > min ? Math.max(0, Math.min(100, ((value - min) / (max - min)) * 100)) : 0;
  return (
    <div
      className={`rounded-xl border border-slate-800/75 bg-slate-950/45 p-3.5 transition ${
        disabled ? 'opacity-50' : ''
      }`}
    >
      <div className="mb-2 flex items-center justify-between gap-2 text-xs">
        <span className="font-medium text-slate-200">{label}</span>
        <span className="rounded-md bg-slate-900 px-2 py-0.5 font-mono text-[11px] font-medium text-sky-400">
          {value}
          {unit}
        </span>
      </div>
      <input
        type="range"
        min={min}
        max={max}
        step={step}
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(Number(e.target.value))}
        className="h-1.5 w-full cursor-pointer appearance-none rounded-full bg-slate-800 accent-sky-500 disabled:cursor-not-allowed"
        style={{
          background: `linear-gradient(to right, var(--color-sky-500) 0%, var(--color-sky-500) ${pct}%, var(--color-slate-800) ${pct}%, var(--color-slate-800) 100%)`,
        }}
      />
      {description && <p className="mt-1.5 text-[10px] text-slate-500">{description}</p>}
    </div>
  );
}

export interface DirtySaveBarProps {
  dirty: boolean;
  saving: boolean;
  disabled?: boolean;
  onReset: () => void;
  onSave?: () => void;
  saveLabel?: string;
  isFormSubmit?: boolean;
}

export function DirtySaveBar({
  dirty,
  saving,
  disabled = false,
  onReset,
  onSave,
  saveLabel = 'Enregistrer',
  isFormSubmit = false,
}: DirtySaveBarProps) {
  if (!dirty) return null;

  return (
    <div className="sticky bottom-3 z-20 mt-4">
      <div className="cloud-modal-in flex flex-col justify-between gap-3 rounded-2xl border border-sky-500/35 bg-slate-900/95 px-4 py-3 shadow-2xl backdrop-blur-md sm:flex-row sm:items-center">
        <div className="flex items-center gap-2.5 text-xs">
          <span className="h-2 w-2 shrink-0 rounded-full bg-sky-400 shadow-[0_0_8px_var(--color-sky-400)]" />
          <span className="font-medium text-slate-100">Modifications non enregistrées</span>
        </div>
        <div className="flex items-center justify-end gap-2">
          <button
            type="button"
            disabled={saving}
            onClick={onReset}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-950/70 px-3.5 py-1.5 text-xs font-medium text-slate-300 transition hover:bg-slate-800 hover:text-white disabled:opacity-50"
          >
            <RotateCcw className="h-3.5 w-3.5" />
            <span>Annuler</span>
          </button>
          <button
            type={isFormSubmit ? 'submit' : 'button'}
            disabled={saving || disabled}
            onClick={isFormSubmit ? undefined : onSave}
            className="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-4 py-1.5 text-xs font-semibold text-slate-950 transition hover:bg-sky-400 disabled:opacity-50"
          >
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? 'Enregistrement…' : saveLabel}</span>
          </button>
        </div>
      </div>
    </div>
  );
}

export interface ConfirmDialogProps {
  open: boolean;
  title: string;
  description: string;
  confirmLabel?: string;
  cancelLabel?: string;
  tone?: 'danger' | 'warning';
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel = 'Confirmer',
  cancelLabel = 'Annuler',
  tone = 'danger',
  busy = false,
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 px-4 backdrop-blur-xs"
      onClick={(e) => {
        if (e.target === e.currentTarget && !busy) onCancel();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        className="cloud-modal-in w-full max-w-sm space-y-4 rounded-2xl border border-slate-800 bg-slate-900 p-5 shadow-2xl"
      >
        <div className="flex items-start gap-3">
          <div
            className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl ${
              tone === 'danger'
                ? 'bg-rose-500/15 text-rose-400'
                : 'bg-amber-500/15 text-amber-400'
            }`}
          >
            <AlertTriangle className="h-4 w-4" />
          </div>
          <div className="min-w-0">
            <h3 className="text-sm font-semibold text-white">{title}</h3>
            <p className="mt-1 text-xs leading-relaxed text-slate-400">{description}</p>
          </div>
        </div>
        <div className="flex justify-end gap-2 pt-1">
          <button
            type="button"
            disabled={busy}
            onClick={onCancel}
            className="rounded-xl border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 transition hover:bg-slate-800 disabled:opacity-50"
          >
            {cancelLabel}
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={onConfirm}
            className={`inline-flex items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition disabled:opacity-50 ${
              tone === 'danger'
                ? 'bg-rose-500 text-white hover:bg-rose-400'
                : 'bg-amber-500 text-neutral-950 hover:bg-amber-400'
            }`}
          >
            {busy && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            <span>{confirmLabel}</span>
          </button>
        </div>
      </div>
    </div>
  );
}
