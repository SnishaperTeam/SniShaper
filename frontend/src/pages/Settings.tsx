import React, { useState, useEffect, useCallback } from 'react';
import {
  ShieldAlert, Download, FolderOpen, RefreshCcw, Monitor, Anchor,
  Cpu, Globe, BellRing, Activity, Bolt, Delete,
  AlertCircle, Sun, Moon, Wifi, FileText, Settings as SettingsIcon,
} from '../lib/icons';
import {
  SetListenPort, SetListenAddress, SetCloseToTray,
  SetAutoStart, SetAutoStartMethod,
  SetShowMainWindowOnAutoStart,
  SetAutoEnableProxyOnAutoStart, SetAutoEnableSysProxyOnAutoStart,
  SetAutoUpdateRules,
  GetTUNConfig, UpdateTUNConfig, GetTUNStatus,
  OpenCertDir, RegenerateCert, GetCAInstallStatus, GetInstalledCerts,
  UninstallCert,
  GetCloudflareIPStats,
  ForceFetchCloudflareIPs, TriggerCFHealthCheck,
  GetIPPools, UpdateIPPools, ForceFetchIPPoolIPs,
  SetLanguage,
  RefreshIPv6Check,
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
  Button, Input, TextArea, TextField, Label, Description, FieldError, Select, ListBox,
  Switch, Chip, Separator, Spinner,
} from '@heroui/react';
import { toast } from '../lib/toast';
import { parseLatencyMs, safePromise } from '../lib/utils';
import { useTranslation } from '../i18n/I18nContext';
import { availableThemes } from '../theme';
import { useThemeMode } from '../theme/ThemeController';

interface SettingsProps {
  cache: any;
  onCacheUpdate: (patch: any) => void;
  currentThemeId: string;
  onThemeChange: (id: string) => void;
}

const SectionHeader = ({ icon, label, action }: { icon: React.ReactNode; label: string; action?: React.ReactNode }) => (
  <div className="flex items-center justify-between px-1">
    <div className="flex items-center gap-2">
      {icon}
      <p className="text-sm font-bold uppercase tracking-[0.05em]">{label}</p>
    </div>
    {action}
  </div>
);

const SettingRowInline = ({ icon, title, desc, children }: { icon?: React.ReactNode; title: string; desc?: string; children: React.ReactNode }) => (
  <div className="flex items-start justify-between gap-6 rounded-2xl border border-separator bg-surface p-5">
    <div className="flex min-w-0 flex-1 gap-3">
      {icon && (
        <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-accent text-accent-foreground">
          {icon}
        </div>
      )}
      <div className="min-w-0 py-0.5">
        <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap text-sm font-bold">{title}</p>
        {desc && <p className="block text-xs text-muted">{desc}</p>}
      </div>
    </div>
    <div className="shrink-0">{children}</div>
  </div>
);

