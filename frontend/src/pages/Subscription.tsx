import React, { useCallback, useEffect, useMemo, useRef, useState, useContext } from 'react';
import {
  Button, Input, TextField, Label, Chip, Separator, Spinner,
} from '@heroui/react';
import {
  AddCircle, Delete, RefreshCw, Download, CheckCircle, Search, Share, Lock, Stop, Activity,
} from '../lib/icons';
import {
  GetSubscriptions, AddSubscription, UpdateSubscription, DeleteSubscription,
  ActivateSubscription, SelectSubscriptionNode, TestSubscriptionNodeByID,
} from '../api/bindings';
import ProxyNodeRow, { ProxyNode, ProxyGroup, NodeTestResult } from '../components/ProxyNodeRow';
import { useTranslation } from '../i18n/I18nContext';
import { toast } from '../lib/toast';
import { extractErrorMessage, isTimeoutError, runWithConcurrency } from '../lib/utils';
import { SettingsCtx } from '../App';

interface Subscription {
  id: string;
  name: string;
  url: string;
  builtin: boolean;
  active: boolean;
  updated_at: number;
  upload: number;
  download: number;
  total: number;
  left: number;
  expire_time: number;
  node_count: number;
  rule_count: number;
  groups: ProxyGroup[];
  nodes: ProxyNode[];
  selection: Record<string, string>;
  error: string;
}

// Probe up to 4 nodes at a time: fast enough for large lists without
// saturating the backend or the network stack.
const TEST_CONCURRENCY = 4;

// Results are keyed per subscription AND per node, so switching the viewed
// subscription can never mix one provider's numbers into another's.
const resultKey = (subId: string, nodeName: string) => `${subId}//${nodeName}`;

