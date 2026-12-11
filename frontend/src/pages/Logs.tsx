import React, { useState, useEffect, useRef, useMemo, useCallback, useDeferredValue } from 'react';
import {
  FileText, Delete, Pause, Play, Search, ChevronsUp, Antenna, ArrowDown, Download, X, Save
} from '../lib/icons';
import {
  ClearLogs, GetRecentLogs, IsLogCaptureEnabled,
  StartLogCapture, StopLogCapture,
  PreviewDiagnosticsExport, ExportDiagnostics, RevealDiagnosticsExport,
  isAndroid
} from '../api/bindings';
import { useTranslation } from '../i18n/I18nContext';
import { Button, Chip, InputGroup, TextField } from '@heroui/react';
import Modal from '../components/Modal';
import { toast } from '../lib/toast';

const RE_ERROR = /error|failed|panic/i;
const RE_WARN = /warn/i;
const RE_LINE_PARSE = /^(\d{4}\/\d{2}\/\d{2}) (\d{2}:\d{2}:\d{2})(?:\.\d+)?\s+(.*)$/;

type Parsed = { date: string; time: string; msg: string; level: 'error' | 'warn' | 'info' };

const parseLine = (text: string): Parsed => {
  const match = text.match(RE_LINE_PARSE);
  if (!match) return { date: '', time: '--:--:--', msg: text, level: 'info' };
  const msg = match[3];
  const level: Parsed['level'] = RE_ERROR.test(msg) ? 'error' : RE_WARN.test(msg) ? 'warn' : 'info';
  return { date: match[1], time: match[2], msg, level };
};

const LogLine: React.FC<{ line: string }> = React.memo(({ line }) => {
  const { time, msg, level } = parseLine(line);
  const { t } = useTranslation();

  const levelTextClass = level === 'error' ? 'text-danger' : level === 'warn' ? 'text-warning' : 'text-foreground';
  const borderColor = level === 'error' ? 'rgba(239,68,68,0.7)' : level === 'warn' ? 'rgba(245,158,11,0.7)' : 'transparent';
  const bgColor = level === 'error' ? 'rgba(239,68,68,0.03)' : level === 'warn' ? 'rgba(245,158,11,0.03)' : 'transparent';
  const badgeClass =
    level === 'error'
      ? 'bg-danger/20 text-danger'
      : level === 'warn'
        ? 'bg-warning/20 text-warning'
        : 'bg-accent/10 text-accent';

  return (
    <div
      className={`flex gap-2 px-3.5 py-1 text-xs leading-7 transition-colors hover:bg-surface-hover ${levelTextClass}`}
      style={{ borderLeft: `3px solid ${borderColor}`, background: bgColor }}
    >
      <span className="w-[68px] shrink-0 text-right tabular-nums text-muted">{time}</span>
      <span className={`h-[18px] min-w-[38px] shrink-0 rounded-md px-1.5 text-center text-[10px] font-black uppercase leading-[18px] ${badgeClass}`}>
        {level === 'error' ? t('logs.level_error') : level === 'warn' ? t('logs.level_warn') : t('logs.level_info')}
      </span>
      <span className="min-w-0 grow overflow-hidden text-ellipsis whitespace-nowrap hover:whitespace-normal hover:break-all">{msg}</span>
    </div>
  );
});

