import React, { useState, useEffect } from 'react';
import {
  Plus, Search, Filter, Edit, ExternalLink, Delete, Activity, Bolt, RefreshCcw, X, History, Monitor, Shield
} from '../lib/icons';
import {
  GetSiteGroups, DeleteSiteGroup, SaveFile, EventsOn, UpdateRules, GetSubscriptions,
  GetRulesLayerInfo, RevertSiteGroupToUpstream, GetUpstreamSiteGroup, ExplainMatch, OpenURL,
  UpdateSiteGroup
} from '../api/bindings';
import {
  Button, Input, TextField, Label, Chip, Separator, Switch,
} from '@heroui/react';
import Modal from '../components/Modal';

// 差异表格的值格式化：数组拼接、布尔转字符串、空值占位（issue #238）。
const formatDiffValue = (value: any): string => {
  if (value === null || value === undefined) return '—';
  if (Array.isArray(value)) return value.length > 0 ? value.join(', ') : '—';
  if (typeof value === 'boolean') return value ? 'true' : 'false';
  return String(value);
};
import RuleForm from '../components/RuleForm';
import { toast } from '../lib/toast';
import { useTranslation } from '../i18n/I18nContext';

const FILTER_MODES = ['ALL', 'MITM', 'TLS-RF', 'QUIC', 'TRANSPARENT', 'MIGRATION'] as const;
type FilterMode = typeof FILTER_MODES[number];

const SOURCE_FILTERS = ['all', 'default', 'override', 'user'] as const;
type SourceFilter = typeof SOURCE_FILTERS[number];

const normalizeMode = (value: unknown) => String(value || '').trim().toLowerCase();

const getEffectiveMode = (group: any) => {
  const mode = normalizeMode(group?.mode);
  if (mode === 'quic') return 'QUIC';
  if (mode === 'tls-rf') return 'TLS-RF';
  if (mode === 'mitm') return 'MITM';
  if (mode === 'transparent') return 'TRANSPARENT';
  if (mode === 'migration') return 'MIGRATION';
  return mode ? mode.toUpperCase() : 'DIRECT';
};

// Generic Tabs component
interface FilterTabsProps<T extends string> {
  options: readonly T[];
  value: T;
  onChange: (value: T) => void;
  getLabel: (option: T) => string;
  ariaLabel: string;
  isTab?: boolean;
}

const FilterTabs = <T extends string>({
  options,
  value,
  onChange,
  getLabel,
  ariaLabel,
  isTab = false,
}: FilterTabsProps<T>) => {
  return (
    <div
      className="inline-flex w-fit min-w-0 flex-wrap items-center gap-1.5 rounded-2xl border border-separator p-1"
      role={isTab ? 'tablist' : 'group'}
      aria-label={ariaLabel}
    >
      {options.map((opt) => {
        const active = value === opt;
        return (
          <span
            key={opt}
            role={isTab ? 'tab' : undefined}
            aria-selected={isTab ? active : undefined}
            aria-pressed={!isTab ? active : undefined}
          >
            <Button
              onPress={() => onChange(opt)}
              size="sm"
              variant="ghost"
              className={`min-w-0 rounded-xl px-4 py-1 text-[10px] font-black uppercase tracking-[0.05em] ${
                active ? 'bg-accent/10 text-accent' : 'text-muted hover:bg-surface-hover'
              }`}
            >
              {getLabel(opt)}
            </Button>
          </span>
        );
      })}
    </div>
  );
};

