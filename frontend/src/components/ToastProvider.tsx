import React, { useEffect } from 'react';
import { Toast, ToastQueue } from '@heroui/react';
import { TOAST_EVENT, type ToastPayload, type ToastType } from '../lib/toast';

/** Toast content pushed into the HeroUI queue; `variant` drives the
 *  built-in indicator/color (success / danger / accent). */
interface ToastContent {
  title: string;
  description?: string;
  variant: 'accent' | 'success' | 'danger';
}

const VARIANT_BY_TYPE: Record<ToastType, ToastContent['variant']> = {
  success: 'success',
  error: 'danger',
  info: 'accent',
};

// Queue lives outside React so any module can keep using the framework-free
// `toast()` helper from lib/toast (window CustomEvent) with no prop drilling.
const queue = new ToastQueue<ToastContent>({ maxVisibleToasts: 5 });

/** Listens for the lib/toast CustomEvents and renders them through HeroUI's
 *  Toast.Provider (top-end placement, same auto-dismiss semantics). */
const ToastProvider: React.FC = () => {
  useEffect(() => {
    const handleToast = (event: Event) => {
      const payload = (event as CustomEvent<ToastPayload>).detail;
      queue.add(
        {
          title: payload.title,
          description: payload.message,
          variant: VARIANT_BY_TYPE[payload.type],
        },
        { timeout: payload.duration ?? 2600 },
      );
    };
    window.addEventListener(TOAST_EVENT, handleToast);
    return () => window.removeEventListener(TOAST_EVENT, handleToast);
  }, []);

  return (
    <Toast.Provider
      placement="top end"
      queue={queue}
      width={360}
      gap={12}
      maxVisibleToasts={5}
      aria-label="Notifications"
    />
  );
};

export default ToastProvider;
