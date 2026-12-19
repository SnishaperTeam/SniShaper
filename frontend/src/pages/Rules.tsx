import React, { useState, useEffect, useMemo } from 'react';
import {
  Plus, Search, Filter, Edit, ExternalLink, Delete, Activity, Bolt, RefreshCcw, X, History, Monitor, Shield
} from '../lib/icons';
import {
  GetSiteGroups, DeleteSiteGroup, SaveFile, EventsOn, UpdateRules, GetSubscriptions,
  GetRulesLayerInfo, RevertSiteGroupToUpstream, GetUpstreamSiteGroup, ExplainMatch, OpenURL,
  UpdateSiteGroup
} from '../api/bindings';
import {
  Box, Typography, Button, IconButton, TextField, InputAdornment, Chip, Divider, Switch,
} from '@mui/material';
import { alpha } from '@mui/material/styles';
import Modal from '../components/Modal';

// 差异表格的值格式化：数组拼接、对象 JSON 化（如 frag 分片参数）、布尔转
// 字符串、空值占位（issues #238 #246）。
const formatDiffValue = (value: any): string => {
  if (value === null || value === undefined) return '—';
  if (Array.isArray(value)) return value.length > 0 ? value.join(', ') : '—';
  if (typeof value === 'object') return JSON.stringify(value);
  if (typeof value === 'boolean') return value ? 'true' : 'false';
  return String(value);
};
import RuleForm from '../components/RuleForm';
import { toast } from '../lib/toast';
import { useTranslation } from '../i18n/I18nContext';
import { loadViewState, saveViewState } from '../lib/pageViewState';
import { getRulesDefaultGroup } from '../lib/userPreferences';

const FILTER_MODES = ['ALL', 'MITM', 'TLS-RF', 'QUIC', 'TRANSPARENT', 'MIGRATION'] as const;
type FilterMode = typeof FILTER_MODES[number];

const SOURCE_FILTERS = ['all', 'default', 'override', 'user'] as const;
type SourceFilter = typeof SOURCE_FILTERS[number];

const VIEW_STATE_KEY = '/rules';

interface RulesViewState {
  filterMode: FilterMode;
  sourceFilter: SourceFilter;
  search: string;
}

const loadRulesViewState = (): RulesViewState => {
  const defaults: RulesViewState = {
    filterMode: 'ALL',
    sourceFilter: getRulesDefaultGroup() as SourceFilter,
    search: '',
  };
  const saved = loadViewState(VIEW_STATE_KEY, defaults);
  return {
    filterMode: (FILTER_MODES as readonly string[]).includes(saved.filterMode) ? saved.filterMode : defaults.filterMode,
    sourceFilter: (SOURCE_FILTERS as readonly string[]).includes(saved.sourceFilter) ? saved.sourceFilter : defaults.sourceFilter,
    search: typeof saved.search === 'string' ? saved.search : defaults.search,
  };
};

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
  color?: 'primary' | 'secondary';
  ariaLabel: string;
  isTab?: boolean;
}