const RuleItem: React.FC<{ group: any; layer?: string; onEdit: (group: any) => void; onDelete: (id: string) => void; onRevert: (group: any) => void; onToggle: (group: any, enabled: boolean) => void }> = ({ group, layer, onEdit, onDelete, onRevert, onToggle }) => {
  const { t } = useTranslation();

  // 单击复制、双击用默认浏览器打开；250ms 定时器区分两种点击。
  const domainClickTimer = React.useRef<number | null>(null);
  useEffect(() => () => {
    if (domainClickTimer.current !== null) window.clearTimeout(domainClickTimer.current);
  }, []);

  const handleDomainClick = (domain: string) => {
    if (domainClickTimer.current !== null) {
      window.clearTimeout(domainClickTimer.current);
      domainClickTimer.current = null;
      return;
    }
    domainClickTimer.current = window.setTimeout(() => {
      domainClickTimer.current = null;
      navigator.clipboard?.writeText(domain).then(
        () => toast.success(t('rules.domain_copied', { domain })),
        () => toast.error(t('rules.copy_failed'))
      );
    }, 250);
  };

  const handleDomainDoubleClick = (domain: string) => {
    if (domainClickTimer.current !== null) {
      window.clearTimeout(domainClickTimer.current);
      domainClickTimer.current = null;
    }
    OpenURL(`https://${domain}`).catch(() => { });
  };

  const layerBadge = (label: string, tone: 'warning' | 'accent') => (
    <span
      title={label}
      className={`shrink-0 rounded-md px-1.5 py-0.5 text-[9px] font-extrabold uppercase tracking-[0.05em] ${
        tone === 'warning' ? 'bg-warning/10 text-warning' : 'bg-accent/10 text-accent'
      }`}
    >
      {label}
    </span>
  );

  const getModeDisplay = (mode: string) => {
    switch (mode) {
      case 'TRANSPARENT': return t('rules.display.transparent');
      case 'DIRECT': return t('rules.display.direct');
      case 'TLS-RF': return t('rules.display.fragment');
      case 'MIGRATION': return t('rules.display.migration');
      default: return mode;
    }
  };

  const modeTextClasses: Record<string, string> = {
    'mitm': 'text-warning',
    'transparent': 'text-danger',
    'quic': 'text-success',
    'tls-rf': 'text-accent',
    'migration': 'text-accent'
  };

  const getEffectiveUpstream = (group: any) => {
    const upstream = String(group.upstream || '').trim();
    if (upstream && upstream.toUpperCase() !== 'DIRECT') return upstream;
    const pool = String(group.ip_pool || '').trim();
    if (pool) return t('rules.display.ip_pool_name', { name: pool });
    if (group.use_cf_pool) return t('rules.display.cf_ip_pool');
    return t('rules.display.doh_dynamic');
  };

  const effectiveMode = getEffectiveMode(group);
  const modeKey = normalizeMode(group?.mode) || normalizeMode(effectiveMode);

  return (
    <div className="flex min-w-0 items-center gap-4 border-b border-separator bg-surface px-6 py-3 transition-colors duration-200 hover:bg-surface-hover">
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-6">
        <div className="w-full min-w-0 shrink-0 md:w-1/3">
          <div className="flex max-w-full items-center gap-1.5">
            <p className="truncate py-0.5 text-sm font-bold">{group.name || t('common.unknown')}</p>
            {layer === 'override' && layerBadge(t('rules.override_badge'), 'warning')}
            {layer === 'user' && layerBadge(t('rules.custom_badge'), 'accent')}
          </div>
          <p className="block max-w-full truncate py-0.5 text-[10px] font-medium uppercase tracking-[0.05em] text-muted">{group.website || t('rules.display.default_group')}</p>
        </div>
        <div className="hidden min-w-0 flex-1 items-center gap-2 overflow-hidden md:flex">
          {(group.domains || []).slice(0, 4).map((d: string, i: number) => (
            <span key={i} title={t('rules.domain_click_hint')} onClick={() => handleDomainClick(d)} onDoubleClick={() => handleDomainDoubleClick(d)} className="cursor-pointer select-none whitespace-nowrap rounded-md border border-separator bg-surface-hover px-2 py-0.5 text-[9px] text-muted hover:border-accent hover:text-accent">{d}</span>
          ))}
          {(group.domains || []).length > 4 && (
            <span className="px-1 text-[10px] font-bold text-muted opacity-50">+{(group.domains || []).length - 4}</span>
          )}
          {group.process && (
            <span title={group.process} className="inline-flex items-center gap-1 whitespace-nowrap rounded-md border border-separator bg-surface-hover px-2 py-0.5 text-[9px] text-muted">
              <Monitor size={9} aria-hidden />{group.process}
            </span>
          )}
        </div>
      </div>
      <div className="mr-2 flex w-32 shrink-0 flex-col items-end border-r border-separator px-3">
        <p className={`py-0.5 text-[10px] font-black uppercase tracking-[0.1em] ${modeTextClasses[modeKey] || 'text-muted'}`}>
          {getModeDisplay(effectiveMode)}
        </p>
        <div className="mt-0.5 flex w-full min-w-0 items-center gap-1.5 text-muted">
          <span className="inline-flex shrink-0 text-success">
            <Activity size={10} aria-hidden />
          </span>
          <p className="max-w-full truncate py-0.5 text-[10px] font-bold uppercase">{getEffectiveUpstream(group)}</p>
        </div>
      </div>
      <Switch
        aria-label={t('rules.toggle_rule_aria')}
        isSelected={group.enabled !== false}
        onChange={(isSelected) => onToggle(group, isSelected)}
        className="mr-1 shrink-0"
      >
        <Switch.Content>
          <Switch.Control>
            <Switch.Thumb />
          </Switch.Control>
        </Switch.Content>
      </Switch>
      <div className="flex shrink-0 gap-1.5">
        {layer === 'override' && (
          <Button isIconOnly variant="ghost" size="sm" aria-label={t('rules.revert_aria')} onPress={() => onRevert(group)} className="text-muted hover:text-warning">
            <History size={15} />
          </Button>
        )}
        <Button isIconOnly variant="ghost" size="sm" aria-label={t('rules.edit_rule_aria')} onPress={() => onEdit(group)} className="text-muted hover:text-accent">
          <Edit size={15} />
        </Button>
        <Button isIconOnly variant="ghost" size="sm" aria-label={t('rules.delete_rule_aria')} onPress={() => onDelete(group.id)} className="text-danger">
          <Delete size={15} />
        </Button>
      </div>
    </div>
  );
};

