import React, { useCallback } from 'react';
import { Button, Tooltip } from '@heroui/react';
import { Minus, Square, X } from '../lib/icons';
import { useTranslation } from '../i18n/I18nContext';
import {
  HandleWindowClose,
  WindowMinimise,
  WindowToggleMaximise
} from "../api/bindings";

const WindowControls: React.FC = React.memo(() => {
  const { t } = useTranslation();
  const handleMinimise = useCallback(async () => {
    try {
      await WindowMinimise();
    } catch (e) {
      console.error("WindowMinimise failed:", e);
    }
  }, []);

  const handleToggleMaximise = useCallback(async () => {
    try {
      await WindowToggleMaximise();
    } catch (e) {
      console.error("WindowToggleMaximise failed:", e);
    }
  }, []);

  const handleClose = useCallback(async () => {
    try {
      await HandleWindowClose();
    } catch (e) {
      console.error("HandleWindowClose failed:", e);
    }
  }, []);

  return (
    <div
      className="flex items-center gap-1"
      style={{ '--wails-draggable': 'no-drag' } as React.CSSProperties}
    >
      <Tooltip delay={0}>
        <Button
          isIconOnly
          size="sm"
          variant="tertiary"
          aria-label={t('window.minimize')}
          onPress={handleMinimise}
        >
          <Minus size={18} />
        </Button>
        <Tooltip.Content>
          <p>{t('window.minimize')}</p>
        </Tooltip.Content>
      </Tooltip>
      <Tooltip delay={0}>
        <Button
          isIconOnly
          size="sm"
          variant="tertiary"
          aria-label={t('window.maximize_restore')}
          onPress={handleToggleMaximise}
        >
          <Square size={18} />
        </Button>
        <Tooltip.Content>
          <p>{t('window.maximize_restore')}</p>
        </Tooltip.Content>
      </Tooltip>
      <Tooltip delay={0}>
        <Button
          isIconOnly
          size="sm"
          variant="danger-soft"
          aria-label={t('window.close')}
          onPress={handleClose}
        >
          <X size={18} />
        </Button>
        <Tooltip.Content>
          <p>{t('window.close')}</p>
        </Tooltip.Content>
      </Tooltip>
    </div>
  );
});

export default WindowControls;
