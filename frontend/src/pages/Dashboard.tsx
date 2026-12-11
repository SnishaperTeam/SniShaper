import React, { useState, useEffect, useRef, useContext } from 'react';
import {
  Play,
  Square,
  Globe,
  Cpu,
  Shield,
  Bolt,
  ShieldAlert,
  Search,
  Download,
  Lock
} from '../lib/icons';
import {
  GetProxyMode,
  IsProxyRunning,
  GetSystemProxyStatus,
  GetListenPort,
  GetListenAddress,
  GetPortOccupant,
  KillPortOccupant,
  GetTUNConfig,
  GetTUNStatus,
  GetNetworkInterfaces,
  SetTUNInterface,
  StartProxy,
  StartTUN,
  StopProxy,
  StopTUN,
  EnableSystemProxy,
  DisableSystemProxy,
  GetCAInstallStatus,
  OpenCAFile,
  InstallCA,
  GetLastMigrationReport,
  GetPostUpdateVersion,
  EventsOn,
  isAndroid
} from '../api/bindings';
import { SettingsCtx } from '../App';
import Modal from '../components/Modal';
import NoticeCenter from '../components/NoticeCenter';
import { toast } from '../lib/toast';
import { extractErrorMessage, safePromise } from '../lib/utils';
import { useTranslation } from '../i18n/I18nContext';
import {
  Alert,
  Button,
  CloseButton,
  Header,
  ListBox,
  Select,
  Spinner,
  Tooltip,
} from '@heroui/react';

const SMART_IFACE_KEY = '__smart__';