const StackedRow = ({ icon, title, desc, children, ...rest }: { icon: React.ReactNode; title: string; desc?: string; children: React.ReactNode } & React.HTMLAttributes<HTMLDivElement>) => (
  <div {...rest} className={`rounded-2xl border border-separator bg-surface p-5 ${rest.className ?? ''}`}>
    <div className={`flex items-center gap-3 ${desc ? 'mb-3' : ''}`}>
      <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-accent text-accent-foreground">
        {icon}
      </div>
      <div className="min-w-0">
        <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap text-sm font-bold">{title}</p>
        {desc && <p className="block text-xs text-muted">{desc}</p>}
      </div>
    </div>
    {children}
  </div>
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

// 与 Dashboard 一致的哨兵值：空字符串在 Select 中表示“自动”，需要非空 key。
const AUTO_IFACE_KEY = '__auto__';

const Settings: React.FC<SettingsProps> = ({ cache, onCacheUpdate, currentThemeId, onThemeChange }) => {
  const { t, language, setLanguage: setI18nLanguage } = useTranslation();
  const { mode, setMode } = useThemeMode();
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
  const [newPoolName, setNewPoolName] = useState('');
  const [newPoolIPs, setNewPoolIPs] = useState('');
  const [newPoolURL, setNewPoolURL] = useState('');
  const [isIpv6Checking, setIsIpv6Checking] = useState(false);
  const ipv6Available = cache.ipv6Available !== false;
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

  const reloadIPPools = useCallback(async () => {
    try {
      const pools = await GetIPPools();
      const list = Array.isArray(pools) ? pools : [];
      setIpPools(list);
      onCacheUpdate({ ipPools: list });
    } catch {
      /* ignore */
    }
  }, [onCacheUpdate]);

  const handleAddPool = async () => {
    const name = newPoolName.trim().toLowerCase();
    const ips = newPoolIPs.split(/[\s,;]+/).map((s: string) => s.trim()).filter(Boolean);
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
      await UpdateIPPools([...ipPools, { name, preferred_ips: ips, auto_update: Boolean(url), api_key: '', url }]);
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

  // 修改订阅链接：URL 变化即保存并立即拉取一次（issue #239）。
  const handlePoolURLChange = async (pool: any, url: string) => {
    const trimmed = url.trim();
    if (trimmed === String(pool.url || '')) return;
    const updated = ipPools.map((p: any) => (
      p.name === pool.name ? { ...p, url: trimmed, auto_update: Boolean(trimmed) || Boolean(p.auto_update) } : p
    ));
    try {
      await UpdateIPPools(updated);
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
      await UpdateIPPools(ipPools.filter((p: any) => p.name !== name));
      toast.success(t('settings.ip_pools.removed', { name }));
      await reloadIPPools();
    } catch (err: any) {
      toast.error(t('common.failed'), String(err));
    }
  };

  const reloadCriticalData = useCallback(async () => {
    try {
      const [tunCfg, tunState, cf, ca, certs, stats] = await Promise.all([
        GetTUNConfig(), GetTUNStatus(), GetCloudflareIPStats(),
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

  const channelKey = 'settings.update_channel.' + updateChannel;
  const channelDesc = t(channelKey) === channelKey ? t('settings.update_channel.stable') : t(channelKey);

  // 动态 key 缺失守卫：未知值回退到通用描述，避免渲染原始 key。
  const methodDescKey = `settings.auto_start_method.${autoStartMethod}.desc`;
  const autoStartMethodDesc = t(methodDescKey) === methodDescKey ? t('settings.auto_start_method.desc') : t(methodDescKey);

  // Validation for committed tags: must contain no "*" and must exist in the system NIC list.
  const tagsInvalid = outboundExclude.some(
    (val) => !val.includes('*') && !ifaces.some((nic) => nic.name === val)
  );

  const removeExcludeTag = (tag: string) => {
    const next = outboundExclude.filter((v) => v !== tag);
    setOutboundExclude(next);
    saveExclude(next);
  };

  // Commit unsubmitted text as tags without saving (matches the old MUI
  // Autocomplete: only blur persists).
  const commitExcludeInput = () => {
    const raw = outboundExcludeInput.trim();
    if (!raw) return;
    const parts = raw.split(/[,，]+/).map((s) => s.trim()).filter(Boolean);
    const merged = [...outboundExclude];
    for (const p of parts) {
      if (!merged.includes(p)) merged.push(p);
    }
    setOutboundExclude(merged);
    setOutboundExcludeInput('');
  };

  const handleExcludeKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      commitExcludeInput();
    } else if (e.key === 'Backspace' && !outboundExcludeInput && outboundExclude.length > 0) {
      removeExcludeTag(outboundExclude[outboundExclude.length - 1]);
    }
  };

  const handleExcludeBlur = () => {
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
  };

  // 动态 key 守卫：方法/渠道/下载源缺失翻译时回退到原始值，不渲染 key 本身。
  const methodLabel = (value: string) => {
    const key = `settings.auto_start_method.${value}`;
    const translated = t(key);
    return translated === key ? value : translated;
  };

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-hidden">
      <div className="mb-6 flex shrink-0 flex-wrap items-end justify-between gap-4 pt-8">
        <div className="flex items-center gap-2.5">
          <div className="flex rounded-xl border border-accent/10 bg-accent/10 p-1.5 text-accent">
            <SettingsIcon size={20} />
          </div>
          <h2 className="text-xl font-bold tracking-tight">
            {t('settings.title')}
          </h2>
        </div>
      </div>

      <div className="min-h-0 w-full grow overflow-y-auto overflow-x-hidden pb-6">
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <div className="flex flex-col gap-3">
          <SectionHeader icon={<Anchor size={18} />} label={t('settings.tabs.general')} />

          <div className="flex flex-col gap-3">
            <SettingRowInline icon={<Monitor size={18} />} title={t('settings.port_title')} desc={t('settings.port_desc')}>
              <div className="flex items-center gap-3">
                <TextField
                  aria-label={t('settings.port_label')}
                  value={port}
                  onChange={(v) => setPort(v.replace(/\D/g, '').slice(0, 5))}
                  className="w-[120px]"
                >
                  <Input className="w-full text-center text-sm" />
                </TextField>
                <Button size="sm" variant="primary" onPress={handleSavePort}>
                  {t('common.apply')}
                </Button>
              </div>
            </SettingRowInline>

            <SettingRowInline icon={<Wifi size={18} />} title={t('settings.listen_address_title')} desc={t('settings.listen_address_desc')}>
              <div className="flex items-center gap-3">
                <TextField
                  aria-label={t('settings.listen_address_label')}
                  value={listenAddress}
                  onChange={(v) => setListenAddress(v.trim())}
                  className="w-[180px]"
                >
                  <Input className="w-full text-center text-sm" />
                </TextField>
                <Button size="sm" variant="primary" onPress={handleSaveListenAddress}>
                  {t('common.apply')}
                </Button>
              </div>
            </SettingRowInline>

            {/* Tray minimize is a desktop-only feature. */}
            {!isAndroid && (
            <SettingRowInline title={t('settings.min_to_tray.title')} desc={t('settings.min_to_tray.desc')} icon={<BellRing size={18} />}>
              <Switch
                aria-label={t('settings.min_to_tray.title')}
                isSelected={Boolean(closeToTray)}
                onChange={handleToggleTray}
              >
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                </Switch.Content>
              </Switch>
            </SettingRowInline>
            )}

            <SettingRowInline title={t('settings.tutorial.title')} desc={t('settings.tutorial.desc')} icon={<RefreshCcw size={18} />}>
              <Button size="sm" variant="outline" onPress={() => window.dispatchEvent(new CustomEvent('app:restart-tutorial'))}>
                {t('settings.tutorial.replay')}
              </Button>
            </SettingRowInline>

            <SettingRowInline title={t('settings.language.title')} desc={t('settings.language.desc')} icon={<Globe size={18} />}>
              <div className="flex items-center gap-0.5 rounded-2xl border border-separator bg-surface-hover p-0.5" role="radiogroup" aria-label={t('settings.select_language')}>
                {(['zh', 'en', 'ru'] as const).map((lang) => (
                  <button
                    key={lang}
                    type="button"
                    role="radio"
                    aria-checked={language === lang}
                    className={`rounded-lg px-3 py-1 text-xs font-bold ${language === lang ? 'bg-accent text-accent-foreground' : 'text-muted hover:text-foreground'}`}
                    onClick={() => handleLanguageChange(lang)}
                  >
                    {lang === 'zh' ? '中文' : lang === 'en' ? 'English' : 'Русский'}
                  </button>
                ))}
              </div>
            </SettingRowInline>

            <SettingRowInline title={t('settings.appearance.title')} desc={t('settings.appearance.desc')} icon={mode === 'light' ? <Sun size={18} /> : <Moon size={18} />}>
              <div className="flex items-center gap-0.5 rounded-2xl border border-separator bg-surface-hover p-0.5" role="radiogroup" aria-label={t('settings.select_theme')}>
                <button
                  type="button"
                  role="radio"
                  aria-checked={mode === 'light'}
                  className={`flex items-center gap-1 rounded-lg px-3 py-1.5 text-xs font-bold ${mode === 'light' ? 'bg-accent text-accent-foreground' : 'text-muted hover:text-foreground'}`}
                  onClick={() => { setMode('light'); SetAppearanceMode('light').catch(() => {}); }}
                >
                  <Sun size={14} />
                  {t('settings.appearance.light')}
                </button>
                <button
                  type="button"
                  role="radio"
                  aria-checked={mode === 'dark'}
                  className={`flex items-center gap-1 rounded-lg px-3 py-1.5 text-xs font-bold ${mode === 'dark' ? 'bg-accent text-accent-foreground' : 'text-muted hover:text-foreground'}`}
                  onClick={() => { setMode('dark'); SetAppearanceMode('dark').catch(() => {}); }}
                >
                  <Moon size={14} />
                  {t('settings.appearance.dark')}
                </button>
                <button
                  type="button"
                  role="radio"
                  aria-checked={mode === 'system'}
                  className={`flex items-center gap-1 rounded-lg px-3 py-1.5 text-xs font-bold ${mode === 'system' ? 'bg-accent text-accent-foreground' : 'text-muted hover:text-foreground'}`}
                  onClick={() => { setMode('system'); SetAppearanceMode('system').catch(() => {}); }}
                >
                  <Monitor size={14} />
                  {t('settings.appearance.system')}
                </button>
              </div>
            </SettingRowInline>

            <SettingRowInline title={t('settings.theme.label')} desc={t('settings.theme.desc')} icon={<Monitor size={18} />}>
              <Select
                aria-label={t('settings.theme.label')}
                className="w-[220px] text-[0.8125rem]"
                value={currentThemeId}
                onChange={(v) => onThemeChange(String(v))}
              >
                <Select.Trigger>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    {availableThemes.map((th) => (
                      <ListBox.Item key={th.id} id={th.id} textValue={t(th.nameKey)}>
                        {t(th.nameKey)}
                        <ListBox.ItemIndicator />
                      </ListBox.Item>
                    ))}
                  </ListBox>
                </Select.Popover>
              </Select>
            </SettingRowInline>

            {/* Update channel: desktop-only; Android ships the stable
                GitHub APK release (no channel picker). */}
            {!isAndroid && (
            <SettingRowInline title={t('settings.update_channel.title')} desc={channelDesc} icon={<Download size={18} />}>
              <Select
                aria-label={t('settings.update_channel.title')}
                className="w-[240px] text-[0.8125rem]"
                value={updateChannel}
                onChange={(v) => handleChannelChange(String(v))}
              >
                <Select.Trigger>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    {UPDATE_CHANNELS.map((ch) => {
                      const translated = t(ch.labelKey);
                      return (
                        <ListBox.Item key={ch.value} id={ch.value} textValue={translated !== ch.labelKey ? translated : ch.value}>
                          {translated !== ch.labelKey ? translated : ch.value}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      );
                    })}
                  </ListBox>
                </Select.Popover>
              </Select>
            </SettingRowInline>
            )}

            {/* Download source: shared — the Android in-app updater
                downloads the release APK through it too. Measure is
                desktop-only (the Kotlin bridge does not dispatch it). */}
            <SettingRowInline title={t('settings.download_source.title')} desc={t('settings.download_source.desc')} icon={<Globe size={18} />}>
              <div className="flex w-[320px] shrink-0 flex-col">
                <Select
                  aria-label={t('settings.download_source.title')}
                  className="w-full text-[0.8125rem]"
                  value={downloadSource}
                  onChange={(v) => handleDownloadSourceChange(String(v))}
                >
                  <Select.Trigger>
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      {DOWNLOAD_SOURCES.map((src) => {
                        let label = src.value;
                        if (src.label) {
                          label = src.label;
                        } else if (src.labelKey) {
                          const translated = t(src.labelKey);
                          if (translated !== src.labelKey) label = translated;
                        }
                        return (
                          <ListBox.Item key={src.value} id={src.value} textValue={label}>
                            {label}
                            <ListBox.ItemIndicator />
                          </ListBox.Item>
                        );
                      })}
                    </ListBox>
                  </Select.Popover>
                </Select>
                {downloadSource === 'custom' && (
                  <TextField
                    aria-label={t('settings.download_source.custom_placeholder')}
                    value={customSource}
                    onChange={setCustomSource}
                    onBlur={handleCustomSourceSave}
                    className="mt-2 w-full"
                  >
                    <Input className="w-full" placeholder={t('settings.download_source.custom_placeholder')} />
                  </TextField>
                )}
                {!isAndroid && (
                  <>
                    <Button size="sm" variant="outline" className="mt-2 self-start" isDisabled={measuring} onPress={measureSources}>
                      <Activity size={14} />
                      {measuring ? t('settings.download_source.measuring') : t('settings.download_source.measure')}
                    </Button>
                    {sourceResults.length > 0 && (
                      <div className="mt-2 flex flex-wrap gap-1">
                        {sourceResults.map((r) => (
                          <span
                            key={r.name}
                            className={`rounded-full px-3 py-0.5 text-[0.6875rem] ${r.ok ? 'bg-success/12 text-success' : 'bg-danger/12 text-danger'}`}
                          >
                            {r.name} {r.ok ? `${r.latency_ms}ms` : t('settings.download_source.unreachable')}
                          </span>
                        ))}
                      </div>
                    )}
                  </>
                )}
              </div>
            </SettingRowInline>
            <SettingRowInline title={t('settings.auto_update_rules.title')} desc={t('settings.auto_update_rules.desc')} icon={<RefreshCcw size={18} />}>
              <Switch
                aria-label={t('settings.auto_update_rules.title')}
                isSelected={Boolean(autoUpdateRules)}
                onChange={handleToggleAutoUpdateRules}
              >
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                </Switch.Content>
              </Switch>
            </SettingRowInline>
          </div>

          <div data-tut="tun-section" className="mt-3 flex flex-col gap-3">
            <SectionHeader icon={<Wifi size={18} />} label={t('settings.tabs.tun')} />

            <div className="flex flex-col gap-3">
              {/* Outbound interface picker/excludes: desktop-only (physical NIC
                  selection is meaningless on Android and the Kotlin bridge does
                  not dispatch SetTUNInterface/SetTUNInterfaceExclude). */}
              {!isAndroid && (
              <SettingRowInline
                title={t('settings.tun.outbound_iface.title')}
                desc={t('settings.tun.outbound_iface.desc')}
                icon={<Wifi size={18} />}
              >
                <div className="flex w-[320px] shrink-0 flex-col">
                  <Select
                    aria-label={t('settings.tun.outbound_iface.title')}
                    className="w-full text-[0.8125rem]"
                    value={outboundIface || AUTO_IFACE_KEY}
                    onChange={(v) => {
                      const value = v === AUTO_IFACE_KEY ? '' : String(v);
                      setOutboundIface(value);
                      SetTUNInterface(value).catch((err: any) => {
                        toast.error(t('common.failed'), String(err));
                      });
                    }}
                  >
                    <Select.Trigger>
                      <Select.Value />
                      <Select.Indicator />
                    </Select.Trigger>
                    <Select.Popover>
                      <ListBox>
                        <ListBox.Item id={AUTO_IFACE_KEY} textValue={t('settings.tun.outbound_iface.auto')}>
                          {t('settings.tun.outbound_iface.auto')}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                        {ifaces.map((nic) => (
                          <ListBox.Item key={`${nic.name}-${nic.index}`} id={nic.name} textValue={nic.name}>
                            <span className="flex w-full items-center gap-2">
                              <span>{nic.name}</span>
                              <span className={nic.physical ? 'text-success' : 'text-muted'}>
                                {nic.physical ? t('settings.tun.outbound_iface.physical') : t('settings.tun.outbound_iface.virtual')}
                              </span>
                              {nic.default_route && (
                                <span className="text-accent">
                                  {t('settings.tun.outbound_iface.default_route')}
                                </span>
                              )}
                              {nic.current_outbound && (
                                <span className="text-warning">
                                  {t('settings.tun.outbound_iface.in_use')}
                                </span>
                              )}
                            </span>
                            <ListBox.ItemIndicator />
                          </ListBox.Item>
                        ))}
                      </ListBox>
                    </Select.Popover>
                  </Select>
                  <TextField
                    aria-label={t('settings.tun.outbound_exclude.label')}
                    value={outboundExcludeInput}
                    onChange={setOutboundExcludeInput}
                    isInvalid={tagsInvalid}
                    onBlur={handleExcludeBlur}
                    className="mt-2 w-full"
                  >
                    <Label>{t('settings.tun.outbound_exclude.label')}</Label>
                    <div className="flex flex-wrap items-center gap-1 rounded-lg border border-separator bg-background px-2 py-1">
                      {outboundExclude.map((tag) => (
                        <Chip
                          key={tag}
                          size="sm"
                          variant="secondary"
                          color={tag.includes('*') ? 'warning' : 'accent'}
                        >
                          <span className="max-w-[140px] truncate">{tag}</span>
                          <button
                            type="button"
                            aria-label={t('common.delete')}
                            className="ml-0.5 opacity-70 hover:opacity-100"
                            onClick={() => removeExcludeTag(tag)}
                          >
                            <svg viewBox="0 0 24 24" width="10" height="10" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" aria-hidden>
                              <path d="M18 6 6 18M6 6l12 12" />
                            </svg>
                          </button>
                        </Chip>
                      ))}
                      <input
                        list="outbound-exclude-ifaces"
                        placeholder={t('settings.tun.outbound_exclude.placeholder')}
                        className="min-w-20 grow border-none bg-transparent py-0.5 text-sm outline-none placeholder:text-muted"
                        onKeyDown={handleExcludeKeyDown}
                      />
                      <datalist id="outbound-exclude-ifaces">
                        {ifaces.map((nic) => (
                          <option key={nic.name} value={nic.name} />
                        ))}
                      </datalist>
                    </div>
                    {tagsInvalid
                      ? <FieldError>{t('settings.tun.outbound_exclude.error')}</FieldError>
                      : <Description>{t('settings.tun.outbound_exclude.hint')}</Description>}
                  </TextField>
                </div>
              </SettingRowInline>
              )}

              <SettingRowInline
                title={t('settings.tun.stack.title')}
                desc={t('settings.tun.stack.desc')}
                icon={<SettingsIcon size={18} />}
              >
                <Select
                  aria-label={t('settings.tun.stack.title')}
                  className="w-[220px] text-[0.8125rem]"
                  value={tunStack}
                  onChange={(v) => {
                    const value = String(v);
                    setTunStack(value);
                    saveTUNField({ stack: value });
                  }}
                >
                  <Select.Trigger>
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      <ListBox.Item id="gvisor" textValue={t('settings.tun.stack.gvisor')}>
                        {t('settings.tun.stack.gvisor')}
                        <ListBox.ItemIndicator />
                      </ListBox.Item>
                      <ListBox.Item id="mixed" textValue={t('settings.tun.stack.mixed')}>
                        {t('settings.tun.stack.mixed')}
                        <ListBox.ItemIndicator />
                      </ListBox.Item>
                      <ListBox.Item id="system" textValue={t('settings.tun.stack.system')}>
                        {t('settings.tun.stack.system')}
                        <ListBox.ItemIndicator />
                      </ListBox.Item>
                    </ListBox>
                  </Select.Popover>
                </Select>
              </SettingRowInline>

              <SettingRowInline
                title={t('settings.tun.adapter_name.title')}
                desc={t('settings.tun.adapter_name.desc')}
                icon={<SettingsIcon size={18} />}
              >
                <TextField
                  aria-label={t('settings.tun.adapter_name.title')}
                  value={adapterName}
                  onChange={setAdapterName}
                  onBlur={() => saveTUNField({ adapter_name: adapterName.trim() })}
                  className="w-[220px]"
                >
                  <Input className="w-full" placeholder="SniShaper" />
                </TextField>
              </SettingRowInline>

              <SettingRowInline
                title={t('settings.tun.route_exclude.title')}
                desc={t('settings.tun.route_exclude.desc')}
                icon={<Globe size={18} />}
              >
                <TextField
                  aria-label={t('settings.tun.route_exclude.title')}
                  value={routeExclude}
                  onChange={setRouteExclude}
                  onBlur={() => saveTUNField({ route_exclude_address: routeExclude.split(',').map((v) => v.trim()).filter(Boolean) })}
                  className="w-[320px]"
                >
                  <Input className="w-full" placeholder="192.168.0.0/16,10.0.0.0/8" />
                </TextField>
              </SettingRowInline>
            </div>
          </div>

          {/* Autostart (registry/task-scheduler) is Windows-only; Android
              starts via the system launcher / BootCompleted receiver. */}
          {!isAndroid && (
          <div className="mt-3 flex flex-col gap-3">
            <SectionHeader icon={<Cpu size={18} />} label={t('settings.tabs.startup')} />

            <div className="flex flex-col gap-3">
              <SettingRowInline title={t('settings.auto_start.title')} desc={t('settings.auto_start.desc')} icon={<Cpu size={18} />}>
                <Switch
                  aria-label={t('settings.auto_start.title')}
                  isSelected={Boolean(autoStart)}
                  onChange={handleToggleAutoStart}
                >
                  <Switch.Content>
                    <Switch.Control>
                      <Switch.Thumb />
                    </Switch.Control>
                  </Switch.Content>
                </Switch>
              </SettingRowInline>
              <SettingRowInline title={t('settings.auto_start_method.title')} desc={autoStartMethodDesc} icon={<Bolt size={18} />}>
                <Select
                  aria-label={t('settings.auto_start_method.title')}
                  className="w-[240px] text-[0.8125rem]"
                  value={AUTO_START_METHODS.some((m) => m.value === autoStartMethod) ? autoStartMethod : 'task'}
                  onChange={(v) => handleSetAutoStartMethod(String(v))}
                >
                  <Select.Trigger>
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      {AUTO_START_METHODS.map((m) => (
                        <ListBox.Item key={m.value} id={m.value} textValue={methodLabel(m.value)}>
                          {methodLabel(m.value)}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      ))}
                    </ListBox>
                  </Select.Popover>
                </Select>
              </SettingRowInline>
              <SettingRowInline title={t('settings.auto_proxy.title')} desc={t('settings.auto_proxy.desc')} icon={<Activity size={18} />}>
                <Switch
                  aria-label={t('settings.auto_proxy.title')}
                  isSelected={Boolean(autoEnableProxyOnAutoStart)}
                  onChange={handleToggleAutoEnableProxyOnAutoStart}
                >
                  <Switch.Content>
                    <Switch.Control>
                      <Switch.Thumb />
                    </Switch.Control>
                  </Switch.Content>
                </Switch>
              </SettingRowInline>
              <SettingRowInline title={t('settings.auto_sysproxy.title')} desc={t('settings.auto_sysproxy.desc')} icon={<Anchor size={18} />}>
                <Switch
                  aria-label={t('settings.auto_sysproxy.title')}
                  isSelected={Boolean(autoEnableSysProxyOnAutoStart)}
                  onChange={handleToggleAutoEnableSysProxyOnAutoStart}
                >
                  <Switch.Content>
                    <Switch.Control>
                      <Switch.Thumb />
                    </Switch.Control>
                  </Switch.Content>
                </Switch>
              </SettingRowInline>
              <SettingRowInline title={t('settings.show_main.title')} desc={t('settings.show_main.desc')} icon={<Monitor size={18} />}>
                <Switch
                  aria-label={t('settings.show_main.title')}
                  isSelected={Boolean(showMainOnAutoStart)}
                  onChange={handleToggleShowMainWindowOnAutoStart}
                >
                  <Switch.Content>
                    <Switch.Control>
                      <Switch.Thumb />
                    </Switch.Control>
                  </Switch.Content>
                </Switch>
              </SettingRowInline>
            </div>
          </div>
          )}
        </div>

        <div className="flex flex-col gap-3">
          <SectionHeader icon={<ShieldAlert size={18} />} label={t('settings.tabs.security')} />

          <div className="flex flex-col gap-3">
            <SettingRowInline title={t('settings.ca_management.reset')} desc={t('settings.ca_management.reset_hint')} icon={<RefreshCcw size={18} />}>
              <Button
                size="sm"
                variant="outline"
                isPending={isCertBusy}
                onPress={handleRegenerateCert}
              >
                {({ isPending }) => (
                  <>
                    {isPending ? <Spinner color="current" size="sm" /> : null}
                    {isCertBusy ? t('ech_form.probing') : t('common.apply')}
                  </>
                )}
              </Button>
            </SettingRowInline>
            <SettingRowInline title={t('settings.ca_management.export')} desc={caStatus?.CertPath || undefined} icon={<FolderOpen size={18} />}>
              <Button
                size="sm"
                variant="tertiary"
                onPress={() => OpenCertDir()}
              >
                <FolderOpen size={16} />
                {t('common.view')}
              </Button>
            </SettingRowInline>
          </div>

          <StackedRow data-tut="cert-section" title={t('settings.ca_management.title')} desc={caStatus?.Installed ? t('dashboard.cert_installed') : t('dashboard.cert_not_installed')} icon={<ShieldAlert size={18} />}>
            <div className="flex flex-col gap-3">
              <p className={`text-sm font-bold ${caStatus?.Installed ? 'text-success' : 'text-muted'}`}>
                {caStatus?.Installed ? t('settings.certs_count', { count: installedCerts.length }) : t('common.off')}
              </p>
              {installedCerts.length === 0 ? (
                <div className="flex flex-col items-center py-4 text-muted opacity-50">
                  <ShieldAlert size={32} />
                  <p className="mt-1 text-xs">{t('proxies.no_ech')}</p>
                </div>
              ) : (
                <div className="mt-1 max-h-80 overflow-y-auto">
                  {installedCerts.map((cert: any) => (
                    <div key={cert.token} className="mb-1 flex items-center justify-between gap-3 rounded-lg border border-separator bg-background p-2">
                      <div className="min-w-0 flex-1">
                        <p className="block break-all text-xs font-bold">
                          {cert.subject}
                        </p>
                        <p className="block break-all text-xs text-muted">
                          {cert.storeLocation} / {cert.storeName} / {cert.thumbprint}
                        </p>
                      </div>
                      <Button
                        size="sm"
                        variant="danger-soft"
                        isDisabled={isCertBusy}
                        onPress={() => handleUninstallCert(cert.token)}
                      >
                        <Delete size={16} />
                        {t('common.delete')}
                      </Button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </StackedRow>
        </div>

        <div className="flex flex-col gap-3 lg:col-span-2">
          <SectionHeader icon={<Wifi size={18} />} label={t('network.ipv6_title')}
            action={<Button size="sm" variant="tertiary" isDisabled={isIpv6Checking} onPress={handleRefreshIPv6}>
              {isIpv6Checking ? t('network.ipv6_checking') : t('network.ipv6_refresh')}
            </Button>}
          />

          {ipv6Available ? (
            <div className="flex items-start gap-4 rounded-2xl border border-success/30 bg-success/10 p-4">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-success text-white">
                <Wifi size={16} />
              </div>
              <div>
                <p className="text-sm font-bold text-success">
                  {t('network.ipv6_ok')}
                </p>
                <p className="block text-xs leading-normal text-muted">
                  {t('network.ipv6_ok_desc')}
                </p>
              </div>
            </div>
          ) : (
            <div className="flex items-start gap-4 rounded-2xl border border-danger/30 bg-danger/10 p-4">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-danger text-white">
                <AlertCircle size={16} />
              </div>
              <div>
                <p className="text-sm font-bold text-danger">
                  {t('network.ipv6_disabled_title')}
                </p>
                <p className="block text-xs leading-normal text-muted">
                  {t('network.ipv6_disabled_desc')}
                </p>
              </div>
            </div>
          )}
        </div>

        <div className="flex flex-col gap-3 lg:col-span-2">
          <SectionHeader icon={<Bolt size={18} />} label={t('rules.form.cf_pool')}
            action={<Button size="sm" variant="tertiary" isDisabled={isCheckingHealth} onPress={handleHealthCheck}>
              {isCheckingHealth ? t('ech_form.probing') : t('dns.test')}
            </Button>}
          />

          <div className="overflow-hidden rounded-2xl border border-separator bg-surface">
            <div className="grid grid-cols-1 md:grid-cols-12">
              <div className="flex flex-col items-center justify-center p-4 md:col-span-2 md:border-r md:border-separator">
                <Button
                  variant="primary"
                  size="sm"
                  isPending={isRefreshing}
                  onPress={handleFetchIPs}
                >
                  {({ isPending }) => (
                    <>
                      {isPending ? <Spinner color="current" size="sm" /> : <Download size={16} />}
                      {!isPending && t('settings.cf_pool.fetch_now')}
                    </>
                  )}
                </Button>
              </div>
              <div className="p-4 md:col-span-10">
                <div className="mb-2 flex items-center justify-between px-1">
                  <p className="text-xs font-bold uppercase tracking-[0.05em] text-muted">
                    {t('settings.ip_pool', { count: ipStats.length })}
                  </p>
                  <Bolt size={16} className="text-warning" />
                </div>
                <div className="max-h-100 grid grid-cols-1 gap-1 overflow-y-auto px-1 pb-4 sm:grid-cols-2">
                  {ipStats.length === 0 ? (
                    <div className="col-span-full flex flex-col items-center py-4 text-muted opacity-50">
                      <AlertCircle size={32} />
                      <p className="mt-1 text-xs">{t('rules.form.no_domains')}</p>
                    </div>
                  ) : (
                    ipStats.map((ip: any, i: number) => {
                      const latency = parseLatencyMs(ip.latency);
                      const ok = latency > 0;
                      return (
                        <div key={i} className="flex items-center justify-between gap-3 rounded-lg border border-separator bg-background p-2 transition-colors hover:border-accent">
                          <div className="flex min-w-0 items-center gap-2">
                            <span className={`size-2 shrink-0 rounded-full ${ok ? 'bg-success shadow-[0_0_8px_rgba(34,197,94,0.5)]' : 'bg-danger'}`} />
                            <p className="overflow-hidden text-ellipsis whitespace-nowrap text-xs font-bold">
                              {ip.ip}
                            </p>
                          </div>
                          <p className={`text-xs font-bold ${ok && latency < 200 ? 'text-success' : 'text-warning'}`}>
                            {ip.latency ? `${Math.round(latency)}ms` : '---'}
                          </p>
                        </div>
                      );
                    })
                  )}
                </div>
              </div>
            </div>
          </div>
        </div>

        <div className="flex flex-col gap-3 lg:col-span-2">
          <SectionHeader icon={<Globe size={18} />} label={t('settings.ip_pools.title')}
            action={<p className="px-1 text-xs text-muted">{t('settings.ip_pools.subtitle')}</p>}
          />

          <div className="flex flex-col gap-3 rounded-2xl border border-separator bg-surface p-4">
            {ipPools.length === 0 && (
              <p className="px-2 py-1 text-xs text-muted">
                {t('settings.ip_pools.empty')}
              </p>
            )}
            {ipPools.map((pool: any) => (
              <div key={pool.name} className="flex flex-col gap-2 rounded-lg border border-separator bg-background p-3">
                <div className="flex items-center gap-3">
                  <Globe size={14} />
                  <div className="min-w-0 grow">
                    <p className="block overflow-hidden text-ellipsis whitespace-nowrap text-xs font-bold">
                      {pool.name}
                    </p>
                    <p className="text-[10px] text-muted">
                      {t('settings.ip_pools.ip_count', { count: (pool.preferred_ips || []).length })}
                    </p>
                  </div>
                  {pool.url && (
                    <Button size="sm" variant="tertiary" onPress={() => handlePoolFetchNow(pool.name)}>
                      {t('settings.ip_pools.fetch_now')}
                    </Button>
                  )}
                  <Button size="sm" variant="tertiary" className="text-danger hover:bg-danger/10" onPress={() => handleRemovePool(pool.name)}>
                    {t('common.delete')}
                  </Button>
                </div>
                <TextField
                  aria-label={t('settings.ip_pools.url_label')}
                  defaultValue={String(pool.url || '')}
                  key={`${pool.name}:${String(pool.url || '')}`}
                  className="w-full"
                  onBlur={(e: React.FocusEvent<HTMLInputElement>) => void handlePoolURLChange(pool, e.target.value)}
                >
                  <Label>{t('settings.ip_pools.url_label')}</Label>
                  <Input placeholder="https://bestcf.pages.dev/cfyes/ipv6.txt" className="w-full" />
                </TextField>
              </div>
            ))}

            <Separator />
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-12">
              <TextField
                aria-label={t('settings.ip_pools.name_label')}
                value={newPoolName}
                onChange={setNewPoolName}
                className="sm:col-span-4"
              >
                <Label>{t('settings.ip_pools.name_label')}</Label>
                <Input placeholder="cloudfront" className="w-full" />
              </TextField>
              <TextField
                aria-label={t('settings.ip_pools.ips_label')}
                value={newPoolIPs}
                onChange={setNewPoolIPs}
                className="sm:col-span-8"
              >
                <Label>{t('settings.ip_pools.ips_label')}</Label>
                <TextArea placeholder="13.226.69.219:8443, [2606:4700::1111]:443, 13.226.69.220" className="w-full" rows={2} />
              </TextField>
              <TextField
                aria-label={t('settings.ip_pools.url_label')}
                value={newPoolURL}
                onChange={setNewPoolURL}
                className="sm:col-span-10"
              >
                <Label>{t('settings.ip_pools.url_label')}</Label>
                <Input placeholder="https://bestcf.pages.dev/cfyes/ipv6.txt" className="w-full" />
              </TextField>
              <div className="flex items-center sm:col-span-2">
                <Button size="sm" variant="outline" fullWidth isDisabled={!newPoolName.trim() || (!newPoolIPs.trim() && !newPoolURL.trim())} onPress={handleAddPool}>
                  {t('settings.ip_pools.add')}
                </Button>
              </div>
            </div>
          </div>
        </div>

        {/* Log file browser: desktop-only (Android exposes logs in-app via the
            Logs page, not the on-disk folder). */}
        {!isAndroid && (
        <div className="flex flex-col gap-3 lg:col-span-2">
          <SectionHeader icon={<FileText size={18} />} label={t('settings.tabs.logs')}
            action={<Button size="sm" variant="outline" isDisabled={isCleaningLogs} onPress={handleCleanLogs}>
              <Delete size={16} />
              {t('settings.logs.clean')}
            </Button>}
          />

          <StackedRow title={t('settings.logs.title')} desc={t('settings.logs.desc')} icon={<FileText size={18} />}>
            {logFiles.length === 0 ? (
              <div className="flex flex-col items-center py-4 text-muted opacity-50">
                <FileText size={32} />
                <p className="mt-1 text-xs">{t('settings.logs.empty')}</p>
              </div>
            ) : (
              <div className="mt-1 max-h-90 overflow-y-auto">
                {logFiles.map((f: any, i: number) => (
                  <div key={f.name} className="mb-1 flex items-center justify-between gap-3 rounded-lg border border-separator bg-background p-2">
                    <div className="flex min-w-0 flex-1 items-center gap-2 text-xs font-bold break-all">
                      {fmtLogDate(f.name)}
                      {i === 0 && (
                        <span className="shrink-0 rounded-full bg-accent px-2 py-0.5 text-[0.625rem] font-bold text-accent-foreground">
                          {t('settings.logs.current')}
                        </span>
                      )}
                    </div>
                    <p className="shrink-0 text-xs text-muted">
                      {fmtLogSize(f.size || 0)}
                    </p>
                    <Button size="sm" variant="tertiary" className="shrink-0" onPress={() => handleViewLog(f.name)}>
                      <FolderOpen size={16} />
                      {t('settings.logs.view')}
                    </Button>
                  </div>
                ))}
              </div>
            )}
          </StackedRow>
        </div>
        )}

      </div>
      </div>
    </div>
  );
};

export default Settings;
