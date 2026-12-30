import { CSSProperties } from 'react';
import { AnimationPreset, BackgroundPreset } from '../api/client';

interface AppBackgroundProps {
  background: BackgroundPreset;
  animation: AnimationPreset;
  bgBlur: number;
  bgDim?: number;
  wallpaperUrl?: string | null;
  contained?: boolean;
  antiCoilWhine?: boolean;
}

const STARS = [
  { x: 8, y: 12, s: 2, d: '3.2s', dl: '-0.2s' },
  { x: 18, y: 28, s: 1.5, d: '4.5s', dl: '-1.1s' },
  { x: 27, y: 8, s: 2.5, d: '5.1s', dl: '-0.4s' },
  { x: 35, y: 42, s: 1.8, d: '3.8s', dl: '-2.0s' },
  { x: 46, y: 19, s: 2.2, d: '4.2s', dl: '-0.7s' },
  { x: 58, y: 11, s: 1.6, d: '3.5s', dl: '-1.8s' },
  { x: 67, y: 34, s: 2.4, d: '5.4s', dl: '-0.3s' },
  { x: 76, y: 15, s: 1.8, d: '4.0s', dl: '-2.5s' },
  { x: 88, y: 26, s: 2.2, d: '4.8s', dl: '-1.4s' },
  { x: 92, y: 54, s: 1.5, d: '3.6s', dl: '-0.9s' },
  { x: 14, y: 68, s: 2.2, d: '4.6s', dl: '-1.9s' },
  { x: 29, y: 78, s: 1.6, d: '3.4s', dl: '-0.5s' },
  { x: 48, y: 64, s: 2.0, d: '5.0s', dl: '-2.2s' },
  { x: 63, y: 82, s: 2.4, d: '4.1s', dl: '-1.2s' },
  { x: 81, y: 74, s: 1.8, d: '3.9s', dl: '-0.2s' },
  { x: 53, y: 46, s: 1.5, d: '4.7s', dl: '-2.7s' },
  { x: 7, y: 45, s: 2.0, d: '5.2s', dl: '-1.6s' },
  { x: 85, y: 9, s: 2.0, d: '3.7s', dl: '-0.8s' },
];

const PARTICLES = [
  { x: 8, s: 5, d: '13s', dl: '-2s' },
  { x: 17, s: 3, d: '16s', dl: '-7s' },
  { x: 26, s: 6, d: '14s', dl: '-11s' },
  { x: 36, s: 4, d: '18s', dl: '-4s' },
  { x: 47, s: 5, d: '12s', dl: '-9s' },
  { x: 56, s: 3, d: '15s', dl: '-1s' },
  { x: 65, s: 6, d: '17s', dl: '-13s' },
  { x: 74, s: 4, d: '13s', dl: '-6s' },
  { x: 83, s: 5, d: '19s', dl: '-10s' },
  { x: 92, s: 4, d: '14s', dl: '-3s' },
  { x: 31, s: 3, d: '15s', dl: '-8s' },
  { x: 69, s: 5, d: '16s', dl: '-5s' },
];

const METEORS = [
  { top: '6%', left: '74%', d: '6.5s', dl: '-0.4s' },
  { top: '16%', left: '94%', d: '8.2s', dl: '-3.1s' },
  { top: '3%', left: '52%', d: '7.4s', dl: '-5.2s' },
  { top: '28%', left: '88%', d: '9.1s', dl: '-1.8s' },
  { top: '11%', left: '64%', d: '7.8s', dl: '-4.4s' },
  { top: '22%', left: '98%', d: '6.9s', dl: '-2.6s' },
];

const BOKEH = [
  { x: 12, y: 18, size: 170, color: 'var(--cloud-ambient-glow)', d: '15s', dl: '0s' },
  { x: 76, y: 12, size: 220, color: 'var(--cloud-ambient-glow-2)', d: '19s', dl: '-4s' },
  { x: 48, y: 66, size: 200, color: 'var(--cloud-ambient-glow)', d: '17s', dl: '-8s' },
  { x: 84, y: 72, size: 150, color: 'var(--cloud-ambient-glow-2)', d: '14s', dl: '-2s' },
  { x: 22, y: 78, size: 180, color: 'var(--cloud-ambient-glow)', d: '21s', dl: '-6s' },
];

