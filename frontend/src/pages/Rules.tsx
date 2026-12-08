import React, { useState, useEffect, useRef } from 'react';
import {
  Plus, Search, Filter, Edit, ExternalLink, Delete, Activity, Bolt, RefreshCcw, X, History, Monitor, Shield, Download, Copy
} from '../lib/icons';
import {
  GetSiteGroups, DeleteSiteGroup, ExportConfig, EventsOn, UpdateRules, GetSubscriptions,
  GetRulesLayerInfo, RevertSiteGroupToUpstream, ExplainMatch, OpenURL,
  AddSiteGroup, UpdateSiteGroup, ImportRulesAsProfile
} from '../api/bindings';
import {
  Box, Typography, Button, IconButton, TextField, InputAdornment, Chip, Divider, Switch, CircularProgress,
} from '@mui/material';
import { alpha } from '@mui/material/styles';
import Modal from '../components/Modal';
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

// 与核心 importMergeKey 相同的冲突判定：mode + 归一化域名集合。
const mergeKey = (g: any): string => {
  const domains = Array.from(new Set(
    (Array.isArray(g?.domains) ? g.domains : [])
      .map((d: unknown) => String(d ?? '').trim().toLowerCase())
      .filter(Boolean)
  )).sort();
  if (domains.length === 0) return '';
  return `${String(g?.mode ?? '').trim().toLowerCase()}|${domains.join(',')}`;
};

