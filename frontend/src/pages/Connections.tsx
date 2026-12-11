import React, { useState, useEffect, useCallback, useDeferredValue } from 'react';
import { Link, Search, Copy } from '../lib/icons';
import { GetActiveConnections } from '../api/bindings';
import { useTranslation } from '../i18n/I18nContext';
import { TextField, Input, Chip, Tooltip, Spinner } from '@heroui/react';

// Wails 绑定按 Go JSON tag 序列化（proxy.ConnInfo），字段为 snake_case。
interface ConnInfo {
  id: number;
  protocol: string;
  host: string;
  dst_addr: string;
  rule: string;
  rule_domain: string;
  mode: string;
  source: string;
  state: string;
  started_at: string;
  bytes_up: number;
  bytes_down: number;
}

const formatBytes = (n: number): string => {
  if (!Number.isFinite(n) || n <= 0) return '0 B';
  const units = ['B', 'KiB', 'MiB', 'GiB'];
  let v = n;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return `${v >= 100 ? v.toFixed(0) : v.toFixed(1)} ${units[i]}`;
};

const formatAge = (startedAt: string, now: number, t: (k: string, params?: Record<string, string | number>) => string): string => {
  const start = Date.parse(startedAt);
  if (Number.isNaN(start)) return '—';
  const secs = Math.max(0, Math.floor((now - start) / 1000));
  if (secs < 60) return t('connections.age_seconds', { s: secs });
  if (secs < 3600) return t('connections.age_minutes', { m: Math.floor(secs / 60) });
  return t('connections.age_hours', { h: Math.floor(secs / 3600) });
};

const Connections: React.FC = () => {
  const { t } = useTranslation();
  const [conns, setConns] = useState<ConnInfo[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [search, setSearch] = useState('');
  const deferredSearch = useDeferredValue(search);
  const [now, setNow] = useState(Date.now());
  const [copiedId, setCopiedId] = useState<number | null>(null);

  const fetchConns = useCallback(async () => {
    try {
      const list = await GetActiveConnections();
      setConns(Array.isArray(list) ? (list as ConnInfo[]) : []);
    } catch {
      setConns([]);
    }
    setNow(Date.now());
    setLoaded(true);
  }, []);

  useEffect(() => {
    void fetchConns();
    const interval = setInterval(() => void fetchConns(), 2000);
    return () => clearInterval(interval);
  }, [fetchConns]);

  const filtered = conns.filter((c) => {
    const q = deferredSearch.trim().toLowerCase();
    if (!q) return true;
    return `${c.host} ${c.dst_addr} ${c.rule} ${c.mode} ${c.protocol}`.toLowerCase().includes(q);
  });

  const copyDetail = (c: ConnInfo) => {
    const text = JSON.stringify(c, null, 2);
    void navigator.clipboard.writeText(text).then(() => {
      setCopiedId(c.id);
      setTimeout(() => setCopiedId((prev) => (prev === c.id ? null : prev)), 1200);
    }).catch(() => {});
  };

  const totalUp = conns.reduce((s, c) => s + (c.bytes_up || 0), 0);
  const totalDown = conns.reduce((s, c) => s + (c.bytes_down || 0), 0);

  return (
    <div className="flex h-full flex-col gap-4 overflow-y-auto p-6">
      <div className="flex flex-wrap items-center gap-3">
        <Link size={22} aria-hidden />
        <h1 className="text-2xl font-bold">{t('connections.title')}</h1>
        <Chip
          size="sm"
          variant="soft"
          color="accent"
        >
          {t('connections.count', { n: conns.length })}
        </Chip>
        {conns.length > 0 && (
          <p className="text-sm tabular-nums text-muted">
            ↑ {formatBytes(totalUp)} · ↓ {formatBytes(totalDown)}
          </p>
        )}
        <div className="grow" />
        <div className="relative w-60">
          <Search size={16} aria-hidden className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
          <TextField
            aria-label={t('connections.search_placeholder')}
            className="w-full"
            value={search}
            onChange={setSearch}
          >
            <Input className="w-full py-1.5 pl-9" placeholder={t('connections.search_placeholder')} />
          </TextField>
        </div>
      </div>

      {!loaded ? (
        <div className="flex justify-center py-16">
          <Spinner size="sm" />
        </div>
      ) : filtered.length === 0 ? (
        <div className="flex flex-col items-center gap-2 py-16 text-muted">
          <p>{conns.length === 0 ? t('connections.empty') : t('connections.no_match')}</p>
        </div>
      ) : (
        <div className="grow overflow-auto">
          <table className="w-full border-collapse text-sm" aria-label={t('connections.title')}>
            <thead>
              <tr className="sticky top-0 border-b border-separator bg-surface text-left text-xs font-bold uppercase tracking-wide text-muted">
                <th className="px-3 py-2">{t('connections.col_host')}</th>
                <th className="px-3 py-2">{t('connections.col_dst')}</th>
                <th className="px-3 py-2">{t('connections.col_rule')}</th>
                <th className="px-3 py-2">{t('connections.col_mode')}</th>
                <th className="px-3 py-2 text-right">{t('connections.col_up')}</th>
                <th className="px-3 py-2 text-right">{t('connections.col_down')}</th>
                <th className="px-3 py-2 text-right">{t('connections.col_age')}</th>
                <th className="px-3 py-2">{t('connections.col_state')}</th>
                <th className="px-3 py-2" aria-label={t('connections.copy_detail')} />
              </tr>
            </thead>
            <tbody>
              {filtered.map((c) => (
                <tr key={c.id} className="border-b border-separator transition-colors duration-150 hover:bg-surface-hover">
                  <td className="max-w-[260px] truncate px-3 py-2" title={c.host || undefined}>
                    {c.host || '—'}
                  </td>
                  <td className="max-w-[200px] truncate px-3 py-2 tabular-nums" title={c.dst_addr || undefined}>
                    {c.dst_addr || '—'}
                  </td>
                  <td className="px-3 py-2">{c.rule || '—'}</td>
                  <td className="px-3 py-2">{c.mode || '—'}</td>
                  <td className="px-3 py-2 text-right tabular-nums">{formatBytes(c.bytes_up)}</td>
                  <td className="px-3 py-2 text-right tabular-nums">{formatBytes(c.bytes_down)}</td>
                  <td className="px-3 py-2 text-right tabular-nums">{formatAge(c.started_at, now, t)}</td>
                  <td className="px-3 py-2">
                    <Chip
                      size="sm"
                      color={c.state === 'active' ? 'success' : 'default'}
                      variant={c.state === 'active' ? 'soft' : 'tertiary'}
                    >
                      {c.state === 'active' ? t('connections.state_active') : (c.state || '—')}
                    </Chip>
                  </td>
                  <td className="px-3 py-2">
                    <Tooltip delay={0}>
                      <span
                        role="button"
                        tabIndex={0}
                        aria-label={t('connections.copy_detail')}
                        onClick={() => copyDetail(c)}
                        onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') copyDetail(c); }}
                        className={`inline-flex cursor-pointer ${copiedId === c.id ? 'text-success' : 'text-muted hover:text-accent'}`}
                      >
                        <Copy size={15} aria-hidden />
                      </span>
                      <Tooltip.Content showArrow>
                        <p>{t('connections.copy_detail')}</p>
                      </Tooltip.Content>
                    </Tooltip>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
};

export default Connections;