const FilterTabs = <T extends string>({
  options,
  value,
  onChange,
  getLabel,
  color = 'primary',
  ariaLabel,
  isTab = false,
}: FilterTabsProps<T>) => {
  const activeColor = `${color}.main`;

  return (
    <Box
      sx={{
        display: 'inline-flex', alignItems: 'center', gap: 0.75, p: 0.5,
        border: 1, borderColor: 'divider', borderRadius: 2,
        width: 'fit-content', flexWrap: 'wrap', minWidth: 0,
      }}
      role={isTab ? 'tablist' : 'group'}
      aria-label={ariaLabel}
    >
      {options.map((opt) => {
        const active = value === opt;
        return (
          <Button
            key={opt}
            onClick={() => onChange(opt)}
            role={isTab ? 'tab' : undefined}
            aria-selected={isTab ? active : undefined}
            aria-pressed={!isTab ? active : undefined}
            size="small"
            sx={{
              px: 2, py: 0.5, borderRadius: 1.5, fontSize: 10, fontWeight: 900, letterSpacing: '0.05em',
              textTransform: 'uppercase', minWidth: 0, color: active ? activeColor : 'text.secondary',
              bgcolor: active ? (theme: any) => alpha(theme.palette[color].main, 0.12) : 'transparent',
              boxShadow: active ? (theme: any) => `0 4px 12px ${alpha(theme.palette[color].main, 0.15)}` : 'none',
              '&:hover': {
                bgcolor: active ? (theme: any) => alpha(theme.palette[color].main, 0.12) : 'action.hover',
              },
            }}
          >
            {getLabel(opt)}
          </Button>
        );
      })}
    </Box>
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

  const layerBadge = (label: string, color: string) => (
    <Box
      component="span"
      title={label}
      sx={{
        fontSize: 9, fontWeight: 800, letterSpacing: '0.05em', textTransform: 'uppercase',
        px: 0.75, py: 0.15, borderRadius: 1, flexShrink: 0,
        color: (theme: any) => theme.palette[color].main,
        bgcolor: (theme: any) => alpha(theme.palette[color].main, 0.12),
      }}
    >
      {label}
    </Box>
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

  const modeColors: Record<string, string> = {
    'mitm': 'warning.main',
    'transparent': 'error.main',
    'quic': 'success.main',
    'tls-rf': 'primary.main',
    'migration': 'secondary.main'
  };

  const getEffectiveUpstream = (group: any) => {
    const upstreams = Array.isArray(group.upstreams)
      ? group.upstreams.map((item: any) => String(item).trim()).filter(Boolean)
      : [];
    if (upstreams.length > 0) return upstreams.join(', ');
    const upstream = String(group.upstream || '').trim();
    if (upstream && upstream.toUpperCase() !== 'DIRECT') return upstream;
    const pool = String(group.ip_pool || '').trim();
    if (pool) return t('rules.display.ip_pool_name', { name: pool });
    if (group.use_cf_pool) return t('rules.display.cf_ip_pool');
    if (String(group.dns_mode || '') === 'system') return t('rules.dns_options.system');
    return t('rules.display.doh_dynamic');
  };

  const effectiveMode = getEffectiveMode(group);
  const modeKey = normalizeMode(group?.mode) || normalizeMode(effectiveMode);

  return (
    <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, py: 1.5, px: 3, bgcolor: 'background.paper', borderBottom: 1, borderColor: 'divider', transition: 'background-color 0.2s', '&:hover': { bgcolor: 'action.hover' }, minWidth: 0 }}>
      <Box sx={{ flex: 1, minWidth: 0, display: 'flex', alignItems: 'center', gap: 3, flexWrap: 'wrap' }}>
        <Box sx={{ width: { xs: '100%', md: '33%' }, minWidth: 0, flexShrink: 0 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, maxWidth: '100%' }}>
            <Typography variant="body2" sx={{ fontWeight: 700, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', py: 0.25, outline: '1px solid transparent' }}>{group.name || t('common.unknown')}</Typography>
            {layer === 'override' && layerBadge(t('rules.override_badge'), 'warning')}
            {layer === 'user' && layerBadge(t('rules.custom_badge'), 'secondary')}
          </Box>
          <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary', fontWeight: 500, textTransform: 'uppercase', letterSpacing: '0.05em', display: 'block', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25, outline: '1px solid transparent' }}>{group.website || t('rules.display.default_group')}</Typography>
        </Box>
        <Box sx={{ flex: 1, minWidth: 0, display: { xs: 'none', md: 'flex' }, alignItems: 'center', gap: 1, overflow: 'hidden' }}>
          {(group.domains || []).slice(0, 4).map((d: string, i: number) => (
            <Typography key={i} variant="caption" title={t('rules.domain_click_hint')} onClick={() => handleDomainClick(d)} onDoubleClick={() => handleDomainDoubleClick(d)} sx={{ fontSize: 9, bgcolor: 'action.hover', px: 1, py: 0.25, borderRadius: 1, border: 1, borderColor: 'divider', color: 'text.secondary', whiteSpace: 'nowrap', cursor: 'pointer', userSelect: 'none', '&:hover': { borderColor: 'primary.main', color: 'primary.main' } }}>{d}</Typography>
          ))}
          {(group.domains || []).length > 4 && (
            <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary', fontWeight: 700, px: 0.5, opacity: 0.5 }}>+{(group.domains || []).length - 4}</Typography>
          )}
          {group.process && (
            <Typography variant="caption" sx={{ fontSize: 9, bgcolor: 'action.hover', px: 1, py: 0.25, borderRadius: 1, border: 1, borderColor: 'divider', color: 'text.secondary', whiteSpace: 'nowrap', display: 'inline-flex', alignItems: 'center', gap: 0.5 }} title={group.process}>
              <Monitor size={9} aria-hidden />{group.process}
            </Typography>
          )}
        </Box>
      </Box>
      <Box sx={{ width: 128, flexShrink: 0, display: 'flex', flexDirection: 'column', alignItems: 'flex-end', px: 1.5, borderRight: 1, borderColor: 'divider', mr: 1 }}>
        <Typography variant="caption" sx={{ fontSize: 10, fontWeight: 900, textTransform: 'uppercase', letterSpacing: '0.1em', color: modeColors[modeKey] || 'text.secondary', py: 0.25, outline: '1px solid transparent' }}>
          {getModeDisplay(effectiveMode)}
        </Typography>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mt: 0.25, color: 'text.secondary', maxWidth: '100%', minWidth: 0 }}>
          <Box component="span" sx={{ color: 'success.main', display: 'inline-flex', flexShrink: 0 }}>
            <Activity size={10} aria-hidden />
          </Box>
          <Typography variant="caption" sx={{ fontSize: 10, fontWeight: 700, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', textTransform: 'uppercase', maxWidth: '100%', py: 0.25, outline: '1px solid transparent' }}>{getEffectiveUpstream(group)}</Typography>
        </Box>
      </Box>
      <Switch
        size="small"
        checked={group.enabled !== false}
        onChange={(e) => onToggle(group, e.target.checked)}
        aria-label={t('rules.toggle_rule_aria')}
        title={group.enabled !== false ? t('rules.rule_disable_aria') : t('rules.rule_enable_aria')}
        sx={{ flexShrink: 0, mr: 0.5 }}
      />
      <Box sx={{ display: 'flex', gap: 0.75, flexShrink: 0 }}>
        {layer === 'override' && (
          <IconButton size="small" aria-label={t('rules.revert_aria')} onClick={() => onRevert(group)} sx={{ color: 'text.secondary', '&:hover': { bgcolor: 'action.hover', color: 'warning.main' } }}>
            <History size={15} />
          </IconButton>
        )}
        <IconButton size="small" aria-label={t('rules.edit_rule_aria')} onClick={() => onEdit(group)} sx={{ color: 'text.secondary', '&:hover': { bgcolor: 'action.hover', color: 'primary.main' } }}>
          <Edit size={15} />
        </IconButton>
        <IconButton size="small" aria-label={t('rules.delete_rule_aria')} color="error" onClick={() => onDelete(group.id)}>
          <Delete size={15} />
        </IconButton>
      </Box>
    </Box>
  );
};

const Rules: React.FC = () => {
  const { t } = useTranslation();
  const initialViewState = useMemo(loadRulesViewState, []);
  const [groups, setGroups] = useState<any[]>([]);
  const [layerInfo, setLayerInfo] = useState<any>({});
  const [search, setSearch] = useState(initialViewState.search);
  const [filterMode, setFilterMode] = useState<FilterMode>(initialViewState.filterMode);
  const [sourceFilter, setSourceFilter] = useState<SourceFilter>(initialViewState.sourceFilter);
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

  useEffect(() => {
    saveViewState(VIEW_STATE_KEY, { filterMode, sourceFilter, search });
  }, [filterMode, sourceFilter, search]);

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
    <Box sx={{ pt: 2, width: '100%', flexGrow: 1, minHeight: 0, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: { xs: 'flex-start', sm: 'flex-end' }, gap: 2, mb: 2, flexShrink: 0 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
          <Box sx={{ p: 1.25, borderRadius: 1.5, border: 1, color: 'primary.main', bgcolor: (theme) => alpha(theme.palette.primary.main, 0.1), borderColor: (theme) => alpha(theme.palette.primary.main, 0.1), display: 'flex' }}>
            <Filter size={20} />
          </Box>
          <Typography variant="h5" data-tut="rules-title" sx={{ fontWeight: 700, letterSpacing: '-0.02em' }}>{t('rules.title')}</Typography>
        </Box>
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button
            onClick={openExplain}
            variant="outlined"
            size="small"
            aria-label={t('rules.explain_title')}
            startIcon={<Search size={16} />}
          >
            {t('rules.explain_button')}
          </Button>
          <Button
            onClick={handleUpdateRules}
            disabled={updatingRules}
            variant="outlined"
            size="small"
            aria-label={t('rules.update_rules')}
            startIcon={<RefreshCcw size={16} />}
          >
            {updatingRules ? t('rules.update_running') : t('rules.update_rules')}
          </Button>
          <Button onClick={handleExport} variant="outlined" size="small" aria-label={t('rules.export_aria')} sx={{ minWidth: 0, px: 1 }}>
            <ExternalLink size={16} />
          </Button>
          <Button onClick={handleAdd} variant="contained" color="primary" size="small" startIcon={<Plus size={16} strokeWidth={3} />}>
            {t('rules.add_rule')}
          </Button>
        </Box>
      </Box>

      {activeSubName && (
        <Box sx={{ flexShrink: 0, display: 'flex', alignItems: 'center', gap: 1, px: 1.5, py: 1, mb: 1.5, borderRadius: 2, bgcolor: (theme) => alpha(theme.palette.primary.main, 0.08), border: 1, borderColor: (theme) => alpha(theme.palette.primary.main, 0.25) }}>
          <Shield size={14} aria-hidden style={{ color: 'var(--mui-palette-primary-main)', flexShrink: 0 }} />
          <Typography variant="caption" sx={{ fontSize: 11, fontWeight: 700, color: 'text.secondary' }}>
            {t('rules.subscription_source', { name: activeSubName })}
          </Typography>
        </Box>
      )}

      <Box sx={{ flexShrink: 0, display: 'flex', flexDirection: 'column', gap: 1.5, pb: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, flexWrap: 'wrap', minWidth: 0 }}>
          
          {/* Usage of the extracted component */}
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
            color="primary"
            ariaLabel={t('rules.filter_mode_aria')}
            isTab={true}
          />

          <FilterTabs
            options={SOURCE_FILTERS}
            value={sourceFilter}
            onChange={setSourceFilter}
            getLabel={(s) => t(`rules.source_${s}`)}
            color="secondary"
            ariaLabel={t('rules.filter_source_aria')}
          />
        </Box>

        <TextField
          fullWidth
          size="small"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder={t('rules.search_placeholder')}
          aria-label={t('rules.search_placeholder')}
          slotProps={{
            input: {
              startAdornment: <InputAdornment position="start"><Search size={16} /></InputAdornment>,
              endAdornment: search ? (
                <InputAdornment position="end">
                  <IconButton
                    size="small"
                    onClick={() => setSearch('')}
                    aria-label={t('common.clear')}
                    edge="end"
                  >
                    <X size={14} />
                  </IconButton>
                </InputAdornment>
              ) : null,
            },
          }}
        />
      </Box>

      <Box sx={{ flexGrow: 1, minHeight: 0, overflowY: 'auto', overflowX: 'hidden', display: 'flex', flexDirection: 'column', gap: 4, pb: 4 }}>
        {groupedResults.length === 0 ? (
          <Box sx={{ py: 24, display: 'flex', flexDirection: 'column', alignItems: 'center', color: 'text.secondary', bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2, boxShadow: 1 }}>
            <Filter size={48} strokeWidth={1} />
            <Typography variant="body2" sx={{ mt: 1.5 }}>{t('rules.no_results')}</Typography>
          </Box>
        ) : (
          groupedResults.map((group) => (
            <Box key={group.title} sx={{ display: 'flex', flexDirection: 'column', gap: 1, flexShrink: 0 }}>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, px: 1 }}>
                <Box sx={{ width: 6, height: 16, bgcolor: 'primary.main', borderRadius: '999px' }} aria-hidden />
                <Typography variant="caption" sx={{ fontSize: 11, fontWeight: 900, textTransform: 'uppercase', letterSpacing: '0.2em', color: 'text.secondary', display: 'flex', alignItems: 'center', gap: 1 }}>
                  {group.title}
                  <Box
                    component="span"
                    sx={{
                      fontSize: 10,
                      bgcolor: (theme) => alpha(theme.palette.text.secondary, 0.12),
                      px: 0.75,
                      py: 0.1,
                      borderRadius: 1,
                      color: 'text.secondary',
                      fontWeight: 700
                    }}
                  >
                    {group.items.length}
                  </Box>
                </Typography>
              </Box>
              <Box sx={{ border: 1, borderColor: 'divider', borderRadius: 2, overflow: 'hidden', bgcolor: 'background.paper', boxShadow: 1 }}>
                {group.items.map((item: any) => (
                  <RuleItem key={item.id} group={item} layer={layerInfo?.site_group_layers?.[item.id]} onEdit={handleEdit} onDelete={handleDelete} onRevert={handleRevert} onToggle={handleToggleEnabled} />
                ))}
              </Box>
            </Box>
          ))
        )}
      </Box>

      <Modal isOpen={isModalOpen} onClose={() => setIsModalOpen(false)} title={editingGroup ? t('rules.edit_rule') : t('rules.create_rule')} maxWidth="42rem"
        footer={<>
          <Button type="button" onClick={() => setIsModalOpen(false)} variant="outlined" size="small">{t('common.cancel')}</Button>
          <Button type="submit" form="rule-form" variant="contained" color="primary" size="small" startIcon={<Bolt size={16} />}>{editingGroup ? t('common.save') : t('common.save')}</Button>
        </>}>
        <RuleForm initialData={editingGroup} onSuccess={() => { setIsModalOpen(false); loadData(); }} onCancel={() => setIsModalOpen(false)} />
      </Modal>

      <Modal isOpen={isExplainOpen} onClose={() => setIsExplainOpen(false)} title={t('rules.explain_title')} subtitle={t('rules.explain_subtitle')} maxWidth="34rem"
        footer={<>
          <Button type="button" onClick={() => setIsExplainOpen(false)} variant="outlined" size="small">{t('common.close')}</Button>
          <Button type="button" onClick={handleExplain} variant="contained" color="primary" size="small" disabled={!explainHost.trim() || explainLoading}>
            {explainLoading ? t('rules.explain_running') : t('rules.explain_run')}
          </Button>
        </>}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <Box sx={{ display: 'flex', gap: 1 }}>
            <TextField
              autoFocus
              fullWidth
              size="small"
              label={t('rules.explain_host_label')}
              placeholder="example.com"
              value={explainHost}
              onChange={(e) => setExplainHost(e.target.value)}
              onKeyDown={(e) => { if (e.key === 'Enter') void handleExplain(); }}
            />
            <TextField
              size="small"
              label={t('rules.explain_process_label')}
              placeholder="chrome.exe"
              value={explainProcess}
              onChange={(e) => setExplainProcess(e.target.value)}
              onKeyDown={(e) => { if (e.key === 'Enter') void handleExplain(); }}
              sx={{ minWidth: 150 }}
            />
          </Box>

          {explainResult && (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
              <Chip size="small" label={t('rules.explain_simulated_badge')} color="warning" variant="outlined" sx={{ alignSelf: 'flex-start' }} />
              <Box sx={{ display: 'grid', gridTemplateColumns: 'auto 1fr', gap: 0.5, columnGap: 2, fontSize: '0.8rem', alignItems: 'baseline' }}>
                <Typography variant="body2" color="text.secondary">{t('rules.explain_host')}</Typography>
                <Typography variant="body2" sx={{ fontWeight: 700, wordBreak: 'break-all' }}>{explainResult.host}</Typography>
                <Typography variant="body2" color="text.secondary">{t('rules.explain_mode')}</Typography>
                <Typography variant="body2" sx={{ fontWeight: 700 }}>{String(explainResult.mode || '—').toUpperCase()}</Typography>
                <Typography variant="body2" color="text.secondary">{t('rules.explain_source')}</Typography>
                <Typography variant="body2">{explainResult.source || '—'}</Typography>
                <Typography variant="body2" color="text.secondary">{t('rules.explain_rule')}</Typography>
                <Typography variant="body2" sx={{ wordBreak: 'break-all' }}>{explainResult.rule_domain || '—'}</Typography>
                <Typography variant="body2" color="text.secondary">{t('rules.explain_upstream')}</Typography>
                <Typography variant="body2">{explainResult.upstream || '—'}</Typography>
                {explainResult.dns_mode && (<>
                  <Typography variant="body2" color="text.secondary">{t('rules.explain_dns')}</Typography>
                  <Typography variant="body2">{explainResult.dns_mode}</Typography>
                </>)}
                {explainResult.sni_fake && (<>
                  <Typography variant="body2" color="text.secondary">{t('rules.explain_sni_fake')}</Typography>
                  <Typography variant="body2" sx={{ wordBreak: 'break-all' }}>{explainResult.sni_fake}</Typography>
                </>)}
                <Typography variant="body2" color="text.secondary">ECH</Typography>
                <Typography variant="body2">{explainResult.ech_enabled ? t('common.enabled') : t('common.disabled')}</Typography>
              </Box>

              {explainResult.downgraded && (
                <Typography variant="body2" color="warning.main" sx={{ fontWeight: 700 }}>{t('rules.explain_downgraded')}</Typography>
              )}

              {Array.isArray(explainResult.candidates) && explainResult.candidates.length > 1 && (<>
                <Divider />
                <Typography variant="caption" sx={{ fontWeight: 900, textTransform: 'uppercase', letterSpacing: '0.1em' }} color="text.secondary">
                  {t('rules.explain_candidates')}
                </Typography>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.25 }}>
                  {explainResult.candidates.map((c: any, i: number) => (
                    <Box key={i} sx={{ display: 'flex', gap: 1, alignItems: 'baseline', fontSize: '0.75rem' }}>
                      <Box component="span" sx={{ fontVariantNumeric: 'tabular-nums', color: 'text.secondary', minWidth: 42 }}>{String(c.score)}</Box>
                      <Box component="span" sx={{ fontWeight: i === 0 ? 700 : 400, wordBreak: 'break-all' }}>{c.domain}</Box>
                      <Box component="span" sx={{ color: 'text.secondary', ml: 'auto', flexShrink: 0 }}>{String(c.mode || '').toUpperCase()}</Box>
                    </Box>
                  ))}
                </Box>
              </>)}

              {Array.isArray(explainResult.notes) && explainResult.notes.length > 0 && (<>
                <Divider />
                {explainResult.notes.map((note: string, i: number) => (
                  <Typography key={i} variant="body2" color="text.secondary">• {note}</Typography>
                ))}
              </>)}
            </Box>
          )}
        </Box>
      </Modal>

      <Modal isOpen={Boolean(pendingDeleteGroup)} onClose={() => setPendingDeleteGroup(null)} title={t('rules.delete_rule')} subtitle={t('rules.delete_hint')} maxWidth="28rem"
        footer={<>
          <Button type="button" onClick={() => setPendingDeleteGroup(null)} variant="outlined" size="small">{t('common.cancel')}</Button>
          <Button type="button" onClick={handleDeleteConfirm} variant="contained" color="error" size="small">{t('common.confirm')}</Button>
        </>}>
        <Typography variant="body2" color="text.secondary">
          {t('common.delete')}<Box component="span" sx={{ mx: 0.5, fontWeight: 'bold', color: 'text.primary' }}>{pendingDeleteGroup?.name || t('common.unknown')}</Box>{t('rules.delete_warning')}
        </Typography>
      </Modal>

      <Modal isOpen={Boolean(pendingRevertGroup)} onClose={() => setPendingRevertGroup(null)} title={t('rules.revert_rule')} subtitle={t('rules.revert_hint')} maxWidth="32rem"
        footer={<>
          <Button type="button" onClick={() => setPendingRevertGroup(null)} variant="outlined" size="small">{t('common.cancel')}</Button>
          <Button type="button" onClick={handleRevertConfirm} variant="contained" color="warning" size="small" startIcon={<History size={16} />}>{t('common.confirm')}</Button>
        </>}>
        <Typography variant="body2" color="text.secondary">
          {t('rules.revert_prefix')}<Box component="span" sx={{ mx: 0.5, fontWeight: 'bold', color: 'text.primary' }}>{pendingRevertGroup?.name || t('common.unknown')}</Box>{t('rules.revert_warning')}
        </Typography>
        {revertDiff.length > 0 && (
          <Box sx={{ mt: 2, border: 1, borderColor: 'divider', borderRadius: 1, overflow: 'hidden' }}>
            <Box sx={{ display: 'grid', gridTemplateColumns: 'minmax(80px, 0.8fr) 1fr 1fr', bgcolor: 'action.hover', px: 1.5, py: 0.75 }}>
              {[t('rules.revert_diff.field'), t('rules.revert_diff.current'), t('rules.revert_diff.upstream')].map((label) => (
                <Typography key={label} variant="caption" sx={{ fontWeight: 'bold', color: 'text.secondary', px: 0.5 }}>{label}</Typography>
              ))}
            </Box>
            {revertDiff.map((row) => (
              <Box key={row.field} sx={{ display: 'grid', gridTemplateColumns: 'minmax(80px, 0.8fr) 1fr 1fr', borderTop: 1, borderColor: 'divider', px: 1.5, py: 0.75 }}>
                <Typography variant="caption" sx={{ fontWeight: 'bold', px: 0.5, overflow: 'hidden', textOverflow: 'ellipsis' }} title={row.field}>{row.field}</Typography>
                <Typography variant="caption" sx={{ px: 0.5, color: 'warning.main', wordBreak: 'break-all' }}>{formatDiffValue(row.current)}</Typography>
                <Typography variant="caption" sx={{ px: 0.5, color: 'success.main', wordBreak: 'break-all' }}>{formatDiffValue(row.upstream)}</Typography>
              </Box>
            ))}
          </Box>
        )}
      </Modal>
    </Box>
  );
};

export default Rules;