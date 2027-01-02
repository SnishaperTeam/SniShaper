import React, { useState, useEffect, useCallback, useRef } from 'react';
import {
  ShieldAlert, Download, FolderOpen, RefreshCcw, Monitor, Anchor,
  Cpu, Globe, BellRing, Activity, Bolt, Delete,
  AlertCircle, Sun, Moon, Wifi, FileText, Settings as SettingsIcon,
} from '../lib/icons';
import {
  GetListenPort, SetListenPort, GetListenAddress, SetListenAddress, GetCloseToTray, SetCloseToTray,
  GetAutoStart, SetAutoStart, GetAutoStartMethod, SetAutoStartMethod,
  GetShowMainWindowOnAutoStart, SetShowMainWindowOnAutoStart,
  GetAutoEnableProxyOnAutoStart, SetAutoEnableProxyOnAutoStart,
  GetAutoEnableSysProxyOnAutoStart, SetAutoEnableSysProxyOnAutoStart,
  GetAutoUpdateRules, SetAutoUpdateRules,
  GetTUNConfig, UpdateTUNConfig, GetTUNStatus,
  OpenCertDir, RegenerateCert, GetCAInstallStatus, GetInstalledCerts,
  UninstallCert, ExportConfig, ImportConfigWithSummary,
  GetCloudflareConfig, UpdateCloudflareConfig, GetCloudflareIPStats,
  ForceFetchCloudflareIPs, TriggerCFHealthCheck, RemoveInvalidCFIPs,
  GetIPPools, UpdateIPPools, ForceFetchIPPoolIPs,
  GetIPPoolStats, TriggerIPPoolHealthCheck,
  GetLanguage, SetLanguage,
  GetIPv6Available, RefreshIPv6Check,
  GetLogFiles, OpenLogFile, CleanOldLogs,
  GetUpdateChannel, SetUpdateChannel,
  GetDownloadSource, SetDownloadSource,
  GetCustomDownloadSource, SetCustomDownloadSource,
  MeasureDownloadSources,
  GetNetworkInterfaces, SetTUNInterface, SetTUNInterfaceExclude,
  SetAppearanceMode,
  isAndroid,
} from '../api/bindings';
import {
  Box, Button, TextField, Select, MenuItem, FormControl, InputLabel, Switch,
  FormControlLabel, Tooltip, Typography, Stack, Grid, Badge, Divider, CircularProgress,
  Autocomplete, Chip, Tabs, Tab, Checkbox,
} from '@mui/material';
import { alpha } from '@mui/material/styles';
import { toast } from '../lib/toast';
import { ipEntryAddress, parseLatencyMs, safePromise, uniqueIPEntries } from '../lib/utils';
import { clearViewState } from '../lib/pageViewState';
import {
  DEFAULT_PAGE_OPTIONS, RULES_DEFAULT_GROUP_OPTIONS,
  getDefaultPage, setDefaultPage, getRulesDefaultGroup, setRulesDefaultGroup,
  type RulesDefaultGroup,
} from '../lib/userPreferences';
import { useTranslation } from '../i18n/I18nContext';
import { useColorScheme } from '@mui/material';
import { availableThemes } from '../theme';

interface SettingsProps {
  cache: any;
  onCacheUpdate: (patch: any) => void;
  currentThemeId: string;
  onThemeChange: (id: string) => void;
}

const SectionHeader = ({ icon, label, action }: { icon: React.ReactNode; label: string; action?: React.ReactNode }) => (
  <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', px: 1 }}>
    <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
      {icon}
      <Typography variant="body2" sx={{ fontWeight: 'bold', textTransform: 'uppercase', letterSpacing: '0.05em' }}>
        {label}
      </Typography>
    </Stack>
    {action}
  </Box>
);

