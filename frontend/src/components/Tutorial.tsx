import React, { useState, useEffect } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import { Button } from '@heroui/react';
import { OpenURL, SetTutorialDone } from '../api/bindings';
import { useTranslation } from '../i18n/I18nContext';

const WIKI_URL = 'https://github.com/SnishaperTeam/SniShaper/wiki';

interface TutorialStep {
  route: string | null; // null = final step (centered card, no target)
  selector?: string;
  titleKey: string;
  textKey: string;
}

// Step keys are static and exist in every locale, so t() cannot miss.
const STEPS: TutorialStep[] = [
  { route: '/dashboard', selector: '[data-tut="proxy-toggle"]', titleKey: 'tutorial.s1.title', textKey: 'tutorial.s1.text' },
  { route: '/dashboard', selector: '[data-tut="sys-proxy"]', titleKey: 'tutorial.s2.title', textKey: 'tutorial.s2.text' },
  { route: '/subscriptions', selector: '[data-tut="sub-input"]', titleKey: 'tutorial.s3.title', textKey: 'tutorial.s3.text' },
  { route: '/rules', selector: '[data-tut="rules-title"]', titleKey: 'tutorial.s4.title', textKey: 'tutorial.s4.text' },
  { route: '/settings', selector: '[data-tut="cert-section"]', titleKey: 'tutorial.s5.title', textKey: 'tutorial.s5.text' },
  { route: '/settings', selector: '[data-tut="tun-section"]', titleKey: 'tutorial.s6.title', textKey: 'tutorial.s6.text' },
  { route: null, titleKey: 'tutorial.s7.title', textKey: 'tutorial.s7.text' },
];

interface TutorialProps {
  onFinish: () => void;
}

const Tutorial: React.FC<TutorialProps> = ({ onFinish }) => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const [step, setStep] = useState(0);
  // undefined = locating, null = target not found (fallback to centered card)
  const [rect, setRect] = useState<DOMRect | null | undefined>(undefined);
  const current = STEPS[step];
  const isLast = step === STEPS.length - 1;

  const finish = async () => {
    try { await SetTutorialDone(); } catch { /* non-fatal */ }
    onFinish();
  };
  const next = () => {
    if (isLast) { void finish(); return; }
    setRect(undefined);
    setStep(step + 1);
  };

  // Suppress the first-run certificate modal while the tutorial is active —
  // the tutorial covers the certificate in its own step.
  useEffect(() => {
    sessionStorage.setItem('ca_modal_shown', 'true');
  }, []);

  // Navigate to the step's page, then locate and measure the target element.
  useEffect(() => {
    if (!current.route) return;
    if (location.pathname !== current.route) {
      navigate(current.route);
      return; // effect re-runs after the route changes
    }
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout>;
    const deadline = Date.now() + 4000;
    const locate = () => {
      if (cancelled) return;
      const el = current.selector ? document.querySelector(current.selector) : null;
      if (el) {
        (el as HTMLElement).scrollIntoView({ block: 'center' });
        requestAnimationFrame(() => {
          if (!cancelled) setRect((el as HTMLElement).getBoundingClientRect());
        });
        return;
      }
      if (Date.now() < deadline) {
        timer = setTimeout(locate, 200);
      } else {
        setRect(null);
      }
    };
    timer = setTimeout(locate, 80);
    return () => { cancelled = true; clearTimeout(timer); };
  }, [step, location.pathname, current, navigate]);

  // Keep the spotlight in sync when the window is resized.
  useEffect(() => {
    const onResize = () => {
      const el = current.selector ? document.querySelector(current.selector) : null;
      setRect(el ? (el as HTMLElement).getBoundingClientRect() : null);
    };
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, [current]);

  // Game-style advance: clicking the highlighted element moves to the next
  // step. The overlay itself is pointer-events:none, so the real button
  // receives the click and performs its real action.
  useEffect(() => {
    if (!current.selector) return;
    const onClick = (e: MouseEvent) => {
      const el = document.querySelector(current.selector as string);
      const node = e.target as Node;
      if (el && (node === el || el.contains(node))) next();
    };
    document.addEventListener('click', onClick, true);
    return () => document.removeEventListener('click', onClick, true);
  });

  const spot = rect && current.selector ? rect : null;
  const PAD = 8;
  const CALLOUT_W = 300;
  const calloutStyle: React.CSSProperties = spot
    ? (() => {
        const below = spot.bottom + 250 < window.innerHeight;
        const left = Math.min(Math.max(spot.left, 12), Math.max(12, window.innerWidth - CALLOUT_W - 12));
        return below
          ? { top: spot.bottom + 14, left }
          : { bottom: window.innerHeight - spot.top + 14, left };
      })()
    : { top: '50%', left: '50%', transform: 'translate(-50%, -50%)' };

  return (
    <div>
      {/* Full dim while transitioning / for the final step / when the target
          is missing. Blocks stray clicks (the callout sits above it). */}
      {!spot && <div className="fixed inset-0 z-[2000] bg-black/60" />}

      {/* Spotlight: the giant box-shadow dims everything except the target;
          pointer-events:none keeps the target clickable. */}
      {spot && (
        <div
          className="pointer-events-none fixed z-[2000] rounded-[10px] border-2 border-accent transition-all duration-300 ease-out"
          style={{
            top: spot.top - PAD,
            left: spot.left - PAD,
            width: spot.width + PAD * 2,
            height: spot.height + PAD * 2,
            boxShadow: '0 0 0 9999px rgba(0,0,0,0.6)',
          }}
        />
      )}

      {/* Callout */}
      <div
        className="fixed z-[2001] flex w-[300px] flex-col gap-3 rounded-xl border border-separator bg-surface p-5 shadow-lg"
        style={calloutStyle}
      >
        <span className="text-xs font-bold uppercase leading-none text-accent">
          {step + 1} / {STEPS.length}
        </span>
        <span className="text-sm font-bold text-foreground">{t(current.titleKey)}</span>
        <span className="text-sm leading-relaxed text-muted">{t(current.textKey)}</span>
        {isLast && (
          <Button fullWidth size="sm" variant="outline" onPress={() => { void OpenURL(WIKI_URL); }}>
            {t('tutorial.open_wiki')}
          </Button>
        )}
        <div className="flex gap-2">
          {!isLast && (
            <Button size="sm" variant="tertiary" className="flex-1 text-muted" onPress={() => { void finish(); }}>
              {t('tutorial.skip')}
            </Button>
          )}
          <Button size="sm" className="flex-1" onPress={next}>
            {isLast ? t('tutorial.done') : t('tutorial.next')}
          </Button>
        </div>
      </div>
    </div>
  );
};

export default Tutorial;