const formatBytes = (bytes: number): string => {
  if (bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  return `${(bytes / Math.pow(1024, i)).toFixed(i === 0 ? 0 : 2)} ${units[i]}`;
};

const formatDate = (unix: number): string => {
  if (!unix || unix <= 0) return '';
  const d = new Date(unix * 1000);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
};

const Subscription: React.FC = () => {
  const { t } = useTranslation();
  const { updateCache } = useContext(SettingsCtx);
  const [subs, setSubs] = useState<Subscription[]>([]);
  const [loading, setLoading] = useState(true);
  const [busyId, setBusyId] = useState('');

  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [adding, setAdding] = useState(false);
  const [showAdd, setShowAdd] = useState(false);

  // activeId tracks which subscription's node list is being VIEWED; which
  // rules are actually applied is `s.active`, reported by the backend.
  const [activeId, setActiveId] = useState('');
  const [activeGroup, setActiveGroup] = useState('');
  const [search, setSearch] = useState('');

  const [testResults, setTestResults] = useState<Record<string, NodeTestResult>>({});
  const [testingMap, setTestingMap] = useState<Record<string, boolean>>({});
  const [batch, setBatch] = useState<{ running: boolean; done: number; total: number }>({ running: false, done: 0, total: 0 });
  const batchCancelRef = useRef(false);

  const [switchingMode, setSwitchingMode] = useState(false);
  const switchSeqRef = useRef(0);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  const loadData = useCallback(async () => {
    try {
      const list = (await GetSubscriptions()) as Subscription[];
      if (!mountedRef.current) return;
      setSubs(list || []);
      // Keep the viewed subscription in sync with the actually applied one,
      // so a refresh or restart always shows the real configuration.
      setActiveId((prev) => {
        if (prev && (list || []).some((s) => s.id === prev)) return prev;
        return (list || []).find((s) => s.active)?.id || (list || [])[0]?.id || '';
      });
    } catch (err) {
      if (mountedRef.current) toast.error(extractErrorMessage(err));
    } finally {
      if (mountedRef.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const activeSub = useMemo(
    () => subs.find((s) => s.id === activeId) || null,
    [subs, activeId]
  );

  // The subscription whose rules are really applied right now — the single
  // source of truth for the mode switch highlight.
  const appliedSub = useMemo(() => subs.find((s) => s.active) || null, [subs]);
  const appliedIsDefault = !appliedSub || appliedSub.builtin;

  useEffect(() => {
    if (!activeSub) {
      setActiveGroup('');
      return;
    }
    if (activeSub.builtin || activeSub.groups.length === 0) {
      setActiveGroup('');
      return;
    }
    const stillValid = activeSub.groups.some((g) => g.name === activeGroup);
    if (!stillValid) {
      setActiveGroup(activeSub.groups[0].name);
    }
  }, [activeSub, activeGroup]);

  const handleAdd = async () => {
    if (!url.trim()) {
      toast.error(t('subscriptions.url_required'));
      return;
    }
    setAdding(true);
    try {
      await AddSubscription(name.trim(), url.trim());
      toast.success(t('subscriptions.add_success'));
      setName('');
      setUrl('');
      setShowAdd(false);
      await loadData();
    } catch (err) {
      toast.error(extractErrorMessage(err));
    } finally {
      if (mountedRef.current) setAdding(false);
    }
  };

  const handleUpdate = async (id: string) => {
    setBusyId(id);
    try {
      await UpdateSubscription(id);
      toast.success(t('subscriptions.update_success'));
      await loadData();
    } catch (err) {
      toast.error(extractErrorMessage(err));
    } finally {
      if (mountedRef.current) setBusyId('');
    }
  };

  const handleDelete = async (sub: Subscription) => {
    if (!confirm(t('subscriptions.delete_confirm', { name: sub.name }))) return;
    setBusyId(sub.id);
    try {
      await DeleteSubscription(sub.id);
      toast.success(t('common.success'));
      if (activeId === sub.id) setActiveId('');
      setTestResults((prev) => {
        const next: Record<string, NodeTestResult> = {};
        for (const [key, value] of Object.entries(prev)) {
          if (!key.startsWith(`${sub.id}//`)) next[key] = value;
        }
        return next;
      });
      await loadData();
    } catch (err) {
      toast.error(extractErrorMessage(err));
    } finally {
      if (mountedRef.current) setBusyId('');
    }
  };

  // Activate a subscription (or the built-in default rules) on the backend.
  // The seq guard makes the LAST user choice win: a slow older request can
  // never overwrite a newer switch. On failure the list is re-fetched so the
  // UI rolls back to whatever the backend really applied.
  const activateSubscription = async (target: Subscription) => {
    if (switchingMode || target.active) return;
    const seq = ++switchSeqRef.current;
    setSwitchingMode(true);
    try {
      await ActivateSubscription(target.id);
      if (seq !== switchSeqRef.current || !mountedRef.current) return;
      toast.success(
        target.builtin
          ? t('subscriptions.switch_default_success')
          : t('subscriptions.switch_sub_success', { name: target.name })
      );
      setActiveId(target.id);
      await loadData();
      if (seq !== switchSeqRef.current || !mountedRef.current) return;
      updateCache({ rulesVersion: Date.now() });
    } catch (err) {
      if (seq !== switchSeqRef.current || !mountedRef.current) return;
      toast.error(t('subscriptions.switch_failed'), extractErrorMessage(err));
      await loadData();
    } finally {
      if (seq === switchSeqRef.current && mountedRef.current) setSwitchingMode(false);
    }
  };

  const handleSelectNode = async (nodeName: string) => {
    if (!activeSub || !activeGroup) return;
    try {
      await SelectSubscriptionNode(activeSub.id, activeGroup, nodeName);
      if (!mountedRef.current) return;
      setSubs((prev) =>
        prev.map((s) =>
          s.id === activeSub.id
            ? { ...s, selection: { ...s.selection, [activeGroup]: nodeName } }
            : s
        )
      );
      toast.success(t('subscriptions.node_selected', { name: nodeName }));
    } catch (err) {
      toast.error(extractErrorMessage(err));
    }
  };

  // Probe one node the Clash Verge way: the test request leaves through the
  // node itself, so the number is real usable latency. Results merge into the
  // per-node map; a failure records a timeout/error status instead of wiping
  // the entry, and other nodes' results are never touched. toasts are
  // suppressed during batch runs.
  const runNodeTest = async (subId: string, node: ProxyNode, silent: boolean) => {
    const key = resultKey(subId, node.name);
    setTestingMap((prev) => ({ ...prev, [key]: true }));
    try {
      const ms = await TestSubscriptionNodeByID(subId, node.name);
      if (!mountedRef.current) return;
      setTestResults((prev) => ({
        ...prev,
        [key]: { latency: ms, status: 'success', timestamp: Date.now() },
      }));
    } catch (err) {
      if (!mountedRef.current) return;
      const msg = extractErrorMessage(err);
      setTestResults((prev) => ({
        ...prev,
        [key]: {
          latency: null,
          status: isTimeoutError(msg) ? 'timeout' : 'error',
          timestamp: Date.now(),
          error: msg,
        },
      }));
      if (!silent) toast.error(t('subscriptions.node_test_failed', { name: node.name }), msg);
    } finally {
      if (mountedRef.current) setTestingMap((prev) => ({ ...prev, [key]: false }));
    }
  };

  const handleTest = (node: ProxyNode) => {
    if (!activeSub) return;
    void runNodeTest(activeSub.id, node, false);
  };

  const cancelBatch = () => { batchCancelRef.current = true; };

  // Test every node in the current group, or all nodes of the subscription.
  // Concurrency is capped and each result lands independently in the map;
  // progress updates as individual nodes finish.
  const handleTestAll = async (scope: 'group' | 'all') => {
    if (!activeSub || batch.running) return;
    const group = activeSub.groups.find((g) => g.name === activeGroup);
    let pool: ProxyNode[];
    if (scope === 'group' && group && !activeSub.builtin) {
      const byName = new Map(activeSub.nodes.map((n) => [n.name, n]));
      pool = group.members
        .map((m) => byName.get(m))
        .filter((n): n is ProxyNode => Boolean(n));
    } else {
      pool = [...activeSub.nodes];
    }
    if (pool.length === 0) return;

    const subId = activeSub.id;
    batchCancelRef.current = false;
    setBatch({ running: true, done: 0, total: pool.length });
    let done = 0;
    await runWithConcurrency(
      pool.map((node) => async () => {
        await runNodeTest(subId, node, true);
        done += 1;
        if (mountedRef.current) setBatch((prev) => ({ ...prev, done }));
      }),
      TEST_CONCURRENCY,
      () => batchCancelRef.current,
    );
    if (mountedRef.current) setBatch({ running: false, done: 0, total: 0 });
  };

  const visibleNodes = useMemo(() => {
    if (!activeSub || activeSub.nodes.length === 0) return [];
    const group = activeSub.groups.find((g) => g.name === activeGroup);
    const members = group ? group.members : [];
    const byName = new Map(activeSub.nodes.map((n) => [n.name, n]));
    const ordered = members
      .map((m) => byName.get(m))
      .filter((n): n is ProxyNode => Boolean(n));
    const rest = activeSub.nodes.filter((n) => !members.includes(n.name));
    const all = group ? [...ordered, ...rest] : activeSub.nodes;

    const q = search.trim().toLowerCase();
    if (!q) return all;
    return all.filter(
      (n) => n.name.toLowerCase().includes(q) || n.server.toLowerCase().includes(q)
    );
  }, [activeSub, activeGroup, search]);

  const availableSubs = useMemo(() => subs.filter((s) => !s.builtin), [subs]);

  const renderResultBadge = (subId: string, node: ProxyNode) => {
    const key = resultKey(subId, node.name);
    return (
      <ProxyNodeRow
        key={node.name}
        node={node}
        selected={activeSub?.selection[activeGroup] === node.name}
        result={testResults[key]}
        testing={Boolean(testingMap[key])}
        onSelect={() => handleSelectNode(node.name)}
        onTest={() => handleTest(node)}
      />
    );
  };

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-hidden">
      <div className="mb-8 flex shrink-0 flex-wrap items-end justify-between gap-4 pt-8">
        <div className="flex items-center gap-3">
          <div className="flex rounded-xl border border-accent/10 bg-accent/10 p-2.5 text-accent">
            <Share size={20} />
          </div>
          <p className="text-2xl font-bold tracking-tight">{t('subscriptions.title')}</p>
        </div>
        <Button onPress={() => setShowAdd((v) => !v)} variant="outline" size="sm">
          <AddCircle size={14} />
          {t('subscriptions.add')}
        </Button>
      </div>

      <div className="flex min-h-0 grow flex-col gap-8 overflow-y-auto overflow-x-hidden pb-12">
        {showAdd && (
          <div className="flex flex-col gap-4 rounded-2xl border border-separator bg-surface p-5 shadow-sm">
            <p className="text-[11px] text-muted">{t('subscriptions.add_hint')}</p>
            <div className="flex flex-wrap gap-3">
              <TextField
                className="min-w-[14rem] grow"
                value={name}
                onChange={setName}
              >
                <Label>{t('subscriptions.name')}</Label>
                <Input placeholder={t('subscriptions.name_placeholder')} />
              </TextField>
              <TextField
                className="min-w-[22rem] grow-[2]"
                value={url}
                onChange={setUrl}
              >
                <Label>{t('subscriptions.url')}</Label>
                <Input placeholder="https://" data-tut="sub-input" />
              </TextField>
              <Button onPress={handleAdd} isDisabled={adding} variant="primary" size="sm" className="shrink-0 self-end">
                {adding ? <Spinner size="sm" /> : <Download size={14} />}
                {adding ? t('subscriptions.importing') : t('subscriptions.import')}
              </Button>
            </div>
          </div>
        )}

        <div className="flex flex-col gap-4">
          <div className="flex items-center gap-2 px-1 text-muted">
            <Share size={18} aria-hidden />
            <p className="text-sm font-bold uppercase tracking-[0.05em]">
              {t('subscriptions.my_subscriptions')}
            </p>
          </div>

          {/* Rule mode switch: highlight follows the backend-applied entry,
              not the card being viewed, so UI and real config can't drift. */}
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-separator bg-surface p-3 shadow-sm">
            <div className="inline-flex items-center gap-1 rounded-2xl border border-separator p-1" role="tablist" aria-label={t('subscriptions.mode_aria')}>
              <span role="tab" aria-selected={appliedIsDefault}>
                <Button
                  size="sm"
                  variant="ghost"
                  isDisabled={switchingMode}
                  onPress={() => {
                    const builtin = subs.find((s) => s.builtin);
                    if (builtin) void activateSubscription(builtin);
                  }}
                  className={`rounded-xl px-4 py-1 text-[11px] font-bold ${
                    appliedIsDefault ? 'bg-accent/10 text-accent' : 'text-muted hover:bg-surface-hover'
                  }`}
                >
                  {switchingMode && appliedIsDefault ? <Spinner size="sm" /> : null}
                  {t('subscriptions.mode_default')}
                </Button>
              </span>
              <span role="tab" aria-selected={!appliedIsDefault}>
                <Button
                  size="sm"
                  variant="ghost"
                  isDisabled={switchingMode || availableSubs.length === 0}
                  onPress={() => {
                    const target = availableSubs.find((s) => s.active) || availableSubs[0];
                    if (target) void activateSubscription(target);
                  }}
                  className={`rounded-xl px-4 py-1 text-[11px] font-bold ${
                    !appliedIsDefault ? 'bg-accent/10 text-accent' : 'text-muted hover:bg-surface-hover'
                  }`}
                >
                  {switchingMode && !appliedIsDefault ? <Spinner size="sm" /> : null}
                  {t('subscriptions.mode_subscription')}
                </Button>
              </span>
            </div>
            <p className="flex items-center gap-1.5 text-[11px] font-bold text-muted">
              {switchingMode ? (
                <>
                  <Activity size={13} aria-hidden />
                  {t('subscriptions.mode_switching')}
                </>
              ) : appliedIsDefault ? (
                t('subscriptions.rules_source_default')
              ) : (
                t('subscriptions.rules_source_sub', { name: appliedSub?.name || '' })
              )}
            </p>
          </div>

          {loading ? (
            <div className="flex justify-center py-16">
              <Spinner size="sm" />
            </div>
          ) : subs.length === 0 ? (
            <div className="flex flex-col items-center rounded-2xl border border-dashed border-separator bg-surface py-20 text-muted opacity-70">
              <Lock size={30} strokeWidth={1.5} />
              <p className="mt-3 text-sm">{t('subscriptions.no_subscriptions')}</p>
            </div>
          ) : (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
              {subs.map((s) => {
                const sUsed = s.upload + s.download;
                const sPct = s.total > 0 ? Math.min(100, Math.round((sUsed / s.total) * 100)) : 0;
                return (
                  <div
                    key={s.id}
                    onClick={() => setActiveId(s.id)}
                    className={`cursor-pointer rounded-2xl border bg-surface p-5 shadow-sm transition-all duration-200 hover:shadow-md ${
                      s.active ? 'border-accent' : 'border-separator hover:border-accent'
                    }`}
                  >
                    <div className="flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <p className="truncate text-sm font-bold">
                            {s.name}
                          </p>
                          {s.active && <CheckCircle size={14} aria-hidden className="shrink-0 text-accent" />}
                        </div>
                        <p className="mt-0.5 block text-[10px] font-bold text-muted">
                          {s.builtin
                            ? t('subscriptions.builtin_badge')
                            : t('subscriptions.node_count', { count: s.node_count })}
                        </p>
                      </div>
                      <div className="flex shrink-0 items-center gap-1">
                        {!s.builtin && (
                          <>
                            <span onClick={(e) => e.stopPropagation()}>
                              <Button
                                isIconOnly
                                size="sm"
                                variant="ghost"
                                aria-label={t('subscriptions.update_aria', { name: s.name })}
                                isDisabled={busyId === s.id}
                                onPress={() => handleUpdate(s.id)}
                                className="text-muted hover:text-accent"
                              >
                                <RefreshCw size={15} />
                              </Button>
                            </span>
                            <span onClick={(e) => e.stopPropagation()}>
                              <Button
                                isIconOnly
                                size="sm"
                                variant="ghost"
                                aria-label={t('subscriptions.delete_aria', { name: s.name })}
                                isDisabled={busyId === s.id}
                                onPress={() => handleDelete(s)}
                                className="text-muted hover:text-danger"
                              >
                                <Delete size={15} />
                              </Button>
                            </span>
                          </>
                        )}
                      </div>
                    </div>

                    {s.error && (
                      <p className="mt-2 block text-[10px] font-bold text-danger">
                        {s.error}
                      </p>
                    )}

                    {s.total > 0 && (
                      <div className="mt-4">
                        <div className="mb-1.5 flex justify-between">
                          <p className="text-[10px] font-bold text-muted">
                            {t('subscriptions.remaining')}
                          </p>
                          <p className="text-[10px] font-bold">
                            {formatBytes(s.left < 0 ? 0 : s.left)} / {formatBytes(s.total)}
                          </p>
                        </div>
                        <div className="h-[5px] overflow-hidden rounded-full bg-surface-hover">
                          <div
                            className={`h-full rounded-full transition-all duration-300 ${
                              sPct > 90 ? 'bg-danger' : sPct > 70 ? 'bg-warning' : 'bg-accent'
                            }`}
                            style={{ width: `${sPct}%` }}
                          />
                        </div>
                        <p className="mt-1.5 block text-[10px] font-bold text-muted">
                          {t('subscriptions.used', { used: formatBytes(sUsed) })}
                        </p>
                      </div>
                    )}

                    {s.expire_time > 0 && (
                      <div className="mt-3">
                        <Chip size="sm" variant="tertiary">
                          {t('subscriptions.expires', { date: formatDate(s.expire_time) })}
                        </Chip>
                      </div>
                    )}

                    {!s.active && (
                      <span onClick={(e) => e.stopPropagation()} className="mt-4 block">
                        <Button
                          fullWidth
                          size="sm"
                          variant="outline"
                          isDisabled={switchingMode || busyId === s.id || (!s.builtin && s.node_count === 0)}
                          onPress={() => void activateSubscription(s)}
                          className="text-[11px] font-bold"
                        >
                          {switchingMode
                            ? t('subscriptions.mode_switching')
                            : s.builtin
                              ? t('subscriptions.activate_default')
                              : t('subscriptions.activate')}
                        </Button>
                      </span>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>

        {activeSub && !activeSub.builtin && (
          <div className="flex flex-col gap-4">
            <Separator />
            <div className="flex flex-wrap items-center justify-between gap-2 px-1">
              <div className="flex items-center gap-2 text-muted">
                <Share size={18} aria-hidden />
                <p className="text-sm font-bold uppercase tracking-[0.05em]">
                  {t('subscriptions.node_selection')}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                {batch.running && (
                  <>
                    <p className="flex items-center gap-1.5 text-[11px] font-bold text-accent">
                      <Spinner size="sm" />
                      {t('subscriptions.test_progress', { done: batch.done, total: batch.total })}
                    </p>
                    <Button
                      size="sm"
                      variant="danger-soft"
                      className="min-w-0 text-[11px] font-bold"
                      onPress={cancelBatch}
                    >
                      <Stop size={13} />
                      {t('subscriptions.stop_test')}
                    </Button>
                  </>
                )}
                <Button
                  size="sm"
                  variant="outline"
                  isDisabled={batch.running || visibleNodes.length === 0}
                  onPress={() => void handleTestAll('group')}
                  className="text-[11px] font-bold"
                >
                  {t('subscriptions.test_group')}
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  isDisabled={batch.running || activeSub.nodes.length === 0}
                  onPress={() => void handleTestAll('all')}
                  className="text-[11px] font-bold"
                >
                  {t('subscriptions.test_all')}
                </Button>
                <div className="relative w-56">
                  <Search size={16} aria-hidden className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
                  <TextField
                    aria-label={t('subscriptions.search_placeholder')}
                    className="w-full"
                    value={search}
                    onChange={setSearch}
                  >
                    <Input className="w-full py-1.5 pl-9" placeholder={t('subscriptions.search_placeholder')} />
                  </TextField>
                </div>
              </div>
            </div>

            {activeSub.groups.length > 1 && (
              <div className="flex flex-wrap gap-2">
                {activeSub.groups.map((g) => (
                  <Button
                    key={g.name}
                    size="sm"
                    variant={g.name === activeGroup ? 'primary' : 'outline'}
                    onPress={() => setActiveGroup(g.name)}
                    className="text-[11px] font-bold"
                  >
                    {g.name}
                  </Button>
                ))}
              </div>
            )}

            {activeSub.groups.length > 0 && (
              <div className="px-1">
                <p className="text-[11px] font-bold text-muted">
                  {t('subscriptions.current_selection', { name: activeSub.selection[activeGroup] || t('subscriptions.not_selected') })}
                </p>
              </div>
            )}

            {visibleNodes.length === 0 ? (
              <div className="flex flex-col items-center rounded-2xl border border-dashed border-separator bg-surface py-16 text-muted opacity-70">
                <Share size={28} strokeWidth={1.5} />
                <p className="mt-3 text-sm">{t('subscriptions.no_nodes')}</p>
              </div>
            ) : (
              <div>
                {visibleNodes.map((n) => renderResultBadge(activeSub.id, n))}
              </div>
            )}
          </div>
        )}

        {activeSub && activeSub.builtin && appliedIsDefault && (
          <div className="flex items-center gap-3 rounded-2xl border border-separator bg-surface p-5">
            <CheckCircle size={18} aria-hidden className="shrink-0 text-success" />
            <div>
              <p className="text-sm font-bold">{t('subscriptions.default_rules_active')}</p>
              <p className="text-[11px] text-muted">
                {t('subscriptions.default_rules_desc')}
              </p>
            </div>
          </div>
        )}
      </div>

    </div>
  );
};

export default Subscription;
