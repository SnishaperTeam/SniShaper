import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Button, Chip, ProgressCircle, Tooltip } from '@heroui/react';
import { Megaphone, History, RefreshCw, ExternalLink, X, Info } from '../lib/icons';
import Modal from './Modal';
import { GetNotices, OpenURL } from '../api/bindings';
import { useTranslation } from '../i18n/I18nContext';

const READ_KEY = 'snishaper.notices.read_ids';

const loadReadIds = (): string[] => {
  try {
    const raw = localStorage.getItem(READ_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((item) => typeof item === 'string') : [];
  } catch {
    return [];
  }
};

const saveReadIds = (ids: string[]) => {
  try {
    localStorage.setItem(READ_KEY, JSON.stringify(ids.slice(-400)));
  } catch {
    // storage disabled
  }
};

const levelColor = (level: string): 'info' | 'warning' | 'error' => {
  if (level === 'critical') return 'error';
  if (level === 'important') return 'warning';
  return 'info';
};

const LEVEL_VAR: Record<string, string> = {
  info: 'var(--accent)',
  warning: 'var(--warning)',
  error: 'var(--danger)',
};

const LEVEL_CHIP: Record<string, 'accent' | 'warning' | 'danger'> = {
  info: 'accent',
  warning: 'warning',
  error: 'danger',
};

const isExpired = (notice: any): boolean => {
  if (!notice?.expires_at) return false;
  const ts = Date.parse(String(notice.expires_at));
  return Number.isFinite(ts) && ts <= Date.now();
};

const formatTime = (value: string, locale: string): string => {
  if (!value) return '';
  const ts = Date.parse(value);
  if (!Number.isFinite(ts)) return value;
  const tag = locale === 'zh' ? 'zh-CN' : locale === 'ru' ? 'ru-RU' : 'en-US';
  return new Date(ts).toLocaleString(tag, { hour12: false });
};

const NoticeCenter: React.FC = () => {
  const { t, language } = useTranslation();
  const [payload, setPayload] = useState<any>(null);
  const [loading, setLoading] = useState(false);
  const [showHistory, setShowHistory] = useState(false);
  const [readIds, setReadIds] = useState<string[]>(() => loadReadIds());

  const load = useCallback(async (force: boolean) => {
    setLoading(true);
    try {
      const data = await GetNotices(force);
      setPayload(data || null);
    } catch (err) {
      console.error('[notices] load failed:', err);
      setPayload((prev: any) => prev || { notices: [], error: String(err) });
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load(false);
  }, [load]);

  const notices = useMemo<any[]>(() => (Array.isArray(payload?.notices) ? payload.notices : []), [payload]);

  const pick = useCallback(
    (notice: any, field: 'title' | 'body'): string => {
      const suffix = language === 'zh' ? '' : `_${language}`;
      const localized = suffix ? notice?.[`${field}${suffix}`] : '';
      return localized || notice?.[field] || '';
    },
    [language]
  );

  const unread = useMemo(
    () => notices.filter((notice) => notice?.id && !readIds.includes(notice.id) && !isExpired(notice)),
    [notices, readIds]
  );

  const banner = unread[0] || null;

  const markRead = useCallback(
    (ids: string[]) => {
      if (!ids.length) return;
      setReadIds((prev) => {
        const next = Array.from(new Set([...prev, ...ids]));
        saveReadIds(next);
        return next;
      });
    },
    []
  );

  const openHistory = () => {
    setShowHistory(true);
    markRead(notices.map((notice) => notice?.id).filter(Boolean));
  };

  const openLink = (url: string) => {
    if (!url) return;
    OpenURL(url).catch((err: any) => console.error('[notices] open link failed:', err));
  };

  const activeCount = notices.filter((notice) => !isExpired(notice)).length;

  return (
    <>
      <div className="mb-2 flex flex-col gap-2">
        {banner && (
          <div
            className="relative flex items-start gap-2 overflow-hidden rounded-lg border p-2 pl-3"
            style={{
              borderColor: `color-mix(in oklab, ${LEVEL_VAR[levelColor(banner.level)]} 35%, transparent)`,
              background: `color-mix(in oklab, ${LEVEL_VAR[levelColor(banner.level)]} 8%, transparent)`,
            }}
          >
            <span
              aria-hidden
              className="absolute bottom-0 left-0 top-0 w-[3px]"
              style={{ background: LEVEL_VAR[levelColor(banner.level)] }}
            />
            <span className="mt-0.5 shrink-0" style={{ color: LEVEL_VAR[levelColor(banner.level)] }}>
              <Megaphone size={18} />
            </span>
            <div className="min-w-0 grow">
              <div className="flex flex-wrap items-center gap-1.5">
                <p className="text-sm font-bold tracking-tight">{pick(banner, 'title')}</p>
                {banner.pinned && (
                  <Chip size="sm" variant="secondary" color={LEVEL_CHIP[levelColor(banner.level)]} className="h-[18px] text-[10px]">
                    {t('notices.pinned')}
                  </Chip>
                )}
                {unread.length > 1 && (
                  <span className="text-xs text-muted">
                    {t('notices.more_unread', { count: unread.length - 1 })}
                  </span>
                )}
              </div>
              <p className="mt-1 line-clamp-2 whitespace-pre-wrap text-xs leading-relaxed text-muted">
                {pick(banner, 'body')}
              </p>
              {banner.link && (
                <Button
                  size="sm"
                  variant="tertiary"
                  className="mt-1 min-w-0 px-1 text-[11px] font-bold"
                  onPress={() => openLink(banner.link)}
                >
                  {banner.link_text || t('notices.link_default')}
                  <ExternalLink size={12} />
                </Button>
              )}
            </div>
            <div className="flex shrink-0 items-center gap-1">
              <Tooltip delay={0}>
                <Button
                  size="sm"
                  variant="tertiary"
                  className="whitespace-nowrap text-[11px] font-bold"
                  onPress={openHistory}
                >
                  <History size={14} />
                  {t('notices.view_all')}
                </Button>
                <Tooltip.Content>
                  <p>{t('notices.view_all')}</p>
                </Tooltip.Content>
              </Tooltip>
              <Tooltip delay={0}>
                <Button
                  isIconOnly
                  size="sm"
                  variant="tertiary"
                  aria-label={t('notices.mark_read')}
                  onPress={() => markRead([banner.id])}
                >
                  <X size={14} />
                </Button>
                <Tooltip.Content>
                  <p>{t('notices.mark_read')}</p>
                </Tooltip.Content>
              </Tooltip>
            </div>
          </div>
        )}

        {!banner && notices.length > 0 && (
          <div className="flex justify-end">
            <Button size="sm" variant="tertiary" className="gap-1 text-[11px] text-muted" onPress={openHistory}>
              <Megaphone size={13} />
              {t('notices.history_entry', { count: activeCount })}
            </Button>
          </div>
        )}

        {payload?.stale && (
          <div className="flex items-center gap-1.5 text-warning">
            <Info size={13} />
            <span className="text-xs">{t('notices.stale')}</span>
          </div>
        )}
      </div>

      <Modal
        isOpen={showHistory}
        onClose={() => setShowHistory(false)}
        title={t('notices.title')}
        subtitle={t('notices.subtitle', { count: notices.length })}
        maxWidth="46rem"
        footer={
          <>
            <Button size="sm" variant="tertiary" isDisabled={loading} onPress={() => load(true)}>
              {loading ? <ProgressCircle isIndeterminate aria-label={t('common.loading')} className="size-3" /> : <RefreshCw size={14} />}
              {t('notices.refresh')}
            </Button>
            <Button size="sm" variant="primary" onPress={() => setShowHistory(false)}>
              {t('notices.close')}
            </Button>
          </>
        }
      >
        {notices.length === 0 ? (
          <div className="py-6 text-center text-muted">
            <Megaphone size={28} />
            <p className="mt-3 text-sm">{loading ? t('common.loading') : t('notices.empty')}</p>
          </div>
        ) : (
          <div className="flex flex-col gap-2.5">
            {notices.map((notice) => {
              const expired = isExpired(notice);
              const color = levelColor(notice.level);
              return (
                <div
                  key={notice.id}
                  className="relative rounded-lg border border-separator border-l-[3px] bg-background p-2.5 pl-3"
                  style={{
                    borderLeftColor: expired ? 'var(--separator)' : LEVEL_VAR[color],
                    opacity: expired ? 0.55 : 1,
                  }}
                >
                  <div className="flex flex-wrap items-center gap-1.5">
                    <p className="text-sm font-bold tracking-tight">{pick(notice, 'title')}</p>
                    {notice.pinned && !expired && (
                      <Chip size="sm" variant="secondary" color={LEVEL_CHIP[color]} className="h-[18px] text-[10px]">
                        {t('notices.pinned')}
                      </Chip>
                    )}
                    {expired && (
                      <Chip size="sm" variant="secondary" className="h-[18px] text-[10px]">
                        {t('notices.expired')}
                      </Chip>
                    )}
                    <span className="grow" />
                    <span className="text-xs tabular-nums text-muted">
                      {formatTime(notice.published_at, language)}
                    </span>
                  </div>
                  <p className="mt-1.5 whitespace-pre-wrap text-[0.8125rem] leading-relaxed text-muted">
                    {pick(notice, 'body')}
                  </p>
                  {notice.link && (
                    <Button
                      size="sm"
                      variant="tertiary"
                      className="mt-1 min-w-0 px-1 text-[11px] font-bold"
                      onPress={() => openLink(notice.link)}
                    >
                      {notice.link_text || t('notices.link_default')}
                      <ExternalLink size={12} />
                    </Button>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </Modal>
    </>
  );
};

export default NoticeCenter;