const RAIN_COLS = [6, 14, 23, 32, 41, 50, 59, 68, 77, 86, 94];

const SNOWFLAKES = [
  { x: 5, s: 4, d: '11s', dl: '-1s' },
  { x: 13, s: 3, d: '14s', dl: '-5s' },
  { x: 22, s: 5, d: '12s', dl: '-9s' },
  { x: 31, s: 3, d: '15s', dl: '-3s' },
  { x: 40, s: 4, d: '10s', dl: '-7s' },
  { x: 49, s: 5, d: '13s', dl: '-2s' },
  { x: 58, s: 3, d: '16s', dl: '-11s' },
  { x: 67, s: 4, d: '11s', dl: '-6s' },
  { x: 76, s: 5, d: '14s', dl: '-4s' },
  { x: 85, s: 3, d: '12s', dl: '-8s' },
  { x: 93, s: 4, d: '15s', dl: '-10s' },
  { x: 26, s: 3, d: '13s', dl: '-6s' },
  { x: 63, s: 4, d: '12s', dl: '-3s' },
  { x: 81, s: 3, d: '16s', dl: '-1s' },
];

function BackgroundLayer({
  background,
  bgBlur,
  bgDim = 40,
  wallpaperUrl,
}: {
  background: BackgroundPreset;
  bgBlur: number;
  bgDim?: number;
  wallpaperUrl?: string | null;
}) {
  if (background === 'none') return null;

  if (background === 'custom' && wallpaperUrl) {
    const dimOpacity = Math.max(0, Math.min(80, bgDim)) / 100;
    return (
      <>
        <img
          src={wallpaperUrl}
          alt=""
          className="h-full w-full scale-105 object-cover transition-all duration-300"
          style={{ filter: bgBlur > 0 ? `blur(${bgBlur}px)` : undefined }}
        />
        <div
          className="absolute inset-0 bg-slate-950 transition-opacity duration-200"
          style={{ opacity: dimOpacity }}
        />
      </>
    );
  }

  const styles: Partial<Record<BackgroundPreset, CSSProperties>> = {
    aurora: {
      backgroundImage:
        'radial-gradient(ellipse 80% 55% at 20% -10%, var(--cloud-ambient-glow), transparent 65%), radial-gradient(ellipse 60% 45% at 85% 10%, var(--cloud-ambient-glow-2), transparent 65%)',
    },
    mesh: {
      backgroundImage:
        'radial-gradient(circle at 12% 18%, var(--cloud-ambient-glow), transparent 40%), radial-gradient(circle at 86% 24%, var(--cloud-ambient-glow-2), transparent 38%), radial-gradient(circle at 55% 92%, var(--cloud-ambient-glow), transparent 45%)',
    },
    grid: {
      opacity: 0.35,
      backgroundImage:
        'linear-gradient(to right, rgba(148,163,184,0.14) 1px, transparent 1px), linear-gradient(to bottom, rgba(148,163,184,0.14) 1px, transparent 1px)',
      backgroundSize: '36px 36px',
    },
    sunset: {
      backgroundImage:
        'radial-gradient(ellipse 85% 55% at 15% 0%, rgba(251, 146, 60, 0.24), transparent 60%), radial-gradient(ellipse 75% 55% at 85% 15%, rgba(244, 63, 94, 0.22), transparent 62%), radial-gradient(ellipse 70% 50% at 50% 100%, rgba(99, 102, 241, 0.20), transparent 65%)',
    },
    ocean: {
      backgroundImage:
        'radial-gradient(ellipse 80% 60% at 10% 15%, rgba(6, 182, 212, 0.24), transparent 60%), radial-gradient(ellipse 70% 55% at 90% 80%, rgba(16, 185, 129, 0.18), transparent 60%), radial-gradient(ellipse 75% 50% at 50% 45%, rgba(37, 99, 235, 0.18), transparent 65%)',
    },
    forest: {
      backgroundImage:
        'radial-gradient(ellipse 85% 60% at 20% 5%, rgba(16, 185, 129, 0.22), transparent 62%), radial-gradient(ellipse 70% 55% at 85% 90%, rgba(132, 204, 22, 0.14), transparent 60%), radial-gradient(ellipse 65% 50% at 75% 15%, rgba(20, 184, 166, 0.16), transparent 60%)',
    },
    cosmos: {
      backgroundImage:
        'radial-gradient(1.2px 1.2px at 18% 24%, rgba(255,255,255,0.45), transparent), radial-gradient(1px 1px at 72% 16%, rgba(255,255,255,0.4), transparent), radial-gradient(1.4px 1.4px at 44% 68%, rgba(255,255,255,0.35), transparent), radial-gradient(ellipse 80% 55% at 25% 10%, rgba(139, 92, 246, 0.26), transparent 60%), radial-gradient(ellipse 70% 55% at 80% 85%, rgba(56, 189, 248, 0.20), transparent 60%)',
    },
    dots: {
      backgroundImage:
        'radial-gradient(rgba(148,163,184,0.22) 1px, transparent 1px), radial-gradient(ellipse 70% 50% at 50% 0%, var(--cloud-ambient-glow), transparent 65%)',
      backgroundSize: '24px 24px, 100% 100%',
    },
  };

  const st = styles[background];
  if (!st) return null;
  return <div className="absolute inset-0" style={st} />;
}