const SettingRowInline = ({ icon, title, desc, children }: { icon: React.ReactNode; title: string; desc?: string; children: React.ReactNode }) => (
  <Box sx={{ p: 2.5, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2, display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 3 }}>
    <Stack direction="row" spacing={1.5} sx={{ flex: 1, minWidth: 0 }}>
      <Box sx={{ width: 40, height: 40, borderRadius: 1, bgcolor: 'primary.main', color: 'primary.contrastText', display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0 }}>
        {icon}
      </Box>
      <Box sx={{ minWidth: 0, py: 0.25 }}>
        <Typography variant="body2" sx={{ fontWeight: 'bold', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%' }}>{title}</Typography>
        {desc && <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>{desc}</Typography>}
      </Box>
    </Stack>
    <Box sx={{ flexShrink: 0, outline: '1px solid transparent' }}>
      {children}
    </Box>
  </Box>
);

const StackedRow = ({ icon, title, desc, children, ...rest }: { icon: React.ReactNode; title: string; desc?: string; children: React.ReactNode } & React.ComponentProps<typeof Box>) => (
  <Box {...rest} sx={{ p: 2.5, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2 }}>
    <Stack direction="row" spacing={1.5} sx={{ mb: desc ? 1.5 : 0, alignItems: 'center' }}>
      <Box sx={{ width: 40, height: 40, borderRadius: 1, bgcolor: 'primary.main', color: 'primary.contrastText', display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0 }}>
        {icon}
      </Box>
      <Box>
        <Typography variant="body2" sx={{ fontWeight: 'bold', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%' }}>{title}</Typography>
        {desc && <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>{desc}</Typography>}
      </Box>
    </Stack>
    {children}
  </Box>
);

const UPDATE_CHANNELS = [
  { value: 'alpha', labelKey: 'about.channel_alpha' },
  { value: 'beta', labelKey: 'about.channel_beta' },
  { value: 'rc', labelKey: 'about.channel_rc' },
  { value: 'stable', labelKey: 'about.channel_stable' },
];

// 开机自启的注册方式；与后端 normalizeAutoStartMethod 的取值一致。
const AUTO_START_METHODS = [
  { value: 'task' },
  { value: 'service' },
  { value: 'registry' },
];

const DOWNLOAD_SOURCES = [
  { value: 'smart', labelKey: 'settings.download_source.smart' },
  { value: 'direct', labelKey: 'settings.download_source.direct' },
  { value: 'down.mxw.qzz.io', label: 'down.mxw.qzz.io' },
  { value: 'gh-proxy.org', label: 'gh-proxy.org' },
  { value: 'v4.gh-proxy.org', label: 'v4.gh-proxy.org' },
  { value: 'v6.gh-proxy.org', label: 'v6.gh-proxy.org' },
  { value: 'cdn.gh-proxy.org', label: 'cdn.gh-proxy.org' },
  { value: 'axisnow.gh-proxy.org', label: 'axisnow.gh-proxy.org' },
  { value: 'custom', labelKey: 'settings.download_source.custom' },
];

const Settings: React.FC<SettingsProps> = ({ cache, onCacheUpdate, currentThemeId, onThemeChange }) => {
  const { t, language, setLanguage: setI18nLanguage } = useTranslation();
  const { mode, setMode } = useColorScheme();
  const [port, setPort] = useState(String(cache.port ?? ''));
  const [listenAddress, setListenAddress] = useState(String(cache.address ?? '127.0.0.1'));
  const [closeToTray, setCloseToTray] = useState(cache.closeToTray);
  const [autoStart, setAutoStart] = useState(cache.autoStart);
  const [autoStartMethod, setAutoStartMethod] = useState(cache.autoStartMethod);
  const [showMainOnAutoStart, setShowMainOnAutoStart] = useState(cache.showMainOnAutoStart);
  const [autoEnableProxyOnAutoStart, setAutoEnableProxyOnAutoStart] = useState(cache.autoEnableProxyOnAutoStart);
  const [autoEnableSysProxyOnAutoStart, setAutoEnableSysProxyOnAutoStart] = useState(cache.autoEnableSysProxyOnAutoStart);
  const [autoUpdateRules, setAutoUpdateRules] = useState(cache.autoUpdateRules !== false);
  const [cfConfig, setCfConfig] = useState<any>(cache.cfConfig);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [isCheckingHealth, setIsCheckingHealth] = useState(false);
  const [isCertBusy, setIsCertBusy] = useState(false);
  const tunConfig = cache.tunConfig;
  const tunStatus = cache.tunStatus;
  const caStatus = cache.caStatus;
  const installedCerts = cache.installedCerts || [];
  const [ipStats, setIpStats] = useState<any[]>(cache.ipStats || []);
  const [ipPools, setIpPools] = useState<any[]>(cache.ipPools || []);
  const [poolStats, setPoolStats] = useState<Record<string, any[]>>({});
  const [testingPools, setTestingPools] = useState<Record<string, boolean>>({});
  const [activeTab, setActiveTab] = useState(0);
  const [selectedIPs, setSelectedIPs] = useState<Record<string, string[]>>({});
  const [newPoolName, setNewPoolName] = useState('');
  const [newPoolIPs, setNewPoolIPs] = useState('');
  const [newPoolURL, setNewPoolURL] = useState('');
  const [isIpv6Checking, setIsIpv6Checking] = useState(false);
  const ipv6Available = cache.ipv6Available !== false;
  const [defaultPage, setDefaultPageState] = useState<string>(getDefaultPage());
  const [rulesDefaultGroup, setRulesDefaultGroupState] = useState<RulesDefaultGroup>(getRulesDefaultGroup());
  const [updateChannel, setUpdateChannel] = useState<string>(cache.updateChannel || 'stable');
  // 与后端 defaultDownloadSource 一致：未选择过下载源时默认 smart。
  const [downloadSource, setDownloadSource] = useState<string>(cache.downloadSource || 'smart');
  const [customSource, setCustomSource] = useState<string>(cache.customDownloadSource || '');
  const [sourceResults, setSourceResults] = useState<any[]>([]);
  const [measuring, setMeasuring] = useState<boolean>(false);
  const [ifaces, setIfaces] = useState<any[]>([]);
  const [outboundIface, setOutboundIface] = useState<string>('');
  const [outboundExclude, setOutboundExclude] = useState<string[]>([]);
  const [outboundExcludeInput, setOutboundExcludeInput] = useState<string>('');
  const [tunStack, setTunStack] = useState<string>('gvisor');
  const [adapterName, setAdapterName] = useState<string>('');
  const [routeExclude, setRouteExclude] = useState<string>('');

  const loadIfaces = useCallback(async () => {
    try {
      // Desktop-only on Android (Kotlin bridge does not dispatch it) but the
      // TUN config must still load, so degrade the interface list instead of
      // failing the whole Promise.all.
      const [list, cfg] = await Promise.all([
        safePromise(GetNetworkInterfaces(), [] as any[]),
        GetTUNConfig(),
      ]);
      setIfaces(Array.isArray(list) ? list : []);
      const pick = (obj: any, snake: string, pascal: string) => obj?.[snake] ?? obj?.[pascal] ?? '';
      setOutboundIface(String(pick(cfg, 'interface_name', 'InterfaceName') || ''));

      setTunStack(String(pick(cfg, 'stack', 'Stack') || 'gvisor'));
      setAdapterName(String(pick(cfg, 'adapter_name', 'AdapterName') || ''));

      setOutboundExclude(
        Array.isArray(cfg?.exclude_interface)
          ? cfg.exclude_interface
          : Array.isArray(cfg?.ExcludeInterfaces)
            ? cfg.ExcludeInterfaces
            : []
      );
      setOutboundExcludeInput('');

      setRouteExclude(Array.isArray(cfg?.route_exclude_address)
        ? cfg.route_exclude_address.join(',')
        : Array.isArray(cfg?.RouteExcludeAddresses)
          ? cfg.RouteExcludeAddresses.join(',')
          : '');
    } catch {
      /* ignore */
    }
  }, []);

  useEffect(() => {
    loadIfaces();
  }, [loadIfaces]);

  const saveTUNField = useCallback(async (patch: any, successKey?: string) => {
    try {
      const cfg = await GetTUNConfig();
      const merged = { ...(cfg || {}), ...patch };
      await UpdateTUNConfig(merged);
      if (successKey) toast.success(t(successKey));
      await loadIfaces();
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    }
  }, [loadIfaces]);
  
  // MUI 在 Select 菜单关闭后会把焦点交还给触发按钮，导致 InputLabel 一直保持
  // shrink（收缩上移）状态，必须再点一下别处才复位。这里在 onClose 时主动失焦。
  const blurSelectAfterClose = useCallback(() => {
    window.setTimeout(() => {
      const el = document.activeElement;
      if (el instanceof HTMLElement) el.blur();
    }, 0);
  }, []);

  const saveExclude = useCallback(async (values: string[]) => {
    try {
      // The backend expects a comma-separated string, so join the array before sending.
      const excludeStr = values.join(',');
      await SetTUNInterfaceExclude(excludeStr);
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    }
  }, []);

  const measureSources = async () => {
    if (measuring) return;
    setMeasuring(true);
    try {
      const results = await MeasureDownloadSources();
      setSourceResults(Array.isArray(results) ? results : []);
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    } finally {
      setMeasuring(false);
    }
  };

  // Keep the last known stats for a pool when its fetch fails, so a transient
  // proxy restart does not blank out the list.
  const loadPoolStats = useCallback(async (pools: any[]) => {
    const results: { name: string; stats: any[] | null }[] = await Promise.all(
      pools.map(async (pool: any): Promise<{ name: string; stats: any[] | null }> => {
        try {
          const stats = await GetIPPoolStats(pool.name);
          return { name: pool.name, stats: Array.isArray(stats) ? stats : [] };
        } catch {
          return { name: pool.name, stats: null };
        }
      })
    );
    setPoolStats((prev) => {
      const next: Record<string, any[]> = {};
      pools.forEach((pool: any) => { next[pool.name] = prev[pool.name] || []; });
      results.forEach((r) => { if (r.stats) next[r.name] = r.stats; });
      return next;
    });
  }, []);

  // TriggerIPPoolHealthCheck returns before the scan finishes. Poll at a
  // bounded cadence until the stats change, then stop; never leave an interval.
  const pollPoolStats = useCallback(async (name: string, baseline: any[]) => {
    const baselineJson = JSON.stringify(baseline);
    const deadline = Date.now() + 8000;
    while (Date.now() < deadline) {
      await new Promise<void>((resolve) => window.setTimeout(resolve, 500));
      try {
        const stats = await GetIPPoolStats(name);
        const list = Array.isArray(stats) ? stats : [];
        setPoolStats((prev) => ({ ...prev, [name]: list }));
        if (JSON.stringify(list) !== baselineJson) return;
      } catch {
        /* proxy restarting */
      }
    }
  }, []);

  const reloadIPPools = useCallback(async () => {
    try {
      const pools = await GetIPPools();
      const list = Array.isArray(pools) ? pools : [];
      setIpPools(list);
      onCacheUpdate({ ipPools: list });
      await loadPoolStats(list);
    } catch {
      /* ignore */
    }
  }, [onCacheUpdate, loadPoolStats]);

  // Serialize pool mutations against a fresh backend snapshot so stale local
  // state never wipes backend-fetched preferred_ips.
  const poolUpdateQueue = useRef<Promise<void>>(Promise.resolve());
  const updateIPPoolsFromLatest = (mutate: (latest: any[]) => any[]) => {
    const run = poolUpdateQueue.current.then(async () => {
      const pools = await GetIPPools();
      const latest = Array.isArray(pools) ? pools : [];
      await UpdateIPPools(mutate(latest));
    });
    poolUpdateQueue.current = run.catch(() => {});
    return run;
  };

  const handleAddPool = async () => {
    const name = newPoolName.trim().toLowerCase();
    const ips = uniqueIPEntries(newPoolIPs.split(/\r?\n/));
    const url = newPoolURL.trim();
    if (!name || name === 'cloudflare') {
      toast.error(t('common.failed'), t('settings.ip_pools.invalid_name'));
      return;
    }
    // 订阅链接（URL）配置后由后端自动拉取，手动 IP 可留空（issue #239）。
    if (ips.length === 0 && !url) {
      toast.error(t('common.failed'), t('settings.ip_pools.no_ips'));
      return;
    }
    if (ipPools.some((p: any) => p.name === name)) {
      toast.error(t('common.failed'), t('settings.ip_pools.duplicate_name'));
      return;
    }
    try {
      // auto_update 让后端在启动/池过期时自动按订阅链接刷新（issue #239）
      await updateIPPoolsFromLatest((latest) => [...latest, { name, preferred_ips: ips, auto_update: Boolean(url), api_key: '', url }]);
      setNewPoolName('');
      setNewPoolIPs('');
      setNewPoolURL('');
      toast.success(t('settings.ip_pools.added', { name }));
      await reloadIPPools();
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    }
  };

  // 立即按订阅链接拉取一次（issue #239）。
  const handlePoolFetchNow = async (name: string) => {
    try {
      await ForceFetchIPPoolIPs(name);
      toast.success(t('settings.ip_pools.fetched', { name }));
      await reloadIPPools();
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    }
  };

  const handlePoolHealthCheck = async (name: string) => {
    const baseline = poolStats[name] || [];
    setTestingPools((prev) => ({ ...prev, [name]: true }));
    try {
      await TriggerIPPoolHealthCheck(name);
      toast.info(t('settings.ip_pools.test_started', { name }));
      await pollPoolStats(name, baseline);
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    } finally {
      setTestingPools((prev) => ({ ...prev, [name]: false }));
    }
  };

  const toggleIPSelection = (poolName: string, entry: string) => {
    setSelectedIPs((prev) => {
      const current = prev[poolName] || [];
      const next = current.includes(entry) ? current.filter((value) => value !== entry) : [...current, entry];
      return { ...prev, [poolName]: next };
    });
  };

  const handleDeleteSelectedIPs = async (pool: any) => {
    const selected = selectedIPs[pool.name] || [];
    if (selected.length === 0) return;
    const selectedAddresses = new Set(selected.map((entry: any) => ipEntryAddress(entry)));
    let removedCount = 0;
    try {
      await updateIPPoolsFromLatest((latest) => {
        const target = latest.find((p: any) => p.name === pool.name);
        if (!target) return latest;
        const all = target.preferred_ips || [];
        const remaining = all.filter((entry: any) => !selectedAddresses.has(ipEntryAddress(entry)));
        removedCount = all.length - remaining.length;
        return remaining.length === 0
          ? latest.filter((p: any) => p.name !== pool.name)
          : latest.map((p: any) => (p.name === pool.name ? { ...p, preferred_ips: remaining } : p));
      });
      toast.success(t('settings.ip_pools.delete_selected_done', { name: pool.name, count: removedCount }));
      setSelectedIPs((prev) => ({ ...prev, [pool.name]: [] }));
      await reloadIPPools();
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    }
  };

  // 修改订阅链接：URL 变化即保存并立即拉取一次（issue #239）。
  const handlePoolURLChange = async (pool: any, url: string) => {
    const trimmed = url.trim();
    if (trimmed === String(pool.url || '')) return;
    try {
      await updateIPPoolsFromLatest((latest) => latest.map((p: any) => (
        p.name === pool.name ? { ...p, url: trimmed, auto_update: Boolean(trimmed) } : p
      )));
      toast.success(t('settings.ip_pools.url_saved', { name: pool.name }));
      if (trimmed) {
        try { await ForceFetchIPPoolIPs(pool.name); } catch (err: any) { toast.error(t('common.failed'), String(err)); }
      }
      await reloadIPPools();
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    }
  };

  const handleRemovePool = async (name: string) => {
    try {
      await updateIPPoolsFromLatest((latest) => latest.filter((p: any) => p.name !== name));
      toast.success(t('settings.ip_pools.removed', { name }));
      await reloadIPPools();
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    }
  };

  // 复制健康条目的完整原始配置（host:port#remark），issue #256。
  // 部分 webview 没有 Clipboard API 或会拒绝写入，回退到一次有界的 execCommand 复制。
  const copyStatEntry = async (text: string) => {
    const legacyCopy = (): boolean => {
      const input = document.createElement('textarea');
      input.value = text;
      input.setAttribute('readonly', '');
      input.style.position = 'fixed';
      input.style.top = '-1000px';
      input.style.opacity = '0';
      document.body.appendChild(input);
      try {
        input.select();
        input.setSelectionRange(0, text.length);
        return document.execCommand('copy');
      } finally {
        document.body.removeChild(input);
      }
    };
    let copied = false;
    if (navigator.clipboard?.writeText) {
      try {
        await navigator.clipboard.writeText(text);
        copied = true;
      } catch {
        /* fall through to the bounded fallback */
      }
    }
    if (!copied) copied = legacyCopy();
    if (copied) toast.success(t('settings.ip_pools.copy_success'));
    else toast.error(t('settings.ip_pools.copy_failed'));
  };

  const reloadCriticalData = useCallback(async () => {
    try {
      const [tunCfg, tunState, cf, ca, certs, stats] = await Promise.all([
        GetTUNConfig(), GetTUNStatus(), GetCloudflareConfig(),
        GetCAInstallStatus(), GetInstalledCerts(), GetCloudflareIPStats()
      ]);
      if (cf) setCfConfig(cf);
      if (stats) setIpStats(stats);
      onCacheUpdate({
        tunConfig: tunCfg || cache.tunConfig, tunStatus: tunState || cache.tunStatus,
        cfConfig: cf || cache.cfConfig, caStatus: ca || cache.caStatus,
        installedCerts: certs || cache.installedCerts
      });
    } catch {
      /* ignore */
    }
  }, [cache, onCacheUpdate]);

  useEffect(() => {
    reloadCriticalData();
    reloadIPPools();
    TriggerCFHealthCheck().catch(console.error);
    GetUpdateChannel().then((c) => {
      if (c) {
        setUpdateChannel(c);
        onCacheUpdate({ updateChannel: c });
      }
    }).catch(() => {});
    GetDownloadSource().then((s) => {
      if (s) {
        setDownloadSource(s);
        onCacheUpdate({ downloadSource: s });
      }
    }).catch(() => {});
    GetCustomDownloadSource().then((s) => {
      if (s) {
        setCustomSource(s);
        onCacheUpdate({ customDownloadSource: s });
      }
    }).catch(() => {});
    const ipTimer = setInterval(async () => {
      try {
        const stats = await GetCloudflareIPStats();
        if (stats) setIpStats(stats);
      } catch { /* proxy restarting */ }
    }, 5000);
    return () => clearInterval(ipTimer);
  }, []);

  const handleChannelChange = async (value: string) => {
    const prev = updateChannel;
    setUpdateChannel(value);
    try {
      await SetUpdateChannel(value);
      onCacheUpdate({ updateChannel: value });
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) {
      setUpdateChannel(prev);
      toast.error(t('common.failed'), String(err));
    }
  };

  const handleDownloadSourceChange = async (value: string) => {
    const prev = downloadSource;
    setDownloadSource(value);
    try {
      await SetDownloadSource(value);
      onCacheUpdate({ downloadSource: value });
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) {
      setDownloadSource(prev);
      toast.error(t('common.failed'), String(err));
    }
  };

  const handleCustomSourceSave = async () => {
    const prev = customSource;
    try {
      await SetCustomDownloadSource(customSource.trim());
      onCacheUpdate({ customDownloadSource: customSource.trim() });
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) {
      setCustomSource(prev);
      toast.error(t('common.failed'), String(err));
    }
  };

  const handleSavePort = async () => {
    const parsed = parseInt(port, 10);
    if (!port || Number.isNaN(parsed) || parsed < 1 || parsed > 65535) {
      setPort(String(cache.port ?? ''));
      toast.error(t('common.failed'), t('settings.notifications.port_invalid'));
      return;
    }
    try {
      await SetListenPort(parsed);
      onCacheUpdate({ port: parsed });
      toast.success(t('settings.notifications.updated'), `${t('settings.port_label')} ${parsed}`);
    } catch (err: any) {
      setPort(String(cache.port ?? ''));
      toast.error(t('common.failed'), String(err));
    }
  };

  // 空串合法（重置为默认 127.0.0.1）；IPv4 逐段校验，IPv6 做结构预检，
  // 权威校验在后端 net.ParseIP。
  const isValidListenAddress = (addr: string): boolean => {
    const v = addr.trim();
    if (!v) return true;
    if (!v.includes(':')) {
      const parts = v.split('.');
      if (parts.length !== 4) return false;
      return parts.every((p) => /^\d{1,3}$/.test(p) && Number(p) <= 255);
    }
    if (!/^[0-9a-fA-F:]+$/.test(v)) return false;
    return v.replace(/::/g, ':').split(':').every((p) => /^[0-9a-fA-F]{0,4}$/.test(p));
  };

  const handleSaveListenAddress = async () => {
    const addr = listenAddress.trim();
    if (!isValidListenAddress(addr)) {
      toast.error(t('common.failed'), t('settings.notifications.address_invalid'));
      return;
    }
    try {
      await SetListenAddress(addr);
      const effective = addr || '127.0.0.1';
      setListenAddress(effective);
      onCacheUpdate({ address: effective });
      toast.success(t('settings.notifications.updated'), `${t('settings.listen_address_label')} ${effective}`);
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    }
  };

  const handleToggleTray = async (val: boolean) => {
    setCloseToTray(val);
    try {
      await SetCloseToTray(val);
      onCacheUpdate({ closeToTray: val });
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) { setCloseToTray(!val); toast.error(t('common.failed'), String(err)); }
  };

  const handleToggleAutoStart = async (val: boolean) => {
    setAutoStart(val);
    try {
      await SetAutoStart(val);
      onCacheUpdate({ autoStart: val });
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) { setAutoStart(!val); toast.error(t('common.failed'), String(err)); }
  };

  const handleSetAutoStartMethod = async (val: string) => {
    const prev = autoStartMethod;
    setAutoStartMethod(val);
    try {
      await SetAutoStartMethod(val);
      onCacheUpdate({ autoStartMethod: val });
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) { setAutoStartMethod(prev); toast.error(t('common.failed'), String(err)); }
  };

  const handleToggleAutoEnableProxyOnAutoStart = async (val: boolean) => {
    setAutoEnableProxyOnAutoStart(val);
    try {
      await SetAutoEnableProxyOnAutoStart(val);
      onCacheUpdate({ autoEnableProxyOnAutoStart: val });
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) { setAutoEnableProxyOnAutoStart(!val); toast.error(t('common.failed'), String(err)); }
  };

  const handleToggleAutoEnableSysProxyOnAutoStart = async (val: boolean) => {
    setAutoEnableSysProxyOnAutoStart(val);
    try {
      await SetAutoEnableSysProxyOnAutoStart(val);
      onCacheUpdate({ autoEnableSysProxyOnAutoStart: val });
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) { setAutoEnableSysProxyOnAutoStart(!val); toast.error(t('common.failed'), String(err)); }
  };

  const handleToggleAutoUpdateRules = async (val: boolean) => {
    setAutoUpdateRules(val);
    try {
      await SetAutoUpdateRules(val);
      onCacheUpdate({ autoUpdateRules: val });
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) { setAutoUpdateRules(!val); toast.error(t('common.failed'), String(err)); }
  };

  const handleToggleShowMainWindowOnAutoStart = async (val: boolean) => {
    setShowMainOnAutoStart(val);
    try {
      await SetShowMainWindowOnAutoStart(val);
      onCacheUpdate({ showMainOnAutoStart: val });
      toast.success(t('settings.notifications.updated'));
    } catch (err: any) { setShowMainOnAutoStart(!val); toast.error(t('common.failed'), String(err)); }
  };

  const handleLanguageChange = async (lang: string) => {
    try {
      await SetLanguage(lang);
      setI18nLanguage(lang as any);
      onCacheUpdate({ language: lang });
      toast.success(t('common.success'));
    } catch (err: any) { toast.error(t('common.failed'), String(err)); }
  };

  const handleFetchIPs = async () => {
    setIsRefreshing(true);
    try {
      await ForceFetchCloudflareIPs();
      await reloadCriticalData();
      toast.success(t('settings.cf_pool.fetch_now'));
    } catch (err: any) { toast.error(t('common.failed'), String(err?.message || err));
    } finally { setIsRefreshing(false); }
  };

  const handleRefreshIPv6 = async () => {
    setIsIpv6Checking(true);
    try {
      const available = await RefreshIPv6Check();
      onCacheUpdate({ ipv6Available: available === true });
      toast[available ? 'success' : 'error'](available ? t('network.ipv6_ok') : t('network.ipv6_disabled_title'), available ? t('network.ipv6_ok_desc') : t('network.ipv6_disabled_desc'));
    } catch (err: any) { toast.error(t('common.failed'), String(err));
    } finally { setIsIpv6Checking(false); }
  };

  const handleHealthCheck = async () => {
    setIsCheckingHealth(true);
    try {
      await TriggerCFHealthCheck();
      await reloadCriticalData();
      window.setTimeout(() => { void reloadCriticalData(); }, 1200);
      window.setTimeout(() => { void reloadCriticalData(); }, 3000);
      toast.info(t('common.loading'));
    } catch (err: any) { toast.error(t('common.failed'), String(err));
    } finally { window.setTimeout(() => setIsCheckingHealth(false), 1200); }
  };

  const handleRegenerateCert = async () => {
    setIsCertBusy(true);
    try {
      await RegenerateCert();
      await reloadCriticalData();
      toast.success(t('settings.ca_management.reset_success'));
    } catch (err: any) { toast.error(t('common.failed'), String(err));
    } finally { setIsCertBusy(false); }
  };

  const handleUninstallCert = async (token: string) => {
    if (!token) return;
    setIsCertBusy(true);
    try {
      await UninstallCert(token);
      await reloadCriticalData();
      toast.success(t('common.success'));
    } catch (err: any) { toast.error(t('common.failed'), String(err));
    } finally { setIsCertBusy(false); }
  };

  const [logFiles, setLogFiles] = useState<any[]>([]);
  const [isCleaningLogs, setIsCleaningLogs] = useState(false);

  const loadLogFiles = useCallback(async () => {
    try {
      const files = await GetLogFiles();
      setLogFiles(files || []);
    } catch { /* ignore */ }
  }, []);

  useEffect(() => { void loadLogFiles(); }, [loadLogFiles]);

  const handleViewLog = (name: string) => { OpenLogFile(name); };

  const handleCleanLogs = async () => {
    setIsCleaningLogs(true);
    try {
      const removed = await CleanOldLogs();
      await loadLogFiles();
      toast.success(t('settings.logs.clean_done', { count: removed ?? 0 }));
    } catch (err: any) { toast.error(t('common.failed'), String(err));
    } finally { setIsCleaningLogs(false); }
  };

  const fmtLogDate = (name: string) => name.replace(/\.log$/i, '').replace('_', ' ');
  const fmtLogSize = (bytes: number) =>
    bytes >= 1024 * 1024 ? `${(bytes / 1024 / 1024).toFixed(1)} MB`
      : bytes >= 1024 ? `${(bytes / 1024).toFixed(0)} KB`
        : `${bytes} B`;

  const bgColor = 'action.hover';

  const channelKey = 'settings.update_channel.' + updateChannel;
  const channelDesc = t(channelKey) === channelKey ? t('settings.update_channel.stable') : t(channelKey);

  // 动态 key 缺失守卫：未知值回退到通用描述，避免渲染原始 key。
  const methodDescKey = `settings.auto_start_method.${autoStartMethod}.desc`;
  const autoStartMethodDesc = t(methodDescKey) === methodDescKey ? t('settings.auto_start_method.desc') : t(methodDescKey);

  // Render a single network interface option; shared by the outbound iface and exclude iface lists.
  const renderInterfaceOption = (nic: any) => (
    <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, width: '100%' }}>
      <span>{nic.name}</span>
      <Typography variant="caption" color={nic.physical ? 'success.main' : 'text.secondary'}>
        {nic.physical ? t('settings.tun.outbound_iface.physical') : t('settings.tun.outbound_iface.virtual')}
      </Typography>
      {nic.default_route && (
        <Typography variant="caption" color="primary.main">
          {t('settings.tun.outbound_iface.default_route')}
        </Typography>
      )}
      {nic.current_outbound && (
        <Typography variant="caption" color="warning.main">
          {t('settings.tun.outbound_iface.in_use')}
        </Typography>
      )}
    </Box>
  );

  return (
    <Box sx={{ flexGrow: 1, minHeight: 0, width: '100%', display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
      <Box sx={{ pt: 4, flexShrink: 0, display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: { xs: 'flex-start', sm: 'flex-end' }, gap: 2, mb: 6 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
          <Box sx={{ p: 1.25, borderRadius: 1.5, border: 1, color: 'primary.main', bgcolor: (theme) => alpha(theme.palette.primary.main, 0.1), borderColor: (theme) => alpha(theme.palette.primary.main, 0.1), display: 'flex' }}>
            <SettingsIcon size={20} />
          </Box>
          <Typography variant="h5" sx={{ fontWeight: 700, letterSpacing: '-0.02em' }}>
            {t('settings.title')}
          </Typography>
        </Box>
      </Box>

      <Tabs
        value={activeTab}
        onChange={(_: React.SyntheticEvent, value: number) => setActiveTab(value)}
        variant="fullWidth"
        aria-label={t('settings.title')}
        sx={{ flexShrink: 0, borderBottom: 1, borderColor: 'divider' }}
      >
        <Tab label={t('settings.tabs.main')} />
        <Tab label={t('settings.tabs.ip_pools')} />
      </Tabs>

      <Box sx={{ flexGrow: 1, minHeight: 0, overflowY: 'auto', overflowX: 'hidden', width: '100%', pb: 6 }}>
      <Grid container spacing={3}>
      {activeTab === 0 && (<>
        <Grid size={{ xs: 12, lg: 6 }}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            <SectionHeader icon={<Anchor size={18} />} label={t('settings.tabs.general')} />

            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
              <SettingRowInline icon={<Monitor size={18} />} title={t('settings.port_title')} desc={t('settings.port_desc')}>
                <Stack direction="row" spacing={1.5} sx={{ alignItems: 'center' }}>
                  <TextField
                    label={t('settings.port_label')}
                    type="text"
                    size="small"
                    value={port}
                    onChange={(e) => setPort(e.target.value.replace(/\D/g, '').slice(0, 5))}
                    sx={{ width: 120, '& input': { fontSize: '0.875rem', textAlign: 'center' } }}
                  />
                  <Button size="small" variant="contained" color="primary" onClick={handleSavePort}>
                    {t('common.apply')}
                  </Button>
                </Stack>
              </SettingRowInline>

              <SettingRowInline icon={<Wifi size={18} />} title={t('settings.listen_address_title')} desc={t('settings.listen_address_desc')}>
                <Stack direction="row" spacing={1.5} sx={{ alignItems: 'center' }}>
                  <TextField
                    label={t('settings.listen_address_label')}
                    type="text"
                    size="small"
                    value={listenAddress}
                    onChange={(e) => setListenAddress(e.target.value.trim())}
                    sx={{ width: 180, '& input': { fontSize: '0.875rem', textAlign: 'center' } }}
                  />
                  <Button size="small" variant="contained" color="primary" onClick={handleSaveListenAddress}>
                    {t('common.apply')}
                  </Button>
                </Stack>
              </SettingRowInline>

              {/* Tray minimize is a desktop-only feature. */}
              {!isAndroid && (
              <SettingRowInline title={t('settings.min_to_tray.title')} desc={t('settings.min_to_tray.desc')} icon={<BellRing size={18} />}>
                <FormControlLabel
                  control={
                    <Switch checked={closeToTray} onChange={(e) => handleToggleTray(e.target.checked)} />
                  }
                  label={t('settings.min_to_tray.title')}
                  sx={{ gap: 1, marginLeft: 0, marginRight: 0 }}
                />
              </SettingRowInline>
              )}

              <SettingRowInline title={t('settings.tutorial.title')} desc={t('settings.tutorial.desc')} icon={<RefreshCcw size={18} />}>
                <Button size="small" variant="outlined" color="primary" onClick={() => window.dispatchEvent(new CustomEvent('app:restart-tutorial'))}>
                  {t('settings.tutorial.replay')}
                </Button>
              </SettingRowInline>

              <SettingRowInline title={t('settings.language.title')} desc={t('settings.language.desc')} icon={<Globe size={18} />}>
                <Stack direction="row" spacing={0.5} sx={{ alignItems: 'center', bgcolor: bgColor, border: 1, borderColor: 'divider', borderRadius: 2, p: 0.5 }} role="radiogroup" aria-label={t('settings.select_language')}>
                  {(['zh', 'en', 'ru'] as const).map((lang) => (
                    <Box
                      key={lang}
                      component="button"
                      type="button"
                      sx={{
                        px: 1.5,
                        py: 0.5,
                        fontSize: '0.75rem',
                        fontWeight: 'bold',
                        borderRadius: 1,
                        border: 'none',
                        cursor: 'pointer',
                        color: language === lang ? '#fff' : 'text.secondary',
                        bgcolor: language === lang ? 'primary.main' : 'transparent',
                        '&:hover': { color: 'text.primary' },
                      }}
                      onClick={() => handleLanguageChange(lang)}
                      role="radio"
                      aria-checked={language === lang}
                    >
                      {lang === 'zh' ? '中文' : lang === 'en' ? 'English' : 'Русский'}
                    </Box>
                  ))}
                </Stack>
              </SettingRowInline>

              <SettingRowInline title={t('settings.appearance.title')} desc={t('settings.appearance.desc')} icon={mode === 'light' ? <Sun size={18} /> : <Moon size={18} />}>
                <Stack direction="row" spacing={0.5} sx={{ alignItems: 'center', bgcolor: bgColor, border: 1, borderColor: 'divider', borderRadius: 2, p: 0.5 }} role="radiogroup" aria-label={t('settings.select_theme')}>
                  <Box
                    component="button"
                    type="button"
                    sx={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 0.25,
                      px: 1.5,
                      py: 0.75,
                      fontSize: '0.75rem',
                      fontWeight: 'bold',
                      borderRadius: 1,
                      border: 'none',
                      cursor: 'pointer',
                      color: mode === 'light' ? '#fff' : 'text.secondary',
                      bgcolor: mode === 'light' ? 'primary.main' : 'transparent',
                      '&:hover': { color: 'text.primary' },
                    }}
                    onClick={() => { setMode('light'); SetAppearanceMode('light').catch(() => {}); }}
                    role="radio"
                    aria-checked={mode === 'light'}
                  >
                    <Sun size={14} />
                    {t('settings.appearance.light')}
                  </Box>
                  <Box
                    component="button"
                    type="button"
                    sx={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 0.25,
                      px: 1.5,
                      py: 0.75,
                      fontSize: '0.75rem',
                      fontWeight: 'bold',
                      borderRadius: 1,
                      border: 'none',
                      cursor: 'pointer',
                      color: mode === 'dark' ? '#fff' : 'text.secondary',
                      bgcolor: mode === 'dark' ? 'primary.main' : 'transparent',
                      '&:hover': { color: 'text.primary' },
                    }}
                    onClick={() => { setMode('dark'); SetAppearanceMode('dark').catch(() => {}); }}
                    role="radio"
                    aria-checked={mode === 'dark'}
                  >
                    <Moon size={14} />
                    {t('settings.appearance.dark')}
                  </Box>
                  <Box
                    component="button"
                    type="button"
                    sx={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 0.25,
                      px: 1.5,
                      py: 0.75,
                      fontSize: '0.75rem',
                      fontWeight: 'bold',
                      borderRadius: 1,
                      border: 'none',
                      cursor: 'pointer',
                      color: mode === 'system' ? '#fff' : 'text.secondary',
                      bgcolor: mode === 'system' ? 'primary.main' : 'transparent',
                      '&:hover': { color: 'text.primary' },
                    }}
                    onClick={() => { setMode('system'); SetAppearanceMode('system').catch(() => {}); }}
                    role="radio"
                    aria-checked={mode === 'system'}
                  >
                    <Monitor size={14} />
                    {t('settings.appearance.system')}
                  </Box>
                </Stack>
              </SettingRowInline>

              <SettingRowInline title={t('settings.theme.label')} desc={t('settings.theme.desc')} icon={<Monitor size={18} />}>
                <Box sx={{ width: 220, flexShrink: 0 }}>
                  <FormControl fullWidth size="small">
                    <InputLabel id="theme-select-label">{t('settings.theme.label')}</InputLabel>
                    <Select
                      labelId="theme-select-label"
                      id="theme-select"
                      value={currentThemeId}
                      label={t('settings.theme.label')}
                      onChange={(e) => onThemeChange(e.target.value)}
                    >
                      {availableThemes.map((th) => (
                        <MenuItem key={th.id} value={th.id}>
                          {t(th.nameKey)}
                        </MenuItem>
                      ))}
                    </Select>
                  </FormControl>
                </Box>
              </SettingRowInline>

              <SettingRowInline title={t('settings.default_page.title')} desc={t('settings.default_page.desc')} icon={<Monitor size={18} />}>
                <Box sx={{ width: 220, flexShrink: 0 }}>
                  <FormControl fullWidth size="small">
                    <InputLabel id="default-page-label">{t('settings.default_page.title')}</InputLabel>
                    <Select
                      labelId="default-page-label"
                      id="default-page-select"
                      value={defaultPage}
                      label={t('settings.default_page.title')}
                      onChange={(e) => {
                        const value = e.target.value;
                        setDefaultPageState(value);
                        setDefaultPage(value);
                      }}
                    >
                      {DEFAULT_PAGE_OPTIONS.map((option) => {
                        const translated = t(option.labelKey);
                        return (
                          <MenuItem key={option.path} value={option.path}>
                            {translated !== option.labelKey ? translated : option.path}
                          </MenuItem>
                        );
                      })}
                    </Select>
                  </FormControl>
                </Box>
              </SettingRowInline>

              <SettingRowInline title={t('settings.rules_default_group.title')} desc={t('settings.rules_default_group.desc')} icon={<ShieldAlert size={18} />}>
                <Box sx={{ width: 220, flexShrink: 0 }}>
                  <FormControl fullWidth size="small">
                    <InputLabel id="rules-default-group-label">{t('settings.rules_default_group.title')}</InputLabel>
                    <Select
                      labelId="rules-default-group-label"
                      id="rules-default-group-select"
                      value={rulesDefaultGroup}
                      label={t('settings.rules_default_group.title')}
                      onChange={(e) => {
                        const value = e.target.value as RulesDefaultGroup;
                        setRulesDefaultGroupState(value);
                        setRulesDefaultGroup(value);
                        clearViewState('/rules');
                      }}
                    >
                      {RULES_DEFAULT_GROUP_OPTIONS.map((group) => {
                        const translated = t(`rules.source_${group}`);
                        return (
                          <MenuItem key={group} value={group}>
                            {translated !== `rules.source_${group}` ? translated : group}
                          </MenuItem>
                        );
                      })}
                    </Select>
                  </FormControl>
                </Box>
              </SettingRowInline>

              {/* Update channel: desktop-only; Android ships the stable
                  GitHub APK release (no channel picker). */}
              {!isAndroid && (
              <SettingRowInline title={t('settings.update_channel.title')} desc={channelDesc} icon={<Download size={18} />}>
                <Box sx={{ width: 240, flexShrink: 0 }}>
                  <FormControl fullWidth size="small">
                    <InputLabel id="update-channel-label">{t('settings.update_channel.title')}</InputLabel>
                    <Select
                      labelId="update-channel-label"
                      id="update-channel-select"
                      value={updateChannel}
                      label={t('settings.update_channel.title')}
                      onChange={(e) => handleChannelChange(e.target.value)}
                    >
                      {UPDATE_CHANNELS.map((ch) => {
                        const translated = t(ch.labelKey);
                        return (
                          <MenuItem key={ch.value} value={ch.value}>
                            {translated !== ch.labelKey ? translated : ch.value}
                          </MenuItem>
                        );
                      })}
                    </Select>
                  </FormControl>
                </Box>
              </SettingRowInline>
              )}

              {/* Download source: shared — the Android in-app updater
                  downloads the release APK through it too. Measure is
                  desktop-only (the Kotlin bridge does not dispatch it). */}
              <SettingRowInline title={t('settings.download_source.title')} desc={t('settings.download_source.desc')} icon={<Globe size={18} />}>
                <Box sx={{ width: 320, flexShrink: 0 }}>
                  <FormControl fullWidth size="small">
                    <InputLabel id="download-source-label">{t('settings.download_source.title')}</InputLabel>
                    <Select
                      labelId="download-source-label"
                      id="download-source-select"
                      value={downloadSource}
                      label={t('settings.download_source.title')}
                      onChange={(e) => handleDownloadSourceChange(e.target.value)}
                    >
                      {DOWNLOAD_SOURCES.map((src) => {
                        let label = src.value;
                        if (src.label) {
                          label = src.label;
                        } else if (src.labelKey) {
                          const translated = t(src.labelKey);
                          if (translated !== src.labelKey) label = translated;
                        }
                        return (
                          <MenuItem key={src.value} value={src.value}>
                            {label}
                          </MenuItem>
                        );
                      })}
                    </Select>
                  </FormControl>
                  {downloadSource === 'custom' && (
                    <TextField
                      size="small"
                      fullWidth
                      sx={{ mt: 1 }}
                      placeholder={t('settings.download_source.custom_placeholder')}
                      value={customSource}
                      onChange={(e) => setCustomSource(e.target.value)}
                      onBlur={handleCustomSourceSave}
                    />
                  )}
                  {!isAndroid && (
                    <>
                      <Button size="small" sx={{ mt: 1 }} startIcon={<Activity size={14} />} onClick={measureSources} disabled={measuring}>
                        {measuring ? t('settings.download_source.measuring') : t('settings.download_source.measure')}
                      </Button>
                      {sourceResults.length > 0 && (
                        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5, mt: 1 }}>
                          {sourceResults.map((r) => (
                            <Box
                              key={r.name}
                              component="span"
                              sx={{
                                px: 0.75, py: 0.25, borderRadius: '999px', fontSize: '0.6875rem',
                                bgcolor: (theme) => alpha(theme.palette[r.ok ? 'success' : 'error'].main, 0.12),
                                color: r.ok ? 'success.main' : 'error.main',
                              }}
                            >
                              {r.name} {r.ok ? `${r.latency_ms}ms` : t('settings.download_source.unreachable')}
                            </Box>
                          ))}
                        </Box>
                      )}
                    </>
                  )}
                 </Box>
               </SettingRowInline>
              <SettingRowInline title={t('settings.auto_update_rules.title')} desc={t('settings.auto_update_rules.desc')} icon={<RefreshCcw size={18} />}>
                <FormControlLabel
                  control={<Switch checked={autoUpdateRules} onChange={(e) => handleToggleAutoUpdateRules(e.target.checked)} />}
                  label={t('settings.auto_update_rules.title')}
                  sx={{ gap: 1, marginLeft: 0, marginRight: 0 }}
                />
              </SettingRowInline>
            </Box>
          </Box>

          <Box data-tut="tun-section" sx={{ display: 'flex', flexDirection: 'column', gap: 1.5, mt: 1.5 }}>
            <SectionHeader icon={<Wifi size={18} />} label={t('settings.tabs.tun')} />

            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
              {/* Outbound interface picker/excludes: desktop-only (physical NIC
                  selection is meaningless on Android and the Kotlin bridge does
                  not dispatch SetTUNInterface/SetTUNInterfaceExclude). */}
              {!isAndroid && (
              <SettingRowInline
                title={t('settings.tun.outbound_iface.title')}
                desc={t('settings.tun.outbound_iface.desc')}
                icon={<Wifi size={18} />}
              >
                <Box sx={{ width: 320, flexShrink: 0 }}>
                  <FormControl fullWidth size="small">
                    <InputLabel id="tun-outbound-iface-label">{t('settings.tun.outbound_iface.title')}</InputLabel>
                    <Select
                      labelId="tun-outbound-iface-label"
                      id="tun-outbound-iface"
                      value={outboundIface}
                      label={t('settings.tun.outbound_iface.title')}
                      onClose={blurSelectAfterClose}
                      onChange={(e) => {
                        const value = String(e.target.value);
                        setOutboundIface(value);
                        SetTUNInterface(value).catch((err: any) => {
                          toast.error(t('common.failed'), String(err));
                        });
                      }}
                    >
                      <MenuItem value="">{t('settings.tun.outbound_iface.auto')}</MenuItem>
                      {ifaces.map((nic) => (
                        <MenuItem key={`${nic.name}-${nic.index}`} value={nic.name}>
                          {renderInterfaceOption(nic)}
                        </MenuItem>
                      ))}
                    </Select>
                  </FormControl>
                  <Autocomplete
                    multiple
                    freeSolo
                    size="small"
                    fullWidth
                    sx={{ mt: 1 }}
                    options={ifaces.map((nic) => nic.name)}
                    value={outboundExclude}
                    inputValue={outboundExcludeInput}
                    onInputChange={(_, newInputValue) => {
                      // Controlled input: keep the text field content in sync so we can handle unsubmitted text on blur.
                      setOutboundExcludeInput(newInputValue);
                    }}
                    onChange={(_, newValue) => {
                      setOutboundExclude(newValue as string[]);
                      // Clear the input after a tag is selected/created.
                      setOutboundExcludeInput('');
                    }}
                    onBlur={() => {
                      const raw = outboundExcludeInput.trim();
                      if (raw) {
                        // Support comma and full-width comma as separators; split into multiple tags at once.
                        const parts = raw.split(/[,，]+/).map((s) => s.trim()).filter(Boolean);
                        const merged = [...outboundExclude];
                        for (const p of parts) {
                          if (!merged.includes(p)) merged.push(p);
                        }
                        if (merged.length !== outboundExclude.length) {
                          setOutboundExclude(merged);
                          setOutboundExcludeInput('');
                          saveExclude(merged);
                          return;
                        }
                      }
                      // No new content; just persist the current tags.
                      saveExclude(outboundExclude);
                    }}
                    // To make Autocomplete match the Select styling: slotProps.popper is the only
                    // channel that can reach the Portal-rendered dropdown whose inline width is
                    // hard-coded by JS. width:max-content overrides that inline width so the menu
                    // grows with its content; the Paper layer must also be overridden or the
                    // white panel will still be narrow.
                    slotProps={{
                      popper: {
                        sx: {
                          width: 'max-content !important',
                          '& .MuiAutocomplete-paper': {
                            width: 'max-content',
                            minWidth: 320,
                          },
                        },
                      },
                    }}
                    renderValue={(value: string[], getItemProps) =>
                      value.map((option: string, index: number) => (
                        <Chip
                          variant="outlined"
                          label={option}
                          size="small"
                          {...getItemProps({ index })}
                        />
                      ))
                    }
                    renderOption={(props, option) => {
                      const nic = ifaces.find((n) => n.name === option);
                      return (
                        <Box component="li" {...props}>
                          {nic ? renderInterfaceOption(nic) : option}
                        </Box>
                      );
                    }}
                    renderInput={(params) => {
                      // Validation for committed tags: must contain no "*" and must exist in the system NIC list.
                      const tagsInvalid = outboundExclude.some(
                        (val) => !val.includes('*') && !ifaces.some((nic) => nic.name === val)
                      );
                      const hasInvalidInput = tagsInvalid;
                      return (
                        <TextField
                          {...params}
                          label={t('settings.tun.outbound_exclude.label')}
                          placeholder={t('settings.tun.outbound_exclude.placeholder')}
                          error={hasInvalidInput}
                          helperText={
                            hasInvalidInput
                              ? t('settings.tun.outbound_exclude.error')
                              : t('settings.tun.outbound_exclude.hint')
                          }
                        />
                      );
                    }}
                  />
                </Box>
              </SettingRowInline>
              )}

              <SettingRowInline
                title={t('settings.tun.stack.title')}
                desc={t('settings.tun.stack.desc')}
                icon={<SettingsIcon size={18} />}
              >
                <Box sx={{ width: 220, flexShrink: 0 }}>
                  <FormControl fullWidth size="small">
                    <InputLabel id="tun-stack-label">{t('settings.tun.stack.title')}</InputLabel>
                    <Select
                      labelId="tun-stack-label"
                      id="tun-stack"
                      value={tunStack}
                      label={t('settings.tun.stack.title')}
                      onClose={blurSelectAfterClose}
                      onChange={(e) => {
                        const value = String(e.target.value);
                        setTunStack(value);
                        saveTUNField({ stack: value });
                      }}
                    >
                      <MenuItem value="gvisor">{t('settings.tun.stack.gvisor')}</MenuItem>
                      <MenuItem value="mixed">{t('settings.tun.stack.mixed')}</MenuItem>
                      <MenuItem value="system">{t('settings.tun.stack.system')}</MenuItem>
                    </Select>
                  </FormControl>
                </Box>
              </SettingRowInline>

              <SettingRowInline
                title={t('settings.tun.adapter_name.title')}
                desc={t('settings.tun.adapter_name.desc')}
                icon={<SettingsIcon size={18} />}
              >
                <Box sx={{ width: 220, flexShrink: 0 }}>
                  <TextField
                    size="small"
                    fullWidth
                    placeholder="SniShaper"
                    value={adapterName}
                    onChange={(e) => setAdapterName(e.target.value)}
                    onBlur={() => saveTUNField({ adapter_name: adapterName.trim() })}
                  />
                </Box>
              </SettingRowInline>

              <SettingRowInline
                title={t('settings.tun.route_exclude.title')}
                desc={t('settings.tun.route_exclude.desc')}
                icon={<Globe size={18} />}
              >
                <Box sx={{ width: 320, flexShrink: 0 }}>
                  <TextField
                    size="small"
                    fullWidth
                    placeholder="192.168.0.0/16,10.0.0.0/8"
                    value={routeExclude}
                    onChange={(e) => setRouteExclude(e.target.value)}
                    onBlur={() => saveTUNField({ route_exclude_address: routeExclude.split(',').map((v) => v.trim()).filter(Boolean) })}
                  />
                </Box>
              </SettingRowInline>
            </Box>
          </Box>

          {/* Autostart (registry/task-scheduler) is Windows-only; Android
              starts via the system launcher / BootCompleted receiver. */}
          {!isAndroid && (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5, mt: 1.5 }}>
            <SectionHeader icon={<Cpu size={18} />} label={t('settings.tabs.startup')} />

            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
              <SettingRowInline title={t('settings.auto_start.title')} desc={t('settings.auto_start.desc')} icon={<Cpu size={18} />}>
                <FormControlLabel
                  control={<Switch checked={autoStart} onChange={(e) => handleToggleAutoStart(e.target.checked)} />}
                  label={t('settings.auto_start.title')}
                  sx={{ gap: 1, marginLeft: 0, marginRight: 0 }}
                />
              </SettingRowInline>
              <SettingRowInline title={t('settings.auto_start_method.title')} desc={autoStartMethodDesc} icon={<Bolt size={18} />}>
                <Box sx={{ width: 240, flexShrink: 0 }}>
                  <FormControl fullWidth size="small">
                    <InputLabel id="auto-start-method-label">{t('settings.auto_start_method.title')}</InputLabel>
                    <Select
                      labelId="auto-start-method-label"
                      id="auto-start-method-select"
                      value={AUTO_START_METHODS.some((m) => m.value === autoStartMethod) ? autoStartMethod : 'task'}
                      label={t('settings.auto_start_method.title')}
                      onChange={(e) => handleSetAutoStartMethod(e.target.value)}
                    >
                      {AUTO_START_METHODS.map((m) => (
                        <MenuItem key={m.value} value={m.value}>
                          {t(`settings.auto_start_method.${m.value}`)}
                        </MenuItem>
                      ))}
                    </Select>
                  </FormControl>
                </Box>
              </SettingRowInline>
              <SettingRowInline title={t('settings.auto_proxy.title')} desc={t('settings.auto_proxy.desc')} icon={<Activity size={18} />}>
                <FormControlLabel
                  control={<Switch checked={autoEnableProxyOnAutoStart} onChange={(e) => handleToggleAutoEnableProxyOnAutoStart(e.target.checked)} />}
                  label={t('settings.auto_proxy.title')}
                  sx={{ gap: 1, marginLeft: 0, marginRight: 0 }}
                />
              </SettingRowInline>
              <SettingRowInline title={t('settings.auto_sysproxy.title')} desc={t('settings.auto_sysproxy.desc')} icon={<Anchor size={18} />}>
                <FormControlLabel
                  control={<Switch checked={autoEnableSysProxyOnAutoStart} onChange={(e) => handleToggleAutoEnableSysProxyOnAutoStart(e.target.checked)} />}
                  label={t('settings.auto_sysproxy.title')}
                  sx={{ gap: 1, marginLeft: 0, marginRight: 0 }}
                />
              </SettingRowInline>
              <SettingRowInline title={t('settings.show_main.title')} desc={t('settings.show_main.desc')} icon={<Monitor size={18} />}>
                <FormControlLabel
                  control={<Switch checked={showMainOnAutoStart} onChange={(e) => handleToggleShowMainWindowOnAutoStart(e.target.checked)} />}
                  label={t('settings.show_main.title')}
                  sx={{ gap: 1, marginLeft: 0, marginRight: 0 }}
                />
               </SettingRowInline>
             </Box>
           </Box>
          )}
         </Grid>

         <Grid size={{ xs: 12, lg: 6 }}>
           <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
             <SectionHeader icon={<ShieldAlert size={18} />} label={t('settings.tabs.security')} />

            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
              <SettingRowInline title={t('settings.ca_management.reset')} desc={t('settings.ca_management.reset_hint')} icon={<RefreshCcw size={18} />}>
                <Button
                  size="small"
                  variant="outlined"
                  startIcon={isCertBusy ? <CircularProgress size={20} /> : null}
                  onClick={handleRegenerateCert}
                >
                  {isCertBusy ? t('ech_form.probing') : t('common.apply')}
                </Button>
              </SettingRowInline>
              <SettingRowInline title={t('settings.ca_management.export')} desc={caStatus?.CertPath || undefined} icon={<FolderOpen size={18} />}>
                <Button
                  size="small"
                  variant="text"
                  startIcon={<FolderOpen size={16} />}
                  onClick={() => OpenCertDir()}
                >
                  {t('common.view')}
                </Button>
              </SettingRowInline>
            </Box>

            <StackedRow data-tut="cert-section" title={t('settings.ca_management.title')} desc={caStatus?.Installed ? t('dashboard.cert_installed') : t('dashboard.cert_not_installed')} icon={<ShieldAlert size={18} />}>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                <Typography variant="body2" sx={{ fontWeight: 'bold', color: caStatus?.Installed ? 'success.main' : 'text.secondary' }}>
                  {caStatus?.Installed ? t('settings.certs_count', { count: installedCerts.length }) : t('common.off')}
                </Typography>
                {installedCerts.length === 0 ? (
                  <Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', py: 2, color: 'text.secondary', opacity: 0.5 }}>
                    <ShieldAlert size={32} />
                    <Typography variant="caption" sx={{ mt: 0.5 }}>{t('proxies.no_ech')}</Typography>
                  </Box>
                ) : (
                  <Box sx={{ mt: 1, maxHeight: 320, overflowY: 'auto' }}>
                    {installedCerts.map((cert: any) => (
                      <Box key={cert.token} sx={{ p: 1, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1.5, border: 1, borderColor: 'divider', borderRadius: 1, bgcolor: 'background.default', mb: 0.5 }}>
                        <Box sx={{ minWidth: 0, flex: 1 }}>
                          <Typography variant="caption" sx={{ fontWeight: 'bold', display: 'block', wordBreak: 'break-all' }}>
                            {cert.subject}
                          </Typography>
                          <Typography variant="caption" sx={{ fontSize: '0.75rem', color: 'text.secondary', display: 'block', wordBreak: 'break-all' }}>
                            {cert.storeLocation} / {cert.storeName} / {cert.thumbprint}
                          </Typography>
                        </Box>
                        <Button
                          size="small"
                          variant="outlined"
                          color="error"
                          disabled={isCertBusy}
                          onClick={() => handleUninstallCert(cert.token)}
                        >
                          <Delete size={16} />
                          {t('common.delete')}
                        </Button>
                      </Box>
                    ))}
                  </Box>
                )}
              </Box>
            </StackedRow>
          </Box>
        </Grid>

        <Grid size={12}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            <SectionHeader icon={<Wifi size={18} />} label={t('network.ipv6_title')}
              action={<Button size="small" variant="text" disabled={isIpv6Checking} onClick={handleRefreshIPv6}>
                {isIpv6Checking ? t('network.ipv6_checking') : t('network.ipv6_refresh')}
              </Button>}
            />

            {ipv6Available ? (
              <Box sx={{ p: 2, bgcolor: mode === 'light' ? 'rgba(34,197,94,0.1)' : 'rgba(34,197,94,0.15)', border: 1, borderColor: mode === 'light' ? 'rgba(34,197,94,0.3)' : 'rgba(34,197,94,0.4)', borderRadius: 2, display: 'flex', alignItems: 'flex-start', gap: 2 }}>
                <Box sx={{ width: 40, height: 40, borderRadius: 1, bgcolor: 'success.main', color: '#fff', display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0 }}>
                  <Wifi size={16} />
                </Box>
                <Box>
                  <Typography variant="body2" sx={{ fontWeight: 'bold', color: 'success.main' }}>
                    {t('network.ipv6_ok')}
                  </Typography>
                  <Typography variant="caption" color="text.secondary" sx={{ lineHeight: 1.5, display: 'block' }}>
                    {t('network.ipv6_ok_desc')}
                  </Typography>
                </Box>
              </Box>
            ) : (
              <Box sx={{ p: 2, bgcolor: mode === 'light' ? 'rgba(239,68,68,0.1)' : 'rgba(239,68,68,0.15)', border: 1, borderColor: mode === 'light' ? 'rgba(239,68,68,0.3)' : 'rgba(239,68,68,0.4)', borderRadius: 2, display: 'flex', alignItems: 'flex-start', gap: 2 }}>
                <Box sx={{ width: 40, height: 40, borderRadius: 1, bgcolor: 'error.main', color: '#fff', display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0 }}>
                  <AlertCircle size={16} />
                </Box>
                <Box>
                  <Typography variant="body2" sx={{ fontWeight: 'bold', color: 'error.main' }}>
                    {t('network.ipv6_disabled_title')}
                  </Typography>
                  <Typography variant="caption" color="text.secondary" sx={{ lineHeight: 1.5, display: 'block' }}>
                    {t('network.ipv6_disabled_desc')}
                  </Typography>
                </Box>
              </Box>
            )}
          </Box>
        </Grid>

      </>)}
      {activeTab === 1 && (<>
        <Grid size={12}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            <SectionHeader icon={<Bolt size={18} />} label={t('rules.form.cf_pool')}
              action={<Button size="small" variant="text" disabled={isCheckingHealth} onClick={handleHealthCheck}>
                {isCheckingHealth ? t('ech_form.probing') : t('dns.test')}
              </Button>}
            />

            <Box sx={{ bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2, overflow: 'hidden' }}>
              <Grid container columns={12} spacing={1}>
                <Grid size={{ xs: 12, md: 2 }}>
                  <Box sx={{ p: 2, borderRight: { md: 1 }, borderColor: 'divider', display: 'flex', flexDirection: 'column', justifyContent: 'center', alignItems: 'center', height: '100%' }}>
                    <Button
                      color="primary"
                      size="small"
                      startIcon={isRefreshing ? <CircularProgress size={20} /> : <Download size={16} />}
                      onClick={handleFetchIPs}
                    >
                      {isRefreshing ? undefined : t('settings.cf_pool.fetch_now')}
                    </Button>
                  </Box>
                </Grid>
                <Grid size={{ xs: 12, md: 10 }}>
                  <Box sx={{ p: 2 }}>
                    <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1, px: 1 }}>
                      <Typography variant="caption" sx={{ fontWeight: 'bold', textTransform: 'uppercase', color: 'text.secondary', letterSpacing: '0.05em' }}>
                        {t('settings.ip_pool', { count: ipStats.length })}
                      </Typography>
                      <Bolt size={16} color="warning.main" />
                    </Box>
                    <Grid container columns={{ xs: 1, sm: 2 }} spacing={1} sx={{ maxHeight: 400, overflowY: 'auto', px: 1, pb: 2 }}>
                      {ipStats.length === 0 ? (
                        <Grid size={12}>
                          <Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', py: 2, color: 'text.secondary', opacity: 0.5 }}>
                            <AlertCircle size={32} />
                            <Typography variant="caption" sx={{ mt: 0.5 }}>{t('rules.form.no_domains')}</Typography>
                          </Box>
                        </Grid>
                      ) : (
                        ipStats.map((ip: any, i: number) => {
                          const latency = parseLatencyMs(ip.latency);
                          const ok = latency > 0;
                          return (
                            <Grid key={i} size={{ xs: 12, sm: 6 }}>
                              <Box sx={{ p: 1, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1.5, border: 1, borderColor: 'divider', borderRadius: 1, bgcolor: 'background.default', '&:hover': { borderColor: 'primary.main' }, transition: 'all 0.15s' }}>
                                <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', minWidth: 0 }}>
                                  <Box sx={{ width: 8, height: 8, borderRadius: '50%', flexShrink: 0, bgcolor: ok ? 'success.main' : 'error.main', boxShadow: ok ? '0 0 8px rgba(34,197,94,0.5)' : undefined }} />
                                  <Typography variant="caption" sx={{ fontWeight: 'bold', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                                    {ip.ip}
                                  </Typography>
                                </Box>
                                <Typography variant="caption" sx={{ fontWeight: 'bold', color: ok && latency < 200 ? 'success.main' : 'warning.main' }}>
                                  {ip.latency ? `${Math.round(latency)}ms` : '---'}
                                </Typography>
                              </Box>
                            </Grid>
                          );
                        })
                      )}
                    </Grid>
                  </Box>
                </Grid>
              </Grid>
            </Box>
          </Box>
        </Grid>

        <Grid size={12}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            <SectionHeader icon={<Globe size={18} />} label={t('settings.ip_pools.title')}
              action={<Typography variant="caption" sx={{ color: 'text.secondary', px: 1 }}>{t('settings.ip_pools.subtitle')}</Typography>}
            />

            <Box sx={{ p: 2, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
              {ipPools.length === 0 && (
                <Typography variant="caption" sx={{ color: 'text.secondary', px: 1, py: 0.5 }}>
                  {t('settings.ip_pools.empty')}
                </Typography>
              )}
              {ipPools.map((pool: any) => {
                const selected = selectedIPs[pool.name] || [];
                return (
                <Box key={pool.name} sx={{ p: 1.5, border: 1, borderColor: 'divider', borderRadius: 1, bgcolor: 'background.default', display: 'flex', flexDirection: 'column', gap: 1 }}>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
                    <Globe size={14} />
                    <Box sx={{ minWidth: 0, flexGrow: 1 }}>
                      <Typography variant="caption" sx={{ fontWeight: 'bold', display: 'block', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                        {pool.name}
                      </Typography>
                      <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary' }}>
                        {t('settings.ip_pools.ip_count', { count: uniqueIPEntries(pool.preferred_ips).length })}
                      </Typography>
                    </Box>
                    {pool.url && (
                      <Button size="small" variant="text" onClick={() => handlePoolFetchNow(pool.name)}>
                        {t('settings.ip_pools.fetch_now')}
                      </Button>
                    )}
                    <Button size="small" variant="text" disabled={Boolean(testingPools[pool.name])}
                      aria-label={t('settings.ip_pools.test_aria', { name: pool.name })}
                      onClick={() => handlePoolHealthCheck(pool.name)}>
                      {testingPools[pool.name] ? t('settings.ip_pools.testing') : t('settings.ip_pools.test')}
                    </Button>
                    <Button size="small" variant="text" disabled={selected.length === 0}
                      aria-label={t('settings.ip_pools.copy_selected_aria', { name: pool.name })}
                      onClick={() => void copyStatEntry(selected.join('\n'))}>
                      {t('settings.ip_pools.copy_selected')}
                    </Button>
                    <Button size="small" variant="text" color="error" disabled={selected.length === 0}
                      aria-label={t('settings.ip_pools.delete_selected_aria', { name: pool.name })}
                      onClick={() => void handleDeleteSelectedIPs(pool)}>
                      {t('settings.ip_pools.delete_selected')}
                    </Button>
                    <Button size="small" variant="text" color="error" onClick={() => handleRemovePool(pool.name)}>
                      {t('common.delete')}
                    </Button>
                  </Box>
                  <TextField size="small" fullWidth
                    label={t('settings.ip_pools.url_label')} placeholder="https://bestcf.pages.dev/cfyes/ipv6.txt"
                    defaultValue={String(pool.url || '')}
                    key={`${pool.name}:${String(pool.url || '')}`}
                    slotProps={{ input: { onBlur: (e: any) => void handlePoolURLChange(pool, e.target.value) } }} />
                  {(poolStats[pool.name] || []).length === 0 ? (
                    <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary', px: 1 }}>
                      {t('settings.ip_pools.stats_empty')}
                    </Typography>
                  ) : (
                    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
                      <Typography variant="caption" sx={{ fontSize: 10, fontWeight: 'bold', color: 'text.secondary', px: 1 }}>
                        {t('settings.ip_pools.stats_title')}
                      </Typography>
                      {poolStats[pool.name].map((stat: any, idx: number) => {
                        const address = String(stat.ip || '').split('#')[0].trim();
                        const matched = (pool.preferred_ips || []).find((entry: any) => String(entry).split('#')[0].trim() === address);
                        const rawEntry = matched ? String(matched) : address;
                        const remark = matched ? String(matched).split('#').slice(1).join('#').trim() : '';
                        const latency = parseLatencyMs(stat.latency);
                        const failures = Number(stat.failures || 0);
                        const ok = latency > 0 && failures === 0;
                        return (
                          <Box key={`${address}-${idx}`} sx={{ display: 'flex', alignItems: 'center', gap: 1, px: 1, py: 0.5, border: 1, borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }}>
                            <Checkbox size="small" checked={selected.includes(rawEntry)}
                              aria-label={t('settings.ip_pools.select_aria', { address })}
                              onChange={() => toggleIPSelection(pool.name, rawEntry)} />
                            <Typography variant="caption" sx={{ fontSize: 10, fontWeight: 'bold', color: 'text.secondary', width: 18, flexShrink: 0 }}>
                              {idx + 1}
                            </Typography>
                            <Typography variant="caption" sx={{ fontSize: 11, fontWeight: 'bold', minWidth: 0, flexGrow: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                              {address}
                            </Typography>
                            {remark && (
                              <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary', maxWidth: '35%', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                                {remark}
                              </Typography>
                            )}
                            {failures > 0 && (
                              <Typography variant="caption" sx={{ fontSize: 10, color: 'error.main', flexShrink: 0 }}>
                                {t('settings.ip_pools.failures', { count: failures })}
                              </Typography>
                            )}
                            <Chip size="small" variant="outlined" color={ok ? 'success' : 'error'}
                              label={stat.latency ? `${Math.round(latency)}ms` : '---'}
                              sx={{ height: 20, fontSize: 10, flexShrink: 0 }} />
                          </Box>
                        );
                      })}
                    </Box>
                  )}
                </Box>
                );
              })}

              <Divider />
              <Grid container columns={12} spacing={1}>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <TextField size="small" fullWidth label={t('settings.ip_pools.name_label')} placeholder="cloudfront"
                    value={newPoolName} onChange={(e) => setNewPoolName(e.target.value)} />
                </Grid>
                <Grid size={{ xs: 12, sm: 8 }}>
                  <TextField size="small" fullWidth multiline minRows={3} maxRows={6}
                    label={t('settings.ip_pools.ips_label')} placeholder={t('settings.ip_pools.ips_placeholder')}
                    value={newPoolIPs} onChange={(e) => setNewPoolIPs(e.target.value)} />
                </Grid>
                <Grid size={{ xs: 12, sm: 10 }}>
                  <TextField size="small" fullWidth
                    label={t('settings.ip_pools.url_label')} placeholder="https://bestcf.pages.dev/cfyes/ipv6.txt"
                    value={newPoolURL} onChange={(e) => setNewPoolURL(e.target.value)} />
                </Grid>
                <Grid size={{ xs: 12, sm: 2 }} sx={{ display: 'flex', alignItems: 'center' }}>
                  <Button size="small" variant="outlined" fullWidth disabled={!newPoolName.trim() || (!newPoolIPs.trim() && !newPoolURL.trim())} onClick={handleAddPool}>
                    {t('settings.ip_pools.add')}
                  </Button>
                </Grid>
              </Grid>
            </Box>
          </Box>
        </Grid>

      </>)}
      {activeTab === 0 && (<>
        {/* Log file browser: desktop-only (Android exposes logs in-app via the
            Logs page, not the on-disk folder). */}
        {!isAndroid && (
        <Grid size={12}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            <SectionHeader icon={<FileText size={18} />} label={t('settings.tabs.logs')}
              action={<Button size="small" variant="outlined" disabled={isCleaningLogs} onClick={handleCleanLogs}>
                <Box sx={{ display: 'flex', gap: 0.5, alignItems: 'center' }}>
                  <Delete size={16} />
                  {t('settings.logs.clean')}
                </Box>
              </Button>}
            />

            <StackedRow title={t('settings.logs.title')} desc={t('settings.logs.desc')} icon={<FileText size={18} />}>
              {logFiles.length === 0 ? (
                <Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', py: 2, color: 'text.secondary', opacity: 0.5 }}>
                  <FileText size={32} />
                  <Typography variant="caption" sx={{ mt: 0.5 }}>{t('settings.logs.empty')}</Typography>
                </Box>
              ) : (
                <Box sx={{ mt: 1, maxHeight: 360, overflowY: 'auto' }}>
                  {logFiles.map((f: any, i: number) => (
                    <Box key={f.name} sx={{ p: 1, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1.5, border: 1, borderColor: 'divider', borderRadius: 1, bgcolor: 'background.default', mb: 0.5 }}>
                      <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', fontSize: '0.75rem', fontWeight: 'bold', wordBreak: 'break-all', minWidth: 0, flex: 1 }}>
                        {fmtLogDate(f.name)}
                        {i === 0 && (
                          <Badge color="primary" sx={{ borderRadius: '50%' }}>
                            {t('settings.logs.current')}
                          </Badge>
                        )}
                      </Box>
                      <Typography variant="caption" sx={{ fontSize: '0.75rem', color: 'text.secondary', flexShrink: 0 }}>
                        {fmtLogSize(f.size || 0)}
                      </Typography>
                      <Button size="small" variant="text" onClick={() => handleViewLog(f.name)} sx={{ flexShrink: 0 }}>
                        <Box sx={{ display: 'flex', gap: 0.5, alignItems: 'center' }}>
                          <FolderOpen size={16} />
                          {t('settings.logs.view')}
                        </Box>
                      </Button>
                    </Box>
                  ))}
                </Box>
              )}
            </StackedRow>
          </Box>
        </Grid>
        )}
      </>)}

      </Grid>
      </Box>
    </Box>
  );
};

export default Settings;