const Rules: React.FC = () => {
  const { t } = useTranslation();
  const [groups, setGroups] = useState<any[]>([]);
  const [layerInfo, setLayerInfo] = useState<any>({});
  const [search, setSearch] = useState('');
  const [filterMode, setFilterMode] = useState<FilterMode>('ALL'); // Explicit generic type
  const [sourceFilter, setSourceFilter] = useState<SourceFilter>('all');
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [editingGroup, setEditingGroup] = useState<any>(null);
  const [pendingDeleteGroup, setPendingDeleteGroup] = useState<any>(null);
  const [pendingRevertGroup, setPendingRevertGroup] = useState<any>(null);
  const [revertDiff, setRevertDiff] = useState<any[]>([]);
  const [updatingRules, setUpdatingRules] = useState(false);
  const [activeSubName, setActiveSubName] = useState('');
  const [isExplainOpen, setIsExplainOpen] = useState(false);
  const [explainHost, setExplainHost] = useState('');
  const [explainProcess, setExplainProcess] = useState('');
  const [explainResult, setExplainResult] = useState<any>(null);
  const [explainLoading, setExplainLoading] = useState(false);

  const loadData = async () => {
    try {
      const [groups, info] = await Promise.all([GetSiteGroups(), GetRulesLayerInfo()]);
      setGroups(groups || []);
      setLayerInfo(info || {});
      const subs = (await GetSubscriptions()) as any[];
      const active = (subs || []).find((s) => s.active && !s.builtin);
      setActiveSubName(active ? String(active.name || '') : '');
    } catch (e) { console.error("Failed to load site groups:", e); }
  };

  useEffect(() => { loadData(); }, []);

  useEffect(() => {
    const unlisten = EventsOn('app:rules_changed', () => { loadData(); });
    return () => { if (unlisten) unlisten(); };
  }, []);

  const handleAdd = () => { setEditingGroup(null); setIsModalOpen(true); };

  // 模拟查询：与真实连接同一匹配管线，但只是预测，不产生路由事件。
  const handleExplain = async () => {
    const host = explainHost.trim();
    if (!host || explainLoading) return;
    setExplainLoading(true);
    try {
      const result = await ExplainMatch(host, explainProcess.trim());
      setExplainResult(result || null);
    } catch {
      setExplainResult(null);
    }
    setExplainLoading(false);
  };
  const openExplain = () => {
    setExplainResult(null);
    setIsExplainOpen(true);
  };
  const handleEdit = (group: any) => { setEditingGroup(group); setIsModalOpen(true); };
  const handleDelete = async (id: string) => {
    const target = groups.find((group) => group.id === id);
    setPendingDeleteGroup(target || { id });
  };
  // 恢复默认前先取上游（默认）版本，计算逐字段差异供对话框展示（issue #238）。
  const handleRevert = async (group: any) => {
    setPendingRevertGroup(group);
    setRevertDiff([]);
    try {
      const upstream = await GetUpstreamSiteGroup(group.id);
      if (!upstream) return;
      const keys = Array.from(new Set([...Object.keys(group || {}), ...Object.keys(upstream)]));
      const rows: any[] = [];
      for (const key of keys) {
        const currentVal = JSON.stringify((group as any)[key] ?? null);
        const upstreamVal = JSON.stringify((upstream as any)[key] ?? null);
        if (currentVal !== upstreamVal) {
          rows.push({
            field: key,
            current: (group as any)[key] ?? null,
            upstream: (upstream as any)[key] ?? null
          });
        }
      }
      setRevertDiff(rows);
    } catch { /* 差异展示是装饰性的，失败不阻塞恢复操作 */ }
  };
  // 导出/分享只导出当前界面显示的分组（搜索 + 模式 + 来源过滤之后），
  // 结构与后端 ExportConfig 一致（issue #224）。
  const handleExport = async () => {
    try {
      const toRule = (g: any) => ({
        name: g.name || '',
        website: g.website || '',
        mode: g.mode || '',
        enabled: g.enabled !== false,
        domains: g.domains || [],
        upstream: g.upstream || '',
        upstreams: g.upstreams || [],
        dns_mode: g.dns_mode || '',
        sni_fake: g.sni_fake || '',
        connect_policy: g.connect_policy || '',
        sni_policy: g.sni_policy || '',
        ech_enabled: !!g.ech_enabled,
        ech_profile_id: g.ech_profile_id || '',
        ech_domain: g.ech_domain || '',
        use_cf_pool: !!g.use_cf_pool,
        ip_pool: g.ip_pool || '',
        cert_verify: g.cert_verify || {},
        nat64_enabled: !!g.nat64_enabled,
        nat64_profile_id: g.nat64_profile_id || '',
      });
      const mitm: any[] = [];
      const trans: any[] = [];
      filteredGroups.forEach((g) => {
        (normalizeMode(g.mode) === 'mitm' ? mitm : trans).push(toRule(g));
      });
      const cfg: Record<string, unknown> = {
        exported: new Date().toISOString().slice(0, 19).replace('T', ' '),
      };
      if (mitm.length > 0) cfg.mitm = { version: '1.0', type: 'mitm', rules: mitm };
      if (trans.length > 0) cfg.transparent = { version: '1.0', type: 'transparent', rules: trans };
      const path = await SaveFile(`snishaper-config-${new Date().toISOString().slice(0, 10).replace(/-/g, '')}.json`, JSON.stringify(cfg, null, 2));
      if (path) toast.success(t('rules.export_success'));
    } catch (err: any) {
      toast.error(t('rules.export_failed'), String(err?.message || err || ''));
    }
  };

  // 规则开关：核心在匹配与 buildRules 时都会跳过 enabled=false 的组，是真禁用。
  const handleToggleEnabled = async (group: any, enabled: boolean) => {
    try {
      await UpdateSiteGroup({ ...group, enabled });
      toast.success(enabled
        ? t('rules.rule_enabled', { name: String(group?.name || '') })
        : t('rules.rule_disabled', { name: String(group?.name || '') }));
      await loadData();
    } catch (err: any) {
      const detail = err && typeof err.message === 'string' && err.message ? err.message : err ? String(err) : '';
      toast.error(t('rules.toggle_failed'), detail);
    }
  };

  const shortHash = (value?: string) => (value ? String(value).slice(0, 12) : '-');

  const handleUpdateRules = async () => {
    if (updatingRules) return;
    setUpdatingRules(true);
    try {
      const res: any = await UpdateRules();
      if (res?.error) {
        toast.error(t('rules.update_failed'), String(res.error));
      } else if (res?.updated) {
        toast.success(
          t('rules.update_applied', { added: res.added ?? 0, changed: res.changed ?? 0, removed: res.removed ?? 0 }),
          t('rules.update_applied_detail', {
            local: shortHash(res.local_hash),
            remote: shortHash(res.remote_hash),
            date: res.remote_updated_at || '-',
          })
        );
        await loadData();
      } else {
        toast.success(
          t('rules.update_latest'),
          t('rules.update_latest_detail', {
            date: res?.remote_updated_at || '-',
            hash: shortHash(res?.remote_hash),
          })
        );
      }
    } catch (err: any) {
      toast.error(t('rules.update_failed'), String(err));
    } finally {
      setUpdatingRules(false);
    }
  };
  const handleDeleteConfirm = async () => {
    if (!pendingDeleteGroup?.id) return;
    try {
      await DeleteSiteGroup(pendingDeleteGroup.id);
      setPendingDeleteGroup(null);
      await loadData();
      toast.success(t('rules.notifications.deleted'));
    } catch (err: any) {
      const detail = err && typeof err.message === 'string' && err.message ? err.message : err ? String(err) : '';
      toast.error(t('rules.notifications.delete_error'), detail || t('rules.notifications.save_error_hint'));
    }
  };

  const handleRevertConfirm = async () => {
    if (!pendingRevertGroup?.id) return;
    try {
      await RevertSiteGroupToUpstream(pendingRevertGroup.id);
      setPendingRevertGroup(null);
      await loadData();
      toast.success(t('rules.notifications.reverted'));
    } catch (err: any) {
      const detail = err && typeof err.message === 'string' && err.message ? err.message : err ? String(err) : '';
      toast.error(t('rules.notifications.revert_error'), detail || t('rules.notifications.save_error_hint'));
    }
  };

  const OTHERS_KEY = 'Others';
  const filteredGroups = React.useMemo(() => groups.filter(g => {
    const haystack = ((g.name || '') + (g.website || '') + (g.domains || []).join('')).toLowerCase();
    const matchesSearch = haystack.includes(search.toLowerCase());
    const matchesMode = filterMode === 'ALL' || getEffectiveMode(g) === filterMode;
    const layer = layerInfo?.site_group_layers?.[g.id];
    const matchesSource =
      sourceFilter === 'all'
        ? true
        : sourceFilter === 'default'
          ? layer !== 'override' && layer !== 'user'
          : layer === sourceFilter;
    return matchesSearch && matchesMode && matchesSource;
  }), [groups, search, filterMode, sourceFilter, layerInfo]);

  const groupedResults = React.useMemo(() => {
    const groups_map: Record<string, any[]> = {};
    filteredGroups.forEach(item => {
      const key = item.website || OTHERS_KEY;
      if (!groups_map[key]) groups_map[key] = [];
      groups_map[key].push(item);
    });
    return Object.keys(groups_map).sort((a, b) => {
      if (a === OTHERS_KEY) return 1;
      if (b === OTHERS_KEY) return -1;
      return a.localeCompare(b);
    }).map(key => ({ title: key === OTHERS_KEY ? t('rules.display.others') : key, items: groups_map[key] }));
  }, [filteredGroups, t]);

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-hidden pt-4">
      <div className="mb-4 flex shrink-0 flex-wrap items-end justify-between gap-4">
        <div className="flex items-center gap-3">
          <div className="flex rounded-xl border border-accent/10 bg-accent/10 p-2.5 text-accent">
            <Filter size={20} />
          </div>
          <p data-tut="rules-title" className="text-2xl font-bold tracking-tight">{t('rules.title')}</p>
        </div>
        <div className="flex gap-2">
          <Button
            onPress={openExplain}
            variant="outline"
            size="sm"
            aria-label={t('rules.explain_title')}
          >
            <Search size={16} />
            {t('rules.explain_button')}
          </Button>
          <Button
            onPress={handleUpdateRules}
            isDisabled={updatingRules}
            variant="outline"
            size="sm"
            aria-label={t('rules.update_rules')}
          >
            <RefreshCcw size={16} />
            {updatingRules ? t('rules.update_running') : t('rules.update_rules')}
          </Button>
          <Button onPress={handleExport} variant="outline" size="sm" isIconOnly aria-label={t('rules.export_aria')}>
            <ExternalLink size={16} />
          </Button>
          <Button onPress={handleAdd} variant="primary" size="sm">
            <Plus size={16} strokeWidth={3} />
            {t('rules.add_rule')}
          </Button>
        </div>
      </div>

      {activeSubName && (
        <div className="mb-3 flex shrink-0 items-center gap-2 rounded-2xl border border-accent/25 bg-accent/10 px-3 py-2">
          <Shield size={14} aria-hidden className="shrink-0 text-accent" />
          <p className="text-[11px] font-bold text-muted">
            {t('rules.subscription_source', { name: activeSubName })}
          </p>
        </div>
      )}

      <div className="flex shrink-0 flex-col gap-3 pb-4">
        <div className="flex min-w-0 flex-wrap items-center gap-3">
          <FilterTabs
            options={FILTER_MODES}
            value={filterMode}
            onChange={setFilterMode}
            getLabel={(m) =>
              m === 'TLS-RF'
                ? t('rules.display.fragment')
                : m === 'TRANSPARENT'
                ? t('rules.display.transparent')
                : m === 'MIGRATION'
                ? t('rules.display.migration')
                : m
            }
            ariaLabel={t('rules.filter_mode_aria')}
            isTab={true}
          />

          <FilterTabs
            options={SOURCE_FILTERS}
            value={sourceFilter}
            onChange={setSourceFilter}
            getLabel={(s) => t(`rules.source_${s}`)}
            ariaLabel={t('rules.filter_source_aria')}
          />
        </div>

        <div className="relative w-full">
          <Search size={16} aria-hidden className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
          <TextField
            aria-label={t('rules.search_placeholder')}
            className="w-full"
            value={search}
            onChange={setSearch}
          >
            <Input className="w-full py-1.5 pl-9 pr-8" placeholder={t('rules.search_placeholder')} />
          </TextField>
          {search && (
            <button
              type="button"
              onClick={() => setSearch('')}
              aria-label={t('common.clear')}
              className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-1 text-muted hover:text-foreground"
            >
              <X size={14} />
            </button>
          )}
        </div>
      </div>

      <div className="flex min-h-0 grow flex-col gap-8 overflow-y-auto overflow-x-hidden pb-8">
        {groupedResults.length === 0 ? (
          <div className="flex flex-col items-center rounded-2xl border border-separator bg-surface py-24 text-muted shadow-sm">
            <Filter size={48} strokeWidth={1} />
            <p className="mt-3 text-sm">{t('rules.no_results')}</p>
          </div>
        ) : (
          groupedResults.map((group) => (
            <div key={group.title} className="flex shrink-0 flex-col gap-2">
              <div className="flex items-center gap-2 px-2">
                <div className="h-4 w-1.5 rounded-full bg-accent" aria-hidden />
                <p className="flex items-center gap-2 text-[11px] font-black uppercase tracking-[0.2em] text-muted">
                  {group.title}
                  <span className="rounded-md bg-muted/10 px-1.5 py-0.5 text-[10px] font-bold text-muted">
                    {group.items.length}
                  </span>
                </p>
              </div>
              <div className="overflow-hidden rounded-2xl border border-separator bg-surface shadow-sm">
                {group.items.map((item: any) => (
                  <RuleItem key={item.id} group={item} layer={layerInfo?.site_group_layers?.[item.id]} onEdit={handleEdit} onDelete={handleDelete} onRevert={handleRevert} onToggle={handleToggleEnabled} />
                ))}
              </div>
            </div>
          ))
        )}
      </div>

      <Modal isOpen={isModalOpen} onClose={() => setIsModalOpen(false)} title={editingGroup ? t('rules.edit_rule') : t('rules.create_rule')} maxWidth="42rem"
        footer={<>
          <Button type="button" variant="outline" size="sm" onPress={() => setIsModalOpen(false)}>{t('common.cancel')}</Button>
          <Button type="submit" form="rule-form" variant="primary" size="sm"><Bolt size={16} />{t('common.save')}</Button>
        </>}>
        <RuleForm initialData={editingGroup} onSuccess={() => { setIsModalOpen(false); loadData(); }} onCancel={() => setIsModalOpen(false)} />
      </Modal>

      <Modal isOpen={isExplainOpen} onClose={() => setIsExplainOpen(false)} title={t('rules.explain_title')} subtitle={t('rules.explain_subtitle')} maxWidth="34rem"
        footer={<>
          <Button type="button" variant="outline" size="sm" onPress={() => setIsExplainOpen(false)}>{t('common.close')}</Button>
          <Button type="button" variant="primary" size="sm" isDisabled={!explainHost.trim() || explainLoading} onPress={handleExplain}>
            {explainLoading ? t('rules.explain_running') : t('rules.explain_run')}
          </Button>
        </>}>
        <div className="flex flex-col gap-3">
          <div className="flex gap-2">
            <TextField
              aria-label={t('rules.explain_host_label')}
              className="flex-1"
              value={explainHost}
              onChange={setExplainHost}
            >
              <Label>{t('rules.explain_host_label')}</Label>
              <Input autoFocus placeholder="example.com" onKeyDown={(e) => { if (e.key === 'Enter') void handleExplain(); }} />
            </TextField>
            <TextField
              aria-label={t('rules.explain_process_label')}
              className="min-w-[150px]"
              value={explainProcess}
              onChange={setExplainProcess}
            >
              <Label>{t('rules.explain_process_label')}</Label>
              <Input placeholder="chrome.exe" onKeyDown={(e) => { if (e.key === 'Enter') void handleExplain(); }} />
            </TextField>
          </div>

          {explainResult && (
            <div className="flex flex-col gap-2">
              <Chip size="sm" color="warning" variant="soft" className="self-start">
                {t('rules.explain_simulated_badge')}
              </Chip>
              <div className="grid grid-cols-[auto_1fr] items-baseline gap-x-4 gap-y-1 text-[0.8rem]">
                <p className="text-muted">{t('rules.explain_host')}</p>
                <p className="font-bold break-all">{explainResult.host}</p>
                <p className="text-muted">{t('rules.explain_mode')}</p>
                <p className="font-bold">{String(explainResult.mode || '—').toUpperCase()}</p>
                <p className="text-muted">{t('rules.explain_source')}</p>
                <p>{explainResult.source || '—'}</p>
                <p className="text-muted">{t('rules.explain_rule')}</p>
                <p className="break-all">{explainResult.rule_domain || '—'}</p>
                <p className="text-muted">{t('rules.explain_upstream')}</p>
                <p>{explainResult.upstream || '—'}</p>
                {explainResult.dns_mode && (<>
                  <p className="text-muted">{t('rules.explain_dns')}</p>
                  <p>{explainResult.dns_mode}</p>
                </>)}
                {explainResult.sni_fake && (<>
                  <p className="text-muted">{t('rules.explain_sni_fake')}</p>
                  <p className="break-all">{explainResult.sni_fake}</p>
                </>)}
                <p className="text-muted">ECH</p>
                <p>{explainResult.ech_enabled ? t('common.enabled') : t('common.disabled')}</p>
              </div>

              {explainResult.downgraded && (
                <p className="font-bold text-warning">{t('rules.explain_downgraded')}</p>
              )}

              {Array.isArray(explainResult.candidates) && explainResult.candidates.length > 1 && (<>
                <Separator />
                <p className="text-xs font-black uppercase tracking-[0.1em] text-muted">
                  {t('rules.explain_candidates')}
                </p>
                <div className="flex flex-col gap-0.5">
                  {explainResult.candidates.map((c: any, i: number) => (
                    <div key={i} className="flex items-baseline gap-2 text-[0.75rem]">
                      <span className="min-w-[42px] tabular-nums text-muted">{String(c.score)}</span>
                      <span className={`${i === 0 ? 'font-bold' : ''} break-all`}>{c.domain}</span>
                      <span className="ml-auto shrink-0 text-muted">{String(c.mode || '').toUpperCase()}</span>
                    </div>
                  ))}
                </div>
              </>)}

              {Array.isArray(explainResult.notes) && explainResult.notes.length > 0 && (<>
                <Separator />
                {explainResult.notes.map((note: string, i: number) => (
                  <p key={i} className="text-sm text-muted">• {note}</p>
                ))}
              </>)}
            </div>
          )}
        </div>
      </Modal>

      <Modal isOpen={Boolean(pendingDeleteGroup)} onClose={() => setPendingDeleteGroup(null)} title={t('rules.delete_rule')} subtitle={t('rules.delete_hint')} maxWidth="28rem"
        footer={<>
          <Button type="button" variant="outline" size="sm" onPress={() => setPendingDeleteGroup(null)}>{t('common.cancel')}</Button>
          <Button type="button" variant="danger" size="sm" onPress={handleDeleteConfirm}>{t('common.confirm')}</Button>
        </>}>
        <p className="text-sm text-muted">
          {t('common.delete')}<span className="mx-1 font-bold text-foreground">{pendingDeleteGroup?.name || t('common.unknown')}</span>{t('rules.delete_warning')}
        </p>
      </Modal>

      <Modal isOpen={Boolean(pendingRevertGroup)} onClose={() => setPendingRevertGroup(null)} title={t('rules.revert_rule')} subtitle={t('rules.revert_hint')} maxWidth="32rem"
        footer={<>
          <Button type="button" variant="outline" size="sm" onPress={() => setPendingRevertGroup(null)}>{t('common.cancel')}</Button>
          <Button type="button" variant="outline" size="sm" className="border-warning text-warning hover:bg-warning/10" onPress={handleRevertConfirm}><History size={16} />{t('common.confirm')}</Button>
        </>}>
        <p className="text-sm text-muted">
          {t('rules.revert_prefix')}<span className="mx-1 font-bold text-foreground">{pendingRevertGroup?.name || t('common.unknown')}</span>{t('rules.revert_warning')}
        </p>
        {revertDiff.length > 0 && (
          <div className="mt-4 overflow-hidden rounded-lg border border-separator">
            <div className="grid grid-cols-[minmax(80px,0.8fr)_1fr_1fr] bg-surface-hover px-3 py-2">
              {[t('rules.revert_diff.field'), t('rules.revert_diff.current'), t('rules.revert_diff.upstream')].map((label) => (
                <p key={label} className="px-1 text-xs font-bold text-muted">{label}</p>
              ))}
            </div>
            {revertDiff.map((row) => (
              <div key={row.field} className="grid grid-cols-[minmax(80px,0.8fr)_1fr_1fr] border-t border-separator px-3 py-2">
                <p className="truncate px-1 text-xs font-bold" title={row.field}>{row.field}</p>
                <p className="break-all px-1 text-xs text-warning">{formatDiffValue(row.current)}</p>
                <p className="break-all px-1 text-xs text-success">{formatDiffValue(row.upstream)}</p>
              </div>
            ))}
          </div>
        )}
      </Modal>
    </div>
  );
};

export default Rules;