// 解析导出/分享的规则配置，统一转为站点组列表。
// 支持 {mitm,transparent}（嵌套或转义字符串）、{site_groups}、单 {rules} 三种格式。
const parseRulesContent = (content: string): any[] => {
  const obj = JSON.parse(content);
  if (!obj || typeof obj !== 'object' || Array.isArray(obj)) throw new Error('invalid config');
  if (Array.isArray((obj as any).site_groups)) return (obj as any).site_groups as any[];
  const fromRules = (rules: unknown, forcedMode?: string): any[] =>
    (Array.isArray(rules) ? (rules as any[]) : [])
      .filter((r: any) => r && typeof r === 'object' && Array.isArray(r.domains))
      .map((r: any) => ({ ...r, mode: String(r.mode || forcedMode || 'mitm').toLowerCase(), enabled: true }));
  const out: any[] = [];
  for (const key of ['mitm', 'transparent']) {
    const section = (obj as any)[key];
    if (!section) continue;
    const sec = typeof section === 'string' ? JSON.parse(section) : section;
    out.push(...fromRules(sec?.rules, key));
  }
  if (out.length === 0) out.push(...fromRules((obj as any).rules));
  const valid = out.filter((g) => mergeKey(g) !== '');
  if (valid.length === 0) throw new Error('no valid rules');
  return valid;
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
  const [groups, setGroups] = useState<any[]>([]);
  const [layerInfo, setLayerInfo] = useState<any>({});
  const [search, setSearch] = useState('');
  const [filterMode, setFilterMode] = useState<FilterMode>('ALL'); // Explicit generic type
  const [sourceFilter, setSourceFilter] = useState<SourceFilter>('all');
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [editingGroup, setEditingGroup] = useState<any>(null);
  const [pendingDeleteGroup, setPendingDeleteGroup] = useState<any>(null);
  const [pendingRevertGroup, setPendingRevertGroup] = useState<any>(null);
  const [updatingRules, setUpdatingRules] = useState(false);
  const [activeSubName, setActiveSubName] = useState('');
  const [isExplainOpen, setIsExplainOpen] = useState(false);
  const [explainHost, setExplainHost] = useState('');
  const [explainProcess, setExplainProcess] = useState('');
  const [explainResult, setExplainResult] = useState<any>(null);
  const [explainLoading, setExplainLoading] = useState(false);
  const importFileRef = useRef<HTMLInputElement | null>(null);
  const mergeFileRef = useRef<HTMLInputElement | null>(null);
  const [importDraft, setImportDraft] = useState<{ name: string; content: string } | null>(null);
  const [importing, setImporting] = useState(false);
  const [mergeDraft, setMergeDraft] = useState<{ newGroups: any[]; conflicts: { current: any; incoming: any; useIncoming: boolean }[] } | null>(null);
  const [merging, setMerging] = useState(false);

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
  const handleRevert = (group: any) => setPendingRevertGroup(group);
  const handleExport = async () => {
    const cfg = await ExportConfig();
    if (cfg) {
      await navigator.clipboard.writeText(cfg);
      toast.success(t('rules.copy_success'), t('rules.copy_hint'));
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

  // 导入规则：校验后弹出命名对话框，确认为新配置文件（Profile），不动当前配置。
  const handleImportFile = async (file: File | undefined) => {
    if (importFileRef.current) importFileRef.current.value = '';
    if (!file) return;
    try {
      const content = await file.text();
      parseRulesContent(content); // 提前校验格式，坏文件不进对话框
      setImportDraft({ name: file.name.replace(/\.json$/i, '').slice(0, 64) || 'imported', content });
    } catch (err: any) {
      const detail = err && typeof err.message === 'string' && err.message ? err.message : err ? String(err) : '';
      toast.error(t('rules.merge_invalid'), detail);
    }
  };

  const handleImportConfirm = async () => {
    if (!importDraft || importing) return;
    const name = importDraft.name.trim();
    if (!name) return;
    setImporting(true);
    try {
      await ImportRulesAsProfile(name, importDraft.content);
      toast.success(t('rules.import_success', { name }), t('rules.import_success_hint'));
      setImportDraft(null);
    } catch (err: any) {
      const detail = err && typeof err.message === 'string' && err.message ? err.message : err ? String(err) : '';
      toast.error(t('rules.import_failed'), detail);
    } finally {
      setImporting(false);
    }
  };

  // 合并配置：按核心 importMergeKey 判定冲突；无冲突直接并入，有冲突逐条选择。
  const handleMergeFile = async (file: File | undefined) => {
    if (mergeFileRef.current) mergeFileRef.current.value = '';
    if (!file) return;
    try {
      const incoming = parseRulesContent(await file.text());
      const byKey = new Map<string, any>();
      for (const g of groups) {
        const key = mergeKey(g);
        if (key) byKey.set(key, g);
      }
      const newGroups: any[] = [];
      const conflicts: { current: any; incoming: any; useIncoming: boolean }[] = [];
      const seen = new Set<string>();
      for (const inc of incoming) {
        const key = mergeKey(inc);
        if (!key || seen.has(key)) continue;
        seen.add(key);
        const cur = byKey.get(key);
        if (cur) conflicts.push({ current: cur, incoming: inc, useIncoming: false });
        else newGroups.push(inc);
      }
      if (newGroups.length === 0 && conflicts.length === 0) { toast.info(t('rules.merge_nothing')); return; }
      if (conflicts.length === 0) {
        setMerging(true);
        try {
          for (const g of newGroups) await AddSiteGroup(g);
          toast.success(t('rules.merge_summary', { added: String(newGroups.length), replaced: '0', kept: '0' }));
          await loadData();
        } catch (err: any) {
          const detail = err && typeof err.message === 'string' && err.message ? err.message : err ? String(err) : '';
          toast.error(t('rules.merge_failed'), detail);
        } finally {
          setMerging(false);
        }
        return;
      }
      setMergeDraft({ newGroups, conflicts });
    } catch (err: any) {
      const detail = err && typeof err.message === 'string' && err.message ? err.message : err ? String(err) : '';
      toast.error(t('rules.merge_invalid'), detail);
    }
  };

  const handleMergeApply = async () => {
    if (!mergeDraft || merging) return;
    setMerging(true);
    try {
      for (const g of mergeDraft.newGroups) await AddSiteGroup(g);
      const replaced = mergeDraft.conflicts.filter((c) => c.useIncoming);
      for (const c of replaced) await UpdateSiteGroup({ ...c.incoming, id: c.current.id });
      toast.success(t('rules.merge_summary', {
        added: String(mergeDraft.newGroups.length),
        replaced: String(replaced.length),
        kept: String(mergeDraft.conflicts.length - replaced.length),
      }));
      setMergeDraft(null);
      await loadData();
    } catch (err: any) {
      const detail = err && typeof err.message === 'string' && err.message ? err.message : err ? String(err) : '';
      toast.error(t('rules.merge_failed'), detail);
    } finally {
      setMerging(false);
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
  const groupedResults = React.useMemo(() => {
    const filtered = groups.filter(g => {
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
    });
    const groups_map: Record<string, any[]> = {};
    filtered.forEach(item => {
      const key = item.website || OTHERS_KEY;
      if (!groups_map[key]) groups_map[key] = [];
      groups_map[key].push(item);
    });
    return Object.keys(groups_map).sort((a, b) => {
      if (a === OTHERS_KEY) return 1;
      if (b === OTHERS_KEY) return -1;
      return a.localeCompare(b);
    }).map(key => ({ title: key === OTHERS_KEY ? t('rules.display.others') : key, items: groups_map[key] }));
  }, [groups, search, filterMode, sourceFilter, layerInfo, t]);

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
          <Button onClick={() => importFileRef.current?.click()} variant="outlined" size="small" aria-label={t('rules.import_rules')} startIcon={<Download size={16} />}>
            {t('rules.import_rules')}
          </Button>
          <Button onClick={() => mergeFileRef.current?.click()} variant="outlined" size="small" aria-label={t('rules.merge_config')} startIcon={<Copy size={16} />}>
            {t('rules.merge_config')}
          </Button>
          <input ref={importFileRef} type="file" accept=".json,application/json" hidden onChange={(e) => { void handleImportFile(e.target.files?.[0]); }} />
          <input ref={mergeFileRef} type="file" accept=".json,application/json" hidden onChange={(e) => { void handleMergeFile(e.target.files?.[0]); }} />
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

      <Modal isOpen={Boolean(pendingRevertGroup)} onClose={() => setPendingRevertGroup(null)} title={t('rules.revert_rule')} subtitle={t('rules.revert_hint')} maxWidth="28rem"
        footer={<>
          <Button type="button" onClick={() => setPendingRevertGroup(null)} variant="outlined" size="small">{t('common.cancel')}</Button>
          <Button type="button" onClick={handleRevertConfirm} variant="contained" color="warning" size="small" startIcon={<History size={16} />}>{t('common.confirm')}</Button>
        </>}>
        <Typography variant="body2" color="text.secondary">
          {t('rules.revert_prefix')}<Box component="span" sx={{ mx: 0.5, fontWeight: 'bold', color: 'text.primary' }}>{pendingRevertGroup?.name || t('common.unknown')}</Box>{t('rules.revert_warning')}
        </Typography>
      </Modal>

      <Modal isOpen={Boolean(importDraft)} onClose={() => setImportDraft(null)} title={t('rules.import_rules')} subtitle={t('rules.import_profile_hint')} maxWidth="28rem"
        footer={<>
          <Button type="button" onClick={() => setImportDraft(null)} variant="outlined" size="small">{t('common.cancel')}</Button>
          <Button type="button" onClick={() => { void handleImportConfirm(); }} variant="contained" color="primary" size="small" disabled={importing || !importDraft?.name.trim()}>
            {importing ? <CircularProgress size={16} color="inherit" /> : t('rules.import_confirm')}
          </Button>
        </>}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <TextField
            autoFocus
            fullWidth
            size="small"
            label={t('rules.import_profile_name')}
            value={importDraft?.name || ''}
            onChange={(e) => setImportDraft((prev) => prev ? { ...prev, name: e.target.value } : prev)}
          />
          <Typography variant="caption" color="text.secondary">{t('rules.import_profile_hint')}</Typography>
        </Box>
      </Modal>

      <Modal isOpen={Boolean(mergeDraft)} onClose={() => setMergeDraft(null)} title={t('rules.merge_config')} subtitle={t('rules.merge_hint')} maxWidth="36rem"
        footer={<>
          <Button type="button" onClick={() => setMergeDraft(null)} variant="outlined" size="small">{t('common.cancel')}</Button>
          <Button type="button" onClick={() => { void handleMergeApply(); }} variant="contained" color="primary" size="small" disabled={merging}>
            {merging ? <CircularProgress size={16} color="inherit" /> : t('rules.merge_apply')}
          </Button>
        </>}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <Typography variant="body2" color="text.secondary">
            {t('rules.merge_summary_preview', { added: String(mergeDraft?.newGroups.length ?? 0), conflicts: String(mergeDraft?.conflicts.length ?? 0) })}
          </Typography>
          {(mergeDraft?.conflicts || []).map((c, i) => (
            <Box key={`${c.current.id}-${i}`} sx={{ p: 1.5, border: 1, borderColor: 'divider', borderRadius: 1.5, display: 'flex', flexDirection: 'column', gap: 1 }}>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap', minWidth: 0 }}>
                <Chip size="small" color="warning" variant="outlined" label={t('rules.merge_conflict')} sx={{ flexShrink: 0 }} />
                <Typography variant="body2" sx={{ fontWeight: 700, wordBreak: 'break-word' }}>{c.incoming.name || c.current.name}</Typography>
                <Typography variant="caption" color="text.secondary" sx={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  {(Array.isArray(c.incoming.domains) ? c.incoming.domains.slice(0, 3).join(', ') : '')}{Array.isArray(c.incoming.domains) && c.incoming.domains.length > 3 ? '…' : ''}
                </Typography>
              </Box>
              <Box sx={{ display: 'flex', gap: 1 }}>
                <Button size="small" variant={c.useIncoming ? 'outlined' : 'contained'}
                  onClick={() => setMergeDraft((prev) => prev ? { ...prev, conflicts: prev.conflicts.map((x, j) => j === i ? { ...x, useIncoming: false } : x) } : prev)}>
                  {t('rules.merge_keep_current')}
                </Button>
                <Button size="small" variant={c.useIncoming ? 'contained' : 'outlined'}
                  onClick={() => setMergeDraft((prev) => prev ? { ...prev, conflicts: prev.conflicts.map((x, j) => j === i ? { ...x, useIncoming: true } : x) } : prev)}>
                  {t('rules.merge_use_incoming')}
                </Button>
              </Box>
            </Box>
          ))}
        </Box>
      </Modal>
    </Box>
  );
};

export default Rules;