const Logs: React.FC = () => {
  const { t } = useTranslation();
  const [lines, setLines] = useState<string[]>([]);
  const [captureEnabled, setCaptureEnabled] = useState(false);
  const [isPaused, setIsPaused] = useState(false);
  const [isTogglingCapture, setIsTogglingCapture] = useState(false);
  const [search, setSearch] = useState('');
  const deferredSearch = useDeferredValue(search);
  const [atBottom, setAtBottom] = useState(true);
  const [newSinceAway, setNewSinceAway] = useState(0);
  const scrollRef = useRef<HTMLDivElement>(null);
  const prevRef = useRef<string>('');

  const handleScroll = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    const isAtBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 60;
    setAtBottom(isAtBottom);
  }, []);

  const scrollToBottom = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    el.scrollTop = el.scrollHeight;
    setAtBottom(true);
    setNewSinceAway(0);
  }, []);

  const fetchLogs = useCallback(async () => {
    try {
      const text = await GetRecentLogs(400);
      const key = text || '';
      if (key === prevRef.current) return;
      prevRef.current = key;
      setLines(key ? key.split('\n').filter(Boolean) : []);
      setNewSinceAway(prev => atBottom ? 0 : prev + 1);
    } catch { /* backend busy */ }
  }, [atBottom]);

  useEffect(() => {
    let mounted = true;
    const init = async () => {
      try {
        const enabled = await IsLogCaptureEnabled();
        if (!mounted) return;
        setCaptureEnabled(enabled);
        if (enabled) await fetchLogs();
      } catch { /* backend busy */ }
    };
    void init();
    return () => { mounted = false; };
  }, [fetchLogs]);

  useEffect(() => {
    if (!captureEnabled || isPaused) return;
    void fetchLogs();
    const interval = setInterval(() => void fetchLogs(), 1500);
    return () => clearInterval(interval);
  }, [captureEnabled, isPaused, fetchLogs]);

  useEffect(() => {
    if (!isPaused && atBottom && scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight;
    }
  }, [lines, isPaused, atBottom]);

  const handleToggleCapture = async () => {
    if (isTogglingCapture) return;
    setIsTogglingCapture(true);
    try {
      if (captureEnabled) { await StopLogCapture(); setCaptureEnabled(false); }
      else { await StartLogCapture(); setCaptureEnabled(true); setIsPaused(false); await fetchLogs(); }
    } catch (err: any) { toast.error(t('common.failed'), String(err));
    } finally { setIsTogglingCapture(false); }
  };

  const filteredLines = useMemo(
    () => lines.filter(l => l.toLowerCase().includes(deferredSearch.toLowerCase())),
    [lines, deferredSearch]
  );

  const handleClear = async () => {
    try {
      await ClearLogs();
      setLines([]);
      prevRef.current = '';
    } catch (err: any) { toast.error(t('common.failed'), String(err)); }
  };
  const handleScrollTop = () => { if (scrollRef.current) scrollRef.current.scrollTop = 0; };

  const handleExport = () => {
    const content = filteredLines.join('\n');
    const blob = new Blob([content], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `snishaper-logs-${new Date().toISOString().slice(0, 19).replace(/[T:]/g, '-')}.txt`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
  };

  // ---- Diagnostic export: preview first, then export the sanitized zip ----
  const [diagPreview, setDiagPreview] = useState<any>(null);
  const [isDiagOpen, setIsDiagOpen] = useState(false);
  const [isDiagExporting, setIsDiagExporting] = useState(false);

  const openDiagPreview = async () => {
    // Android has no desktop preview backend; the sanitized zip goes straight
    // to the system share sheet (SAF) instead of the preview dialog.
    if (isAndroid) { await handleDiagExport(); return; }
    try {
      const preview = await PreviewDiagnosticsExport();
      setDiagPreview(preview);
      setIsDiagOpen(true);
    } catch {
      toast.error(t('logs.diag_failed'));
    }
  };

  const formatSize = (n: number): string => {
    if (!Number.isFinite(n) || n <= 0) return '0 B';
    if (n < 1024) return `${n} B`;
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KiB`;
    return `${(n / 1024 / 1024).toFixed(1)} MiB`;
  };

  const redactedFieldLabels: Record<string, string> = {
    api_key: t('logs.diag_redacted_api_key'),
    url_credentials: t('logs.diag_redacted_url_credentials'),
    query_token: t('logs.diag_redacted_query_token'),
    bearer: t('logs.diag_redacted_bearer'),
  };

  const handleDiagExport = async () => {
    if (isDiagExporting) return;
    setIsDiagExporting(true);
    try {
      const path = await ExportDiagnostics();
      setIsDiagOpen(false);
      if (typeof path === 'string' && path) {
        RevealDiagnosticsExport(path);
        toast.success(t('logs.diag_success'), path);
      } else {
        toast.error(t('logs.diag_failed'));
      }
    } catch {
      toast.error(t('logs.diag_failed'));
    }
    setIsDiagExporting(false);
  };

  const renderedContent = useMemo(() => {
    if (!captureEnabled || filteredLines.length === 0) return null;
    let lastDate = '';
    const elements: React.ReactNode[] = [];
    filteredLines.forEach((line, i) => {
      const { date } = parseLine(line);
      if (date && date !== lastDate) {
        lastDate = date;
        elements.push(
          <div key={`d-${date}`} className="sticky top-0 z-10 border-b border-separator bg-surface px-3.5 py-1.5 text-[0.6875rem] font-black uppercase tracking-widest text-muted">
            {date}
          </div>
        );
      }
      elements.push(<LogLine key={`l-${i}`} line={line} />);
    });
    return elements;
  }, [filteredLines, captureEnabled]);

  return (
    <div className="flex min-h-0 grow flex-col overflow-hidden px-4 pt-6 pb-0">
      <div className="mb-6 flex shrink-0 flex-wrap items-end justify-between gap-4">
        <div className="flex items-center gap-2.5">
          <div className="flex rounded-xl border border-accent/10 bg-accent/10 p-1.5 text-accent">
            <FileText size={20} />
          </div>
          <h2 className="text-xl font-bold tracking-tight">{t('logs.title')}</h2>
        </div>
        <div className="flex flex-wrap gap-1.5">
          <Button
            onPress={handleToggleCapture}
            isDisabled={isTogglingCapture}
            variant={captureEnabled ? 'danger' : 'primary'}
            size="sm"
          >
            <Antenna size={14} />
            {captureEnabled ? t('logs.stop_capture') : t('logs.capture')}
          </Button>
          <Button
            onPress={() => setIsPaused(!isPaused)}
            isDisabled={!captureEnabled}
            variant={isPaused ? 'primary' : 'outline'}
            size="sm"
          >
            {isPaused ? <Play size={14} /> : <Pause size={14} />}
            {isPaused ? t('logs.resume') : t('logs.pause')}
          </Button>
          <Button onPress={handleScrollTop} variant="outline" size="sm">
            <ChevronsUp size={14} />
            {t('logs.scroll_top')}
          </Button>
          <Button onPress={handleClear} variant="outline" size="sm" className="hover:bg-danger/10 hover:text-danger">
            <Delete size={14} />
            {t('logs.clear')}
          </Button>
          <Button onPress={handleExport} isDisabled={!captureEnabled || filteredLines.length === 0} variant="outline" size="sm">
            <Download size={14} />
            {t('logs.export')}
          </Button>
          <Button onPress={openDiagPreview} variant="outline" size="sm">
            <Save size={14} />
            {t('logs.diag_button')}
          </Button>
        </div>
      </div>

      <div className="mb-2.5 shrink-0">
        <TextField
          aria-label={t('logs.search_placeholder')}
          value={search}
          onChange={setSearch}
          className="w-full"
        >
          <InputGroup variant="secondary" className="rounded-lg bg-surface">
            <InputGroup.Prefix>
              <Search size={16} aria-hidden className="text-muted" />
            </InputGroup.Prefix>
            <InputGroup.Input placeholder={t('logs.search_placeholder')} className="w-full" />
            {search ? (
              <InputGroup.Suffix>
                <Button
                  isIconOnly
                  size="sm"
                  variant="tertiary"
                  aria-label={t('common.clear')}
                  onPress={() => setSearch('')}
                >
                  <X size={14} />
                </Button>
              </InputGroup.Suffix>
            ) : null}
          </InputGroup>
        </TextField>
      </div>

      <div
        ref={scrollRef}
        onScroll={handleScroll}
        className="relative flex min-h-0 grow flex-col overflow-hidden rounded-t-2xl border border-separator border-b-0 bg-surface"
        style={{ boxShadow: 'inset 0 2px 4px 0 rgba(0,0,0,0.05)' }}
      >
        <div className="grow overflow-y-auto overflow-x-hidden">
          {!captureEnabled ? (
            <div className="flex h-full flex-col items-center justify-center px-8 text-center text-muted opacity-60">
              <Antenna size={42} strokeWidth={1.5} aria-hidden />
              <p className="mt-4 text-xs font-black uppercase tracking-[0.2em]">{t('logs.capture_disabled')}</p>
              <p className="mt-2 block max-w-[448px] text-xs leading-relaxed">{t('logs.capture_hint')}</p>
            </div>
          ) : filteredLines.length === 0 ? (
            <div className="flex flex-col items-center py-12 text-muted opacity-50">
              <FileText size={48} strokeWidth={1} />
              <p className="mt-3 text-sm">{t('logs.no_logs')}</p>
            </div>
          ) : (
            renderedContent
          )}
        </div>
        {captureEnabled && !atBottom && (
          <Button
            onPress={scrollToBottom}
            variant="primary"
            size="sm"
            className="absolute bottom-3 left-1/2 z-20 -translate-x-1/2 rounded-full text-[0.6875rem] font-black uppercase tracking-wider shadow-lg active:translate-x-1/2 active:scale-95"
          >
            <ArrowDown size={14} />
            {newSinceAway > 0 && (
              <span className="rounded-md bg-accent-foreground/20 px-1.5 text-[10px]">+{newSinceAway}</span>
            )}
            {t('logs.latest')}
          </Button>
        )}

        <div className="flex shrink-0 items-center justify-between border-t border-separator bg-surface-hover px-4 py-1.5">
          <div className="flex gap-4 text-[10px] font-black uppercase tracking-widest text-muted">
            <div className="flex items-center gap-1">
              <span
                aria-hidden
                className={`size-1.5 rounded-full ${captureEnabled ? 'animate-pulse bg-success' : 'bg-muted/50'}`}
              />
              {captureEnabled ? t('logs.capture_on') : t('logs.capture_off')}
            </div>
            <div>{t('logs.buffer', { count: lines.length })}</div>
          </div>
          {captureEnabled && isPaused && (
            <span className="animate-bounce rounded-full bg-accent/10 px-2 py-0.5 text-[0.5625rem] font-black text-accent">
              {t('logs.refresh_paused')}
            </span>
          )}
        </div>
      </div>

      <Modal
        isOpen={isDiagOpen}
        onClose={() => setIsDiagOpen(false)}
        title={t('logs.diag_title')}
        subtitle={t('logs.diag_hint')}
        maxWidth="30rem"
        footer={<>
          <Button variant="outline" size="sm" onPress={() => setIsDiagOpen(false)}>{t('common.cancel')}</Button>
          <Button variant="primary" size="sm" isDisabled={isDiagExporting} onPress={handleDiagExport}>
            {isDiagExporting ? t('logs.diag_exporting') : t('logs.diag_export')}
          </Button>
        </>}
      >
        {diagPreview && (
          <div className="flex flex-col gap-4">
            <div>
              <p className="text-xs font-black uppercase tracking-widest text-muted">
                {t('logs.diag_files_title')}
              </p>
              <div className="mt-2 flex flex-col gap-1">
                {(diagPreview.files || []).map((f: any) => (
                  <div key={f.name} className="flex items-baseline gap-2 text-[0.8rem]">
                    <span className="font-bold font-mono">{f.name}</span>
                    <span className="tabular-nums text-muted">{formatSize(f.size || 0)}</span>
                    <span className="ml-auto text-right text-muted">{f.description}</span>
                  </div>
                ))}
              </div>
            </div>
            <div>
              <p className="text-xs font-black uppercase tracking-widest text-muted">
                {t('logs.diag_redacted_title')}
              </p>
              <div className="mt-2 flex flex-wrap gap-1.5">
                {(diagPreview.redacted_fields || []).map((k: string) => (
                  <Chip key={k} size="sm" variant="secondary" className="h-[22px] text-[0.7rem]">
                    {redactedFieldLabels[k] || k}
                  </Chip>
                ))}
              </div>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
};

export default Logs;