function AnimationLayer({ animation }: { animation: AnimationPreset }) {
  if (animation === 'none') return null;

  if (animation === 'aurora-flow') {
    return (
      <>
        <div
          className="anim-aurora-1 absolute -top-1/4 -left-1/4 h-[80%] w-[80%] rounded-full blur-3xl"
          style={{ background: 'radial-gradient(circle, var(--cloud-ambient-glow), transparent 70%)' }}
        />
        <div
          className="anim-aurora-2 absolute -right-1/4 -bottom-1/4 h-[75%] w-[75%] rounded-full blur-3xl"
          style={{ background: 'radial-gradient(circle, var(--cloud-ambient-glow-2), transparent 70%)' }}
        />
      </>
    );
  }

  if (animation === 'starfield') {
    return (
      <>
        {STARS.map((st, idx) => (
          <span
            key={idx}
            className="anim-star absolute rounded-full"
            style={
              {
                left: `${st.x}%`,
                top: `${st.y}%`,
                width: `${st.s * 2}px`,
                height: `${st.s * 2}px`,
                backgroundColor: 'var(--cloud-star-color)',
                boxShadow: '0 0 8px var(--color-sky-300)',
                animationDelay: st.dl,
                '--d': st.d,
              } as CSSProperties
            }
          />
        ))}
      </>
    );
  }

  if (animation === 'particles') {
    return (
      <>
        {PARTICLES.map((p, idx) => (
          <span
            key={idx}
            className="anim-particle absolute top-0 rounded-full"
            style={
              {
                left: `${p.x}%`,
                width: `${p.s * 2}px`,
                height: `${p.s * 2}px`,
                backgroundColor: 'var(--color-sky-400)',
                boxShadow: '0 0 12px var(--color-sky-400)',
                animationDelay: p.dl,
                '--d': p.d,
              } as CSSProperties
            }
          />
        ))}
      </>
    );
  }

  if (animation === 'waves') {
    return (
      <div className="absolute inset-x-0 bottom-0 h-56 overflow-hidden opacity-40">
        <svg
          viewBox="0 0 1440 320"
          preserveAspectRatio="none"
          className="anim-wave-1 absolute bottom-0 -left-[10%] h-full w-[120%]"
        >
          <path
            fill="var(--color-sky-500)"
            fillOpacity="0.28"
            d="M0,192L60,181.3C120,171,240,149,360,165.3C480,181,600,235,720,240C840,245,960,203,1080,170.7C1200,139,1320,117,1380,106.7L1440,96L1440,320L0,320Z"
          />
        </svg>
        <svg
          viewBox="0 0 1440 320"
          preserveAspectRatio="none"
          className="anim-wave-2 absolute bottom-0 -left-[10%] h-full w-[120%]"
        >
          <path
            fill="var(--color-sky-300)"
            fillOpacity="0.22"
            d="M0,256L80,229.3C160,203,320,149,480,154.7C640,160,800,224,960,224C1120,224,1280,160,1360,128L1440,96L1440,320L0,320Z"
          />
        </svg>
      </div>
    );
  }

  if (animation === 'meteor') {
    return (
      <>
        {METEORS.map((m, idx) => (
          <span
            key={idx}
            className="anim-meteor absolute h-0.5 w-28 rounded-full"
            style={
              {
                top: m.top,
                left: m.left,
                background: 'linear-gradient(90deg, var(--color-sky-300), transparent)',
                boxShadow: '0 0 10px var(--color-sky-400)',
                animationDelay: m.dl,
                '--d': m.d,
              } as CSSProperties
            }
          />
        ))}
      </>
    );
  }

  if (animation === 'pulse-rings') {
    return (
      <>
        {[0, -2.33, -4.66].map((delay, idx) => (
          <span
            key={idx}
            className="anim-ring absolute top-1/2 left-1/2 h-72 w-72 rounded-full border"
            style={{
              borderColor: 'var(--color-sky-400)',
              animationDelay: `${delay}s`,
            }}
          />
        ))}
      </>
    );
  }

  if (animation === 'bokeh') {
    return (
      <>
        {BOKEH.map((b, idx) => (
          <span
            key={idx}
            className="anim-bokeh absolute rounded-full blur-2xl"
            style={
              {
                left: `${b.x}%`,
                top: `${b.y}%`,
                width: `${b.size}px`,
                height: `${b.size}px`,
                backgroundColor: b.color,
                animationDelay: b.dl,
                '--d': b.d,
              } as CSSProperties
            }
          />
        ))}
      </>
    );
  }

  if (animation === 'matrix-rain') {
    return (
      <>
        {RAIN_COLS.map((x, idx) => (
          <span
            key={idx}
            className="anim-rain absolute top-0 w-[2px] rounded-full"
            style={
              {
                left: `${x}%`,
                height: `${70 + (idx % 3) * 45}px`,
                background: 'linear-gradient(180deg, transparent, var(--color-sky-400))',
                animationDelay: `${-(idx * 0.7)}s`,
                '--d': `${4.5 + (idx % 4) * 1.4}s`,
              } as CSSProperties
            }
          />
        ))}
      </>
    );
  }

  if (animation === 'prism') {
    return (
      <div
        className="anim-prism absolute top-1/2 left-1/2 h-[140vmax] w-[140vmax] opacity-25 blur-3xl"
        style={{
          background:
            'conic-gradient(from 0deg, var(--color-sky-500), transparent 22%, #8b5cf6 45%, transparent 68%, #10b981 88%, var(--color-sky-500))',
        }}
      />
    );
  }

  if (animation === 'snow') {
    return (
      <>
        {SNOWFLAKES.map((f, idx) => (
          <span
            key={idx}
            className="anim-snow absolute top-0 rounded-full"
            style={
              {
                left: `${f.x}%`,
                width: `${f.s}px`,
                height: `${f.s}px`,
                backgroundColor: 'var(--cloud-snow-color)',
                boxShadow: '0 0 6px var(--cloud-ambient-glow-2)',
                animationDelay: f.dl,
                '--d': f.d,
              } as CSSProperties
            }
          />
        ))}
      </>
    );
  }

  return null;
}

export function AppBackground({
  background,
  animation,
  bgBlur,
  bgDim = 40,
  wallpaperUrl,
  contained = false,
  antiCoilWhine = false,
}: AppBackgroundProps) {
  const effectiveAnimation: AnimationPreset = antiCoilWhine ? 'none' : animation;
  const effectiveBlur = antiCoilWhine ? 0 : bgBlur;

  if (background === 'none' && effectiveAnimation === 'none') return null;

  return (
    <div
      className={`pointer-events-none overflow-hidden ${
        contained ? 'absolute inset-0 z-0' : 'fixed inset-0 -z-10'
      }`}
      style={contained ? ({ '--cloud-travel-y': '220px' } as CSSProperties) : undefined}
      aria-hidden="true"
    >
      <BackgroundLayer
        background={background}
        bgBlur={effectiveBlur}
        bgDim={bgDim}
        wallpaperUrl={wallpaperUrl}
      />
      <AnimationLayer animation={effectiveAnimation} />
    </div>
  );
}