const Dashboard: React.FC = () => {
  const { t } = useTranslation();
  const [proxyRunning, setProxyRunning] = useState(false);
  const [sysProxyEnabled, setSysProxyEnabled] = useState(false);
  const [proxyMode, setProxyMode] = useState('MITM');
  const [port, setPort] = useState(8080);
  const [address, setAddress] = useState('127.0.0.1');
  const [isOperating, setIsOperating] = useState(false);
  const operatingRef = useRef(false);
  const [isActive, setIsActive] = useState(true);
  const [isPageVisible, setIsPageVisible] = useState(true);
  const inactivityTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [tunConfig, setTunConfig] = useState<any>({ mtu: 9000, dns_hijack: true });
  const [interfaces, setInterfaces] = useState<any[]>([]);
  const [outboundInterface, setOutboundInterface] = useState('');
  const [ifaceBusy, setIfaceBusy] = useState(false);
  const [tunStatus, setTunStatus] = useState<any>({
    supported: true, running: false, enabled: false, message: t('common.loading')
  });
  const [isTUNBusy, setIsTUNBusy] = useState(false);
  const [caStatus, setCaStatus] = useState<any>({ Installed: false, CertPath: '', Platform: 'windows' });
  const [showCertModal, setShowCertModal] = useState(false);
  const [isInstallingCert, setIsInstallingCert] = useState(false);
  const [portOccupant, setPortOccupant] = useState<{ port: number; pid: number; name: string } | null>(null);
  const [showKillDialog, setShowKillDialog] = useState(false);
  const [migrationReport, setMigrationReport] = useState<any | null>(null);
  const [migrationDismissed, setMigrationDismissed] = useState(false);
  const { cache } = useContext(SettingsCtx);
  const [postUpdateVersion, setPostUpdateVersion] = useState('');
  const [postUpdateDismissed, setPostUpdateDismissed] = useState(false);

  const refresh = async () => {
    try {
      const [running, sysStatus, m, p, addr, ca, tunCfg, tunState] = await Promise.all([
        IsProxyRunning(),
        // Desktop-only (registry system proxy); Android stub rejects -> keep false.
        safePromise(GetSystemProxyStatus(), { Enabled: false }),
        GetProxyMode(),
        GetListenPort(),
        GetListenAddress(),
        GetCAInstallStatus(),
        GetTUNConfig(),
        GetTUNStatus()
      ]);
      setProxyRunning(running);
      setSysProxyEnabled(sysStatus.Enabled);
      setProxyMode(m.toUpperCase());
      setPort(p);
      setAddress(addr || '127.0.0.1');
      setCaStatus(ca || { Installed: false });
      const normalizedTunConfig = {
        mtu: Number(tunCfg?.mtu ?? tunCfg?.MTU ?? 9000),
        dns_hijack: Boolean(tunCfg?.dns_hijack ?? tunCfg?.DNSHijack ?? true),
      };
      setOutboundInterface(String(tunCfg?.interface_name ?? tunCfg?.InterfaceName ?? ''));
      const normalizedTunStatus = {
        supported: Boolean(tunState?.supported ?? tunState?.Supported),
        running: Boolean(tunState?.running ?? tunState?.Running),
        enabled: Boolean(tunState?.enabled ?? tunState?.Enabled),
        driver: String(tunState?.driver ?? tunState?.Driver ?? ''),
        message: String(tunState?.message ?? tunState?.Message ?? ''),
      };
      setTunConfig(normalizedTunConfig);
      setTunStatus(normalizedTunStatus);
      const statusPending = ca?.InstallHelp === '证书状态初始化中' || ca?.InstallHelp === '证书管理器未初始化';
      if (ca?.Installed) setShowCertModal(false);
      if (ca && !statusPending && !ca.Installed && !sessionStorage.getItem('ca_modal_shown')) {
        setShowCertModal(true);
        sessionStorage.setItem('ca_modal_shown', 'true');
      }
    } catch (e) {
      console.error("Dashboard refresh error:", e);
    }
  };

  const loadInterfaces = async () => {
    // Interface picker is desktop-only (SetTUNInterface/GetNetworkInterfaces
    // are not dispatched by the Kotlin bridge).
    if (isAndroid) return;
    try {
      const list = await GetNetworkInterfaces();
      setInterfaces(Array.isArray(list) ? list : []);
    } catch (e) {
      console.error("Failed to load network interfaces:", e);
    }
  };

  const handleInterfaceChange = async (name: string) => {
    if (ifaceBusy || name === outboundInterface) return;
    setIfaceBusy(true);
    const previous = outboundInterface;
    setOutboundInterface(name);
    try {
      await SetTUNInterface(name);
      toast.success(t('dashboard.outbound_interface_applied'), name || t('dashboard.outbound_interface_smart'));
      await loadInterfaces();
      await refresh();
    } catch (err) {
      setOutboundInterface(previous);
      toast.error(t('dashboard.outbound_interface_failed'), extractErrorMessage(err));
    } finally {
      setIfaceBusy(false);
    }
  };

  const ifaceLabel = (iface: any) => {
    const addresses = Array.isArray(iface?.addresses) ? iface.addresses : [];
    const tags = [];
    if (iface?.virtual) tags.push(t('dashboard.outbound_interface_virtual'));
    if (iface?.own_tunnel) tags.push(t('dashboard.outbound_interface_own'));
    if (iface?.default_route) tags.push(t('dashboard.outbound_interface_default'));
    const suffix = tags.length ? ` · ${tags.join('/')}` : '';
    const address = addresses.length ? ` · ${addresses[0]}` : '';
    return `${iface?.name ?? ''}${address}${suffix}`;
  };

  const physicalInterfaces = interfaces.filter((iface: any) => !iface?.virtual && !iface?.own_tunnel);
  const virtualInterfaces = interfaces.filter((iface: any) => iface?.virtual && !iface?.own_tunnel);
  const ownInterfaces = interfaces.filter((iface: any) => iface?.own_tunnel);

  useEffect(() => {
    const resetInactivityTimer = () => {
      setIsActive(true);
      if (inactivityTimer.current) clearTimeout(inactivityTimer.current);
      inactivityTimer.current = setTimeout(() => setIsActive(false), 60000);
    };
    window.addEventListener('mousemove', resetInactivityTimer);
    window.addEventListener('keydown', resetInactivityTimer);
    window.addEventListener('click', resetInactivityTimer);
    const handleVisibilityChange = () => setIsPageVisible(!document.hidden);
    document.addEventListener('visibilitychange', handleVisibilityChange);
    resetInactivityTimer();
    return () => {
      window.removeEventListener('mousemove', resetInactivityTimer);
      window.removeEventListener('keydown', resetInactivityTimer);
      window.removeEventListener('click', resetInactivityTimer);
      document.removeEventListener('visibilitychange', handleVisibilityChange);
      if (inactivityTimer.current) clearTimeout(inactivityTimer.current);
    };
  }, []);

  useEffect(() => {
    refresh();
    loadInterfaces();
    // One-shot: surface the startup config-migration report (if anything happened).
    GetLastMigrationReport()
      .then((report: any) => setMigrationReport(report || null))
      .catch(() => {});
    // One-shot: updates never overwrite rules/config.json — when this launch
    // follows an update and rules auto-update is off, prompt a manual refresh.
    GetPostUpdateVersion()
      .then((v: any) => { if (typeof v === 'string' && v) setPostUpdateVersion(v); })
      .catch(() => {});
    const getInterval = () => {
      if (!isPageVisible) return 60000;
      if (!isActive) return 30000;
      return 5000;
    };
    const timer = setInterval(refresh, getInterval());

    const unlisten = EventsOn("app:state_changed", (state: any) => {
      if (!state) return;
      if (typeof state.proxyRunning === 'boolean') setProxyRunning(state.proxyRunning);
      if (typeof state.systemProxyActive === 'boolean') setSysProxyEnabled(state.systemProxyActive);
      if (typeof state.proxyMode === 'string') setProxyMode(state.proxyMode.toUpperCase());
      if (typeof state.tunRunning === 'boolean') {
        setTunStatus((prev: any) => ({ ...prev, running: state.tunRunning, enabled: state.tunRunning }));
        if (state.tunRunning) setIsTUNBusy(false);
        loadInterfaces();
      }
      if (typeof state.tunMessage === 'string') {
        setTunStatus((prev: any) => ({ ...prev, message: state.tunMessage }));
        if (!state.tunRunning && state.tunMessage && state.tunMessage !== 'TUN is not running') {
          setIsTUNBusy(false);
          toast.error(t('dashboard.notifications.tun_failed'), state.tunMessage);
        }
      }
      setTimeout(refresh, 50);
    });

    return () => {
      clearInterval(timer);
      if (unlisten) unlisten();
    };
  }, [isActive, isPageVisible]);

  const handleToggleProxy = async () => {
    if (operatingRef.current) return;
    operatingRef.current = true;
    setIsOperating(true);
    try {
      if (proxyRunning) await StopProxy();
      else await StartProxy();
    } catch (err) {
      const msg = extractErrorMessage(err);
      console.error("[UI] Failed to toggle proxy:", err);
      if (!isAndroid && !proxyRunning && /Only one usage|address already in use|occupied|forbidden by its access permissions|permission denied|access denied/i.test(msg)) {
        try {
          const occupant = await GetPortOccupant(port);
          if (occupant) {
            setPortOccupant(occupant);
            setShowKillDialog(true);
            refresh();
            return;
          }
        } catch { /* ignore */ }
      }
      toast.error(t('dashboard.notifications.proxy_toggle_failed'), msg);
    } finally {
      refresh();
      operatingRef.current = false;
      setIsOperating(false);
    }
  };

  const handleKillAndRetry = async () => {
    if (!portOccupant) return;
    setShowKillDialog(false);
    operatingRef.current = true;
    setIsOperating(true);
    try {
      await KillPortOccupant(port, portOccupant.pid);
      await new Promise(r => setTimeout(r, 400));
      await StartProxy();
    } catch (err) {
      console.error("[UI] Failed to kill and restart proxy:", err);
      toast.error(t('dashboard.notifications.kill_process_failed'), extractErrorMessage(err));
    } finally {
      setPortOccupant(null);
      refresh();
      operatingRef.current = false;
      setIsOperating(false);
    }
  };

  const handleToggleSysProxy = async () => {
    if (operatingRef.current) return;
    operatingRef.current = true;
    setIsOperating(true);
    try {
      if (sysProxyEnabled) await DisableSystemProxy();
      else await EnableSystemProxy();
    } catch (err) {
      console.error("[UI] Failed to toggle system proxy:", err);
      toast.error(t('dashboard.notifications.sys_proxy_failed'), extractErrorMessage(err));
    } finally {
      refresh();
      operatingRef.current = false;
      setIsOperating(false);
    }
  };

  const handleToggleTUN = async () => {
    if (isTUNBusy) return;
    setIsTUNBusy(true);
    const nextEnabled = !tunStatus.running;
    try {
      if (nextEnabled) {
        await StartTUN();
        toast.success(t('dashboard.notifications.tun_updated'), t('dashboard.notifications.tun_starting'));
        const started = await waitForTUNState(true);
        if (!started) {
          toast.error(t('dashboard.notifications.tun_failed'), t('dashboard.notifications.tun_timeout'));
        }
      } else {
        await StopTUN();
        toast.success(t('dashboard.notifications.tun_updated'), t('dashboard.notifications.tun_stopped'));
        await waitForTUNState(false);
      }
    } catch (err) {
      toast.error(t('dashboard.notifications.tun_failed'), extractErrorMessage(err));
    } finally {
      await refresh();
      setIsTUNBusy(false);
    }
  };

  // 轮询 TUN 实际状态。core 侧启动/停止是异步的（IPC 立即返回），
  // 这里必须等到真实状态翻转才算完成，否则按钮会永久停在 busy。
  // 采用递增间隔，避免在 core 正忙于建/删路由时叠加请求压力。
  const waitForTUNState = async (wantRunning: boolean, timeoutMs = 60000) => {
    const deadline = Date.now() + timeoutMs;
    let delay = 300;
    while (Date.now() < deadline) {
      try {
        const state = await GetTUNStatus();
        if (Boolean(state?.running ?? state?.Running) === wantRunning) return true;
      } catch {
        return false;
      }
      await new Promise(r => setTimeout(r, delay));
      delay = Math.min(delay + 200, 1500);
    }
    return false;
  };

  const handleInstallCA = async () => {
    setIsInstallingCert(true);
    try {
      await InstallCA();
      await new Promise(r => setTimeout(r, 2000));
      const ca = await GetCAInstallStatus();
      setCaStatus(ca || { Installed: false });
      if (ca?.Installed) setShowCertModal(false);
    } catch (err) {
      console.error("Failed to install CA:", err);
    } finally {
      setIsInstallingCert(false);
    }
  };

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-hidden">
      <div className="mb-6 flex shrink-0 flex-wrap items-end justify-between gap-4 pt-8">
        <div className="flex items-center gap-2.5">
          <div className="flex rounded-xl border border-accent/10 bg-accent/10 p-1.5 text-accent">
            <Cpu size={20} />
          </div>
          <h2 className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap text-xl font-bold tracking-tight">
            {t('dashboard.title')}
          </h2>
        </div>
        <div className="flex flex-wrap gap-1.5">
          <Button
            data-tut="proxy-toggle"
            isPending={isOperating}
            variant={proxyRunning ? 'danger' : 'primary'}
            size="sm"
            onPress={handleToggleProxy}
          >
            {({ isPending }) => (
              <>
                {isPending ? <Spinner color="current" size="sm" /> : proxyRunning ? <Square size={14} /> : <Play size={14} />}
                {!isPending && (proxyRunning ? t('dashboard.proxy_stop') : t('dashboard.proxy_start'))}
              </>
            )}
          </Button>
          {/* System proxy is a Windows registry feature; Android routes via VpnService instead. */}
          {!isAndroid && (
            <Button
              data-tut="sys-proxy"
              isPending={isOperating}
              variant="outline"
              size="sm"
              className={sysProxyEnabled ? 'border-success/60 bg-success/15 text-success' : ''}
              onPress={handleToggleSysProxy}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <Globe size={14} />}
                  {t('dashboard.sys_proxy')}: {sysProxyEnabled ? t('common.on') : t('common.off')}
                </>
              )}
            </Button>
          )}
          <Button
            isPending={isTUNBusy}
            isDisabled={isTUNBusy || !tunStatus.supported}
            variant="outline"
            size="sm"
            className={tunStatus.running ? 'border-warning/60 bg-warning/15 text-warning' : ''}
            onPress={handleToggleTUN}
          >
            {({ isPending }) => (
              <>
                {isPending ? <Spinner color="current" size="sm" /> : <Globe size={14} />}
                {t('dashboard.tun_status')}: {tunStatus.running ? t('common.on') : t('common.off')}
              </>
            )}
          </Button>
          {/* Outbound interface picker: desktop-only (Android has no
              user-selectable physical interface for TUN). */}
          {!isAndroid && (
          <Tooltip delay={0}>
            <div className="flex items-center gap-1.5">
              <Select
                aria-label={t('dashboard.outbound_interface')}
                className="min-w-60 max-w-[340px] text-[0.8125rem]"
                value={outboundInterface || SMART_IFACE_KEY}
                onChange={(value) => handleInterfaceChange(value === SMART_IFACE_KEY ? '' : String(value))}
                isDisabled={ifaceBusy || interfaces.length === 0}
              >
                <Select.Trigger>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    <ListBox.Item id={SMART_IFACE_KEY} textValue={t('dashboard.outbound_interface_smart')}>
                      <Globe size={14} />
                      {t('dashboard.outbound_interface_smart')}
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                    {physicalInterfaces.length > 0 && (
                    <ListBox.Section>
                      <Header className="text-[0.6875rem] uppercase tracking-wider">
                        {t('dashboard.outbound_interface')}
                      </Header>
                      {physicalInterfaces.map((iface: any) => (
                        <ListBox.Item key={iface.index} id={iface.name} textValue={ifaceLabel(iface)}>
                          <span className="min-w-0 overflow-hidden text-ellipsis">{ifaceLabel(iface)}</span>
                          {iface.smart_selected && (
                            <span className="shrink-0 text-[0.6875rem] text-warning">
                              {t('dashboard.outbound_interface_auto_pick')}
                            </span>
                          )}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      ))}
                    </ListBox.Section>
                    )}
                    {virtualInterfaces.length > 0 && (
                    <ListBox.Section>
                      <Header className="text-[0.6875rem] uppercase tracking-wider">
                        {t('dashboard.outbound_interface_virtual')}
                      </Header>
                      {virtualInterfaces.map((iface: any) => (
                        <ListBox.Item key={iface.index} id={iface.name} textValue={ifaceLabel(iface)}>
                          <span className="min-w-0 overflow-hidden text-ellipsis">{ifaceLabel(iface)}</span>
                          {iface.smart_selected && (
                            <span className="shrink-0 text-[0.6875rem] text-warning">
                              {t('dashboard.outbound_interface_auto_pick')}
                            </span>
                          )}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      ))}
                    </ListBox.Section>
                    )}
                    {ownInterfaces.length > 0 && (
                    <ListBox.Section>
                      <Header className="text-[0.6875rem] uppercase tracking-wider">
                        {t('dashboard.outbound_interface_own')}
                      </Header>
                      {ownInterfaces.map((iface: any) => (
                        <ListBox.Item key={iface.index} id={iface.name} textValue={ifaceLabel(iface)} isDisabled>
                          {ifaceLabel(iface)}
                        </ListBox.Item>
                      ))}
                    </ListBox.Section>
                    )}
                  </ListBox>
                </Select.Popover>
              </Select>
              {ifaceBusy && <Spinner size="sm" />}
            </div>
            <Tooltip.Content showArrow placement="bottom">
              <p>{t('dashboard.outbound_interface_hint')}</p>
            </Tooltip.Content>
          </Tooltip>
          )}
        </div>
      </div>

      <NoticeCenter />

      {migrationReport && !migrationDismissed &&
        ((migrationReport.changes?.length || 0) + (migrationReport.warnings?.length || 0) + (migrationReport.errors?.length || 0) > 0) && (
        <Alert
          className="mx-4 mb-4"
          status={migrationReport.errors?.length ? 'danger' : migrationReport.warnings?.length ? 'warning' : 'accent'}
        >
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>{t('dashboard.migration_report.title')}</Alert.Title>
            {(() => {
              const labels: Record<string, string> = {
                errors: t('dashboard.migration_report.errors'),
                warnings: t('dashboard.migration_report.warnings'),
                changes: t('dashboard.migration_report.changes'),
              };
              return ['errors', 'warnings', 'changes'].map((field) => {
                const items: string[] = Array.isArray(migrationReport[field]) ? migrationReport[field] : [];
                if (items.length === 0) return null;
                return (
                  <div key={field} className="mb-1">
                    <p className="block text-xs font-bold">{labels[field]}</p>
                    {items.map((item: string, i: number) => (
                      <p key={i} className="block text-[11px]">{item}</p>
                    ))}
                  </div>
                );
              });
            })()}
            {Array.isArray(migrationReport.backup_paths) && migrationReport.backup_paths.length > 0 && (
              <p className="mt-1 block text-[10px] opacity-80">
                {t('dashboard.migration_report.backups')}: {migrationReport.backup_paths.join(' · ')}
              </p>
            )}
          </Alert.Content>
          <CloseButton onPress={() => setMigrationDismissed(true)} aria-label={t('common.close')} />
        </Alert>
      )}

      {postUpdateVersion && !postUpdateDismissed && !cache.autoUpdateRules && (
        <Alert className="mx-4 mb-4" status="accent">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>{t('dashboard.post_update.title')}</Alert.Title>
            <Alert.Description>{t('dashboard.post_update.body')}</Alert.Description>
          </Alert.Content>
          <CloseButton onPress={() => setPostUpdateDismissed(true)} aria-label={t('common.close')} />
        </Alert>
      )}

      <div className="min-h-0 w-full grow overflow-x-hidden overflow-y-auto pb-6">
      <div className="grid grid-cols-1 gap-6 md:grid-cols-3">
        <div>
          <div className="ss-card-hover aspect-square rounded-[10%] border border-separator bg-surface p-6 shadow-sm">
            <div className="mb-4 flex items-center gap-2.5">
              <span className="text-accent"><Cpu size={20} /></span>
              <p className="text-sm font-bold uppercase tracking-tight text-muted">
                {t('dashboard.core_status')}
              </p>
            </div>
            <div className="flex flex-col gap-2.5">
              <div className="flex min-w-0 items-center justify-between">
                <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap py-0.5 text-sm text-muted">{t('dashboard.run_status')}</p>
                <span className={`shrink-0 rounded-md px-2 py-0.5 text-xs font-bold uppercase ${proxyRunning ? 'animate-[ss-pulse-glow_2s_ease-in-out_infinite] bg-success text-success-foreground' : 'bg-danger text-danger-foreground'}`}>
                  {proxyRunning ? t('common.running') : t('common.stopped')}
                </span>
              </div>
              <div className="flex min-w-0 items-center justify-between">
                <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap py-0.5 text-sm text-muted">{t('dashboard.work_mode')}</p>
                <p className="shrink-0 text-sm font-bold text-accent">
                  {proxyMode}
                </p>
              </div>
              <div className="flex min-w-0 items-center justify-between">
                <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap py-0.5 text-sm text-muted">{t('dashboard.listen_port')}</p>
                <p className="shrink-0 text-sm font-bold">
                  {port}
                </p>
              </div>
              <div className="flex min-w-0 items-center justify-between">
                <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap py-0.5 text-sm text-muted">{t('dashboard.tun_status')}</p>
                <span className={`shrink-0 rounded-md px-2 py-0.5 text-xs font-bold uppercase ${tunStatus.running ? 'bg-warning text-warning-foreground' : 'bg-surface-hover text-muted'}`}>
                  {tunStatus.running ? t('common.running') : t('common.off')}
                </span>
              </div>
            </div>
          </div>
        </div>

        <div>
          <div className="ss-card-hover aspect-square rounded-[10%] border border-separator bg-surface p-6 shadow-sm">
            <div className="mb-4 flex items-center gap-2.5">
              <span className="text-accent"><Shield size={20} /></span>
              <p className="text-sm font-bold uppercase tracking-tight text-muted">
                {t('dashboard.cert_status')}
              </p>
            </div>
            <div className="flex flex-col gap-2.5">
              <div className={`flex min-w-0 items-center gap-1.5 rounded-xl border p-1.5 ${caStatus.Installed ? 'border-success/60 bg-success text-success-foreground' : 'border-danger/60 bg-danger text-danger-foreground'}`}>
                {caStatus.Installed ? <Shield size={18} /> : <ShieldAlert size={18} />}
                <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap py-0.5 text-xs font-bold">
                  {caStatus.Installed ? t('dashboard.cert_installed') : t('dashboard.cert_not_installed')}
                </p>
              </div>
              <div className="flex min-w-0 items-center justify-between px-1 text-xs font-medium text-muted">
                <p className="max-w-[140px] truncate py-0.5 text-[10px] opacity-60" title={caStatus.CertPath}>
                  {caStatus.CertPath || t('dashboard.path_pending')}
                </p>
                {!isAndroid && (
                <Button
                  variant="tertiary"
                  size="sm"
                  className="shrink-0 gap-1 font-bold text-accent hover:underline"
                  onPress={() => OpenCAFile()}
                >
                  <Search size={14} />
                  {t('common.view')}
                </Button>
                )}
              </div>
            </div>
          </div>
        </div>

        <div>
          <div className="ss-card-hover aspect-square rounded-[10%] border border-separator bg-surface p-6 shadow-sm">
            <div className="mb-4 flex items-center gap-2.5">
              <span className="text-accent"><Shield size={20} /></span>
              <p className="text-sm font-bold uppercase tracking-tight text-muted">
                {t('dashboard.conn_info')}
              </p>
            </div>
            <div className="flex flex-col gap-2.5">
              <div className="flex min-w-0 items-center gap-1.5 rounded-xl border border-accent bg-accent p-1.5">
                <Bolt size={18} aria-hidden className="text-accent-foreground" />
                <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap py-0.5 text-sm font-bold text-accent-foreground">
                  {address}:{port}
                </p>
              </div>
              <div className="flex items-center justify-end px-1 text-xs font-medium text-muted">
                <p className="rounded-md bg-surface-hover px-2 py-0.5 text-[10px] uppercase text-muted">
                  {t('common.ready')}
                </p>
              </div>
            </div>
          </div>
        </div>
      </div>
      </div>

      <Modal isOpen={showCertModal} onClose={() => setShowCertModal(false)} title={t('dashboard.install_cert.title')} maxWidth="md">
        <div className="flex flex-col gap-6 py-2">
          <div className="flex justify-center">
            <div className="flex size-14 items-center justify-center rounded-full bg-accent">
              <Lock size={24} className="text-accent-foreground" />
            </div>
          </div>
          <div className="text-center">
            <h3 className="text-xl font-bold">
              {t('dashboard.install_cert.subtitle')}
            </h3>
          </div>
          <div className="rounded-xl border border-separator bg-background p-4">
            <div className="flex items-start gap-2.5">
              <span className="mt-0.5 text-warning">
                <ShieldAlert size={20} />
              </span>
              <div>
                <p className="text-sm font-bold">
                  {t('dashboard.install_cert.security_alert')}
                </p>
                <p className="block text-xs leading-normal text-muted">
                  {t('dashboard.install_cert.security_desc')}
                </p>
              </div>
            </div>
          </div>
          <div className="flex flex-col gap-2.5 pt-1">
            <Button
              isPending={isInstallingCert}
              variant="primary"
              fullWidth
              onPress={handleInstallCA}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <Download size={16} />}
                  {isInstallingCert ? t('dashboard.install_cert.installing') : t('dashboard.install_cert.install_now')}
                </>
              )}
            </Button>
            <Button onPress={() => setShowCertModal(false)} variant="tertiary" fullWidth>
              {t('dashboard.install_cert.remind_later')}
            </Button>
          </div>
        </div>
      </Modal>

      <Modal isOpen={showKillDialog} onClose={() => setShowKillDialog(false)} title={portOccupant && portOccupant.pid <= 0 ? t('dashboard.port_occupied.title_unavailable') : t('dashboard.port_occupied.title_occupied')} maxWidth="sm"
        footer={portOccupant && portOccupant.pid <= 0 ? (
          <Button variant="primary" size="sm" onPress={() => setShowKillDialog(false)}>
            {t('dashboard.port_occupied.ok')}
          </Button>
        ) : (
          <>
            <Button variant="outline" size="sm" onPress={() => setShowKillDialog(false)}>
              {t('common.cancel')}
            </Button>
            <Button variant="danger" size="sm" onPress={handleKillAndRetry}>
              <ShieldAlert size={16} />
              {t('dashboard.port_occupied.kill_and_retry')}
            </Button>
          </>
        )}>
        <div className="flex items-start gap-2.5">
          <span className="mt-0.5 shrink-0 text-danger">
            <ShieldAlert size={22} />
          </span>
          <div>
            {portOccupant && portOccupant.pid <= 0 ? (
              <>
                <p className="text-sm font-bold text-foreground">
                  {t('dashboard.port_occupied.excluded_range', { port: portOccupant?.port, name: portOccupant?.name })}
                </p>
                <p className="mt-1 block text-xs leading-relaxed text-muted">
                  {t('dashboard.port_occupied.excluded_desc')}
                </p>
              </>
            ) : (
              <>
                <p className="text-sm font-bold text-foreground">
                  {t('dashboard.port_occupied.occupied_by', { port: portOccupant?.port ?? '', name: portOccupant?.name || t('dashboard.port_occupied.unknown_process'), pid: portOccupant?.pid ?? '' })}
                </p>
                <p className="mt-1 block text-xs leading-relaxed text-muted">
                  {t('dashboard.port_occupied.occupied_desc')}
                </p>
              </>
            )}
          </div>
        </div>
      </Modal>
    </div>
  );
};

export default Dashboard;
