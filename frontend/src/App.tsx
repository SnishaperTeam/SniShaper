import React, { Suspense, lazy, useState, useEffect, useCallback, useRef, createContext, useContext } from 'react';
import { HashRouter as Router, Routes, Route, Navigate, useLocation } from 'react-router-dom';
import { Box, Button, CssBaseline, ThemeProvider, AppBar, Toolbar, Typography, CircularProgress, IconButton, useColorScheme } from '@mui/material';
import { alpha } from '@mui/material/styles';
import { keyframes } from '@emotion/react';
import Sidebar from './components/Sidebar';
import WindowControls from './components/WindowControls';
import ToastProvider from './components/ToastProvider';
import Footer from './components/Footer';
import DownloadDock from './components/DownloadDock';
import { appTheme, defaultTheme, availableThemes } from './theme';
import {
  GetListenPort, GetListenAddress, GetCloseToTray, GetAutoStart, GetAutoStartMethod,
  GetShowMainWindowOnAutoStart, GetAutoEnableProxyOnAutoStart, GetAutoEnableSysProxyOnAutoStart, GetAutoUpdateRules,
  GetTUNConfig, GetTUNStatus, GetCloudflareConfig,
  GetCAInstallStatus, GetInstalledCerts, GetCloudflareIPStats,
  GetLanguage, GetTheme, SetTheme, GetIPv6Available, GetTutorialDone, GetAppearanceMode, EventsOn,
  GetNetworkRecoveryReport, CheckUpdate, isAndroid
} from './api/bindings';
import { I18nProvider, useTranslation } from './i18n/I18nContext';
import Modal from './components/Modal';
import { toast } from './lib/toast';
import { getDefaultPage } from './lib/userPreferences';
import logoUrl from './assets/logo.svg';
import { Menu } from './lib/icons';

const Welcome = lazy(() => import('./pages/Welcome'));
const Tutorial = lazy(() => import('./components/Tutorial'));

const fadeIn = keyframes`from { opacity: 0; transform: translateY(8px); } to { opacity: 1; transform: translateY(0); }`;

/** Fallback-preserving promise: desktop-only APIs reject on Android (stubbed
 *  in the Kotlin bridge), so never let them break the shared Promise.all. */
const safe = <T,>(p: Promise<T>, fallback: T): Promise<T> => p.catch(() => fallback);

const Dashboard = lazy(() => import('./pages/Dashboard'));
const Proxies = lazy(() => import('./pages/Proxies'));
const SubscriptionProfiles = lazy(() => import('./pages/SubscriptionProfiles'));
const Rules = lazy(() => import('./pages/Rules'));
const Routing = lazy(() => import('./pages/Routing'));
const Logs = lazy(() => import('./pages/Logs'));
const Connections = lazy(() => import('./pages/Connections'));
const Settings = lazy(() => import('./pages/Settings'));
const DNS = lazy(() => import('./pages/DNS'));
const About = lazy(() => import('./pages/About'));
const Evolution = lazy(() => import('./pages/Evolution'));

interface SettingsCache {
  port: number;
  address: string;
  closeToTray: boolean;
  autoStart: boolean;
  autoStartMethod: string;
  showMainOnAutoStart: boolean;
  autoEnableProxyOnAutoStart: boolean;
  autoEnableSysProxyOnAutoStart: boolean;
  autoUpdateRules: boolean;
  tunConfig: any;
  tunStatus: any;
  cfConfig: any;
  caStatus: any;
  installedCerts: any[];
  ipStats: any[];
  language: string;
  themeMode: string;
  ipv6Available: boolean;
  rulesVersion: number;
}

const defaultCache: SettingsCache = {
  port: 8080, address: '127.0.0.1', closeToTray: false, autoStart: false,
  autoStartMethod: 'task',
  showMainOnAutoStart: true, autoEnableProxyOnAutoStart: false,
  autoEnableSysProxyOnAutoStart: true,
  autoUpdateRules: true,
  tunConfig: { enabled: false, mtu: 9000, dns_hijack: true, auto_route: true, strict_route: true },
  tunStatus: { supported: true, running: false, enabled: false, message: '' },
  cfConfig: { api_key: '', auto_update: true },
  caStatus: { Installed: false, CertPath: '', Platform: 'windows' },
  installedCerts: [], ipStats: [],
  language: '',
  themeMode: 'dark',
  ipv6Available: true,
  rulesVersion: 0
};

const SettingsCtx = createContext<{ cache: SettingsCache; updateCache: (patch: Partial<SettingsCache>) => void }>({
  cache: defaultCache,
  updateCache: () => {}
});
export { SettingsCtx };

const App: React.FC = () => {
  const [settingsCache, setSettingsCache] = useState<SettingsCache>({
    ...defaultCache,
    language: localStorage.getItem('language') || '',
    themeMode: (localStorage.getItem('mui-mode') as any) || 'dark'
  });
  const [initialized, setInitialized] = useState(false);
  const [showTutorial, setShowTutorial] = useState(false);
  const [themeId, setThemeId] = useState<string>(() => localStorage.getItem('theme-id') || 'default');
  const activeTheme = availableThemes.find((th) => th.id === themeId)?.theme || defaultTheme;

  useEffect(() => {
    void import('./pages/Dashboard');
    void import('./pages/Proxies');
    void import('./pages/SubscriptionProfiles');
    void import('./pages/Rules');
    void import('./pages/Routing');
    void import('./pages/DNS');
    void import('./pages/Evolution');
    void import('./pages/Logs');
    void import('./pages/Connections');
    void import('./pages/Settings');
    void import('./pages/About');
  }, []);

  useEffect(() => {
    const fastLoad = async () => {
      try {
        const [language, port, address, closeToTray, autoStart, autoStartMethod,
          showMainOnAutoStart, autoEnableProxyOnAutoStart, autoEnableSysProxyOnAutoStart, autoUpdateRules, cfConfig, ipv6Available, savedThemeId] = await Promise.all([
          GetLanguage(), GetListenPort(), GetListenAddress(),
          // Desktop-only settings: safe() falls back on Android where the
          // Kotlin bridge rejects these calls (see EngineBridge stubs).
          safe(GetCloseToTray(), false), safe(GetAutoStart(), false), safe(GetAutoStartMethod(), ''),
          safe(GetShowMainWindowOnAutoStart(), true), safe(GetAutoEnableProxyOnAutoStart(), false), safe(GetAutoEnableSysProxyOnAutoStart(), true),
          GetAutoUpdateRules(), GetCloudflareConfig(), GetIPv6Available(), GetTheme()
        ]);
        if (language) {
          localStorage.setItem('language', language as string);
          try {
            const tutorialDone = await GetTutorialDone();
            if (!tutorialDone) setShowTutorial(true);
          } catch { /* non-fatal */ }
        }
        // settings.json 里的主题 ID 优先于 localStorage 缓存；后端存的是
        // 主题 ID 本身，"dark" 这类历史默认值不在 availableThemes 里会被忽略。
        if (typeof savedThemeId === 'string' && availableThemes.some((th) => th.id === savedThemeId)) {
          setThemeId(savedThemeId);
          localStorage.setItem('theme-id', savedThemeId);
        }
        setSettingsCache(prev => ({
          ...prev,
          language: (language as string) || '',
          port: port ?? prev.port,
          address: typeof address === 'string' && address ? address : prev.address,
          closeToTray: closeToTray ?? prev.closeToTray,
          autoStart: autoStart ?? prev.autoStart,
          autoStartMethod: typeof autoStartMethod === 'string' && autoStartMethod ? autoStartMethod : prev.autoStartMethod,
          showMainOnAutoStart: showMainOnAutoStart ?? prev.showMainOnAutoStart,
          autoEnableProxyOnAutoStart: autoEnableProxyOnAutoStart ?? prev.autoEnableProxyOnAutoStart,
          autoEnableSysProxyOnAutoStart: autoEnableSysProxyOnAutoStart ?? prev.autoEnableSysProxyOnAutoStart,
          autoUpdateRules: autoUpdateRules ?? prev.autoUpdateRules,
          cfConfig: cfConfig || prev.cfConfig,
          ipv6Available: typeof ipv6Available === 'boolean' ? ipv6Available : prev.ipv6Available,
        }));
      } catch { /* ignore */ }
      setInitialized(true);
    };
    const slowLoad = async () => {
      try {
        const [tunConfig, tunStatus, caStatus, installedCerts, ipStats] = await Promise.all([
          GetTUNConfig(), GetTUNStatus(),
          GetCAInstallStatus(), GetInstalledCerts(), GetCloudflareIPStats()
        ]);
        setSettingsCache(prev => ({
          ...prev,
          tunConfig: tunConfig || prev.tunConfig,
          tunStatus: tunStatus || prev.tunStatus,
          caStatus: caStatus || prev.caStatus,
          installedCerts: installedCerts || [],
          ipStats: ipStats || [],
        }));
      } catch { /* ignore */ }
    };
    fastLoad().then(() => slowLoad());
    const unlisten = EventsOn("app:state", (state: any) => {
      if (!state) return;
      const updates: Partial<SettingsCache> = {};
      if (typeof state.listenPort === 'number') {
        updates.port = state.listenPort;
      }
      if (Object.keys(updates).length > 0) {
        setSettingsCache(prev => ({ ...prev, ...updates }));
      }
    });
    const unlisten2 = EventsOn("app:state_changed", (state: any) => {
      if (state && typeof state.ipv6Available === 'boolean') {
        setSettingsCache(prev => ({ ...prev, ipv6Available: state.ipv6Available }));
      }
    });
    return () => {
      if (unlisten) unlisten();
      if (unlisten2) unlisten2();
    };
  }, []);

  const updateSettingsCache = useCallback((patch: Partial<SettingsCache>) => {
    setSettingsCache(prev => ({ ...prev, ...patch }));
  }, []);

  useEffect(() => {
    const onRestartTutorial = () => setShowTutorial(true);
    window.addEventListener('app:restart-tutorial', onRestartTutorial);
    return () => window.removeEventListener('app:restart-tutorial', onRestartTutorial);
  }, []);

  useEffect(() => {
    const shouldAllowNativeMenu = (target: EventTarget | null) => {
      if (!(target instanceof HTMLElement)) return false;
      return Boolean(target.closest('input, textarea, [contenteditable="true"], [data-native-contextmenu="true"]'));
    };
    const handleContextMenu = (event: MouseEvent) => {
      if (shouldAllowNativeMenu(event.target)) return;
      event.preventDefault();
    };
    window.addEventListener('contextmenu', handleContextMenu);
    return () => window.removeEventListener('contextmenu', handleContextMenu);
  }, []);

  return (
    <ThemeProvider theme={activeTheme} defaultMode="system">
      <CssBaseline enableColorScheme />
      <I18nProvider initialLanguage={(settingsCache.language as any) || 'zh'}>
        <AppContent
          settingsCache={settingsCache}
          updateSettingsCache={updateSettingsCache}
          themeId={themeId}
          onThemeChange={(id: string) => {
            setThemeId(id);
            localStorage.setItem('theme-id', id);
            SetTheme(id).catch(() => {});
          }}
          showTutorial={showTutorial}
          onTutorialFinish={() => setShowTutorial(false)}
        />
      </I18nProvider>
    </ThemeProvider>
  );
};

const routeFallback = (
  <Box sx={{ height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center', animation: `${fadeIn} 0.25s ease` }}>
    <CircularProgress size={28} color="primary" />
  </Box>
);

const AppRoutes: React.FC<{ settingsCache: SettingsCache, updateSettingsCache: any, themeId: string, onThemeChange: (id: string) => void }> = ({ settingsCache, updateSettingsCache, themeId, onThemeChange }) => {
  const location = useLocation();
  return (
    <Box key={location.key} sx={{ flexGrow: 1, flexShrink: 1, minHeight: 0, minWidth: 0, display: 'flex', flexDirection: 'column', animation: `${fadeIn} 0.3s cubic-bezier(0.16, 1, 0.3, 1)` }}>
      <SettingsCtx.Provider value={{ cache: settingsCache, updateCache: updateSettingsCache }}>
        <Suspense fallback={routeFallback}>
          <Routes>
            <Route path="/" element={<Navigate to={getDefaultPage()} replace />} />
            <Route path="/dashboard" element={<Dashboard />} />
<Route path="/proxies" element={<Proxies />} />
          <Route path="/subscriptions" element={<SubscriptionProfiles />} />
          <Route path="/rules" element={<Rules />} />
            <Route path="/routing" element={<Routing />} />
            <Route path="/dns" element={<DNS />} />
            <Route path="/evolution" element={<Evolution />} />
            <Route path="/logs" element={<Logs />} />
            <Route path="/connections" element={<Connections />} />
            <Route path="/settings" element={<Settings cache={settingsCache} onCacheUpdate={updateSettingsCache} currentThemeId={themeId} onThemeChange={onThemeChange} />} />
            <Route path="/about" element={<About />} />
          </Routes>
        </Suspense>
      </SettingsCtx.Provider>
    </Box>
  );
};

const AppContent: React.FC<{ settingsCache: SettingsCache, updateSettingsCache: any, themeId: string, onThemeChange: (id: string) => void, showTutorial: boolean, onTutorialFinish: () => void }> = ({ settingsCache, updateSettingsCache, themeId, onThemeChange, showTutorial, onTutorialFinish }) => {
  const { t, setLanguage } = useTranslation();
  useEffect(() => {
    if (settingsCache.language) setLanguage(settingsCache.language as any);
  }, [settingsCache.language, setLanguage]);
  const [glowPos, setGlowPos] = useState({ x: 0.5, y: 0.3 });
  const glowRef = useRef<HTMLDivElement>(null);

  // 启动时自动检查更新（Android 与桌面共用 bindings）：静默执行，发现新版
  // 才提示一次；教程进行中不弹，教程结束后本次挂载内仍会补一次检查。
  const [updateAvailableVersion, setUpdateAvailableVersion] = useState('');
  useEffect(() => {
    if (!settingsCache.language || showTutorial) return;
    const timer = setTimeout(() => {
      CheckUpdate().then((result: any) => {
        if (result?.has_update && result?.latest_version) {
          setUpdateAvailableVersion(String(result.latest_version));
        }
      }).catch(() => { /* best-effort, silent */ });
    }, 3000);
    return () => clearTimeout(timer);
  }, [settingsCache.language, showTutorial]);

// Sidebar visibility on narrow screens (Android WebView build): the adaptive
// Sidebar collapses into a temporary drawer below the md breakpoint and is
// toggled by the ☰ button in the top toolbar. Persisted in localStorage.
const DRAWER_OPEN_KEY = 'sidebar-open';
const [drawerOpen, setDrawerOpen] = useState<boolean>(() => {
  try {
    return localStorage.getItem(DRAWER_OPEN_KEY) === 'true';
  } catch {
    return false;
  }
});

useEffect(() => {
  try {
    localStorage.setItem(DRAWER_OPEN_KEY, drawerOpen ? 'true' : 'false');
  } catch {
    /* storage may be unavailable */
  }
}, [drawerOpen]);

  const handleGlowMove = useCallback((e: React.MouseEvent) => {
    const rect = e.currentTarget.getBoundingClientRect();
    requestAnimationFrame(() => {
      setGlowPos({
        x: (e.clientX - rect.left) / rect.width,
        y: (e.clientY - rect.top) / rect.height,
      });
    });
  }, []);

  const prevIpv6Ref = useRef<boolean | null>(null);
  useEffect(() => {
    const prev = prevIpv6Ref.current;
    prevIpv6Ref.current = settingsCache.ipv6Available;
    if (prev === null || prev === settingsCache.ipv6Available) return;
    if (settingsCache.ipv6Available) {
      toast.success(t('network.ipv6_restored'));
    } else {
      toast.error(t('network.ipv6_disabled'));
    }
  }, [settingsCache.ipv6Available, t]);

  // 启动时后端会检测上次崩溃遗留的系统代理设置；前端挂载且语言就绪后拉取报告并提示。
  const recoveryLanguage = settingsCache.language;
  useEffect(() => {
    if (!recoveryLanguage) return;
    GetNetworkRecoveryReport().then((report: any) => {
      if (!report || !report.detected) return;
      if (report.action === 'recovered') {
        toast.success(t('network.recovery_recovered'), report.server);
      } else if (report.action === 'left') {
        toast.info(t('network.recovery_left'), report.server);
      } else if (report.action === 'error') {
        toast.error(t('network.recovery_failed'), report.error || '');
      }
    }).catch(() => { /* report is best-effort UI */ });
    // 只需在语言就绪后执行一次；报告在后端整个会话期间有效。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [recoveryLanguage]);

  // 外观模式（浅色/深色/跟随系统）以 settings.json 为准；MUI 会先从 localStorage
  // 恢复避免闪烁，后端有已保存值时再覆盖。旧版本未写过该字段时保持本地选择。
  const { setMode } = useColorScheme();
  useEffect(() => {
    GetAppearanceMode().then((m) => {
      if (m === 'light' || m === 'dark' || m === 'system') setMode(m);
    }).catch(() => {});
  }, [setMode]);

  if (!settingsCache.language) {
    return (
      <Suspense fallback={routeFallback}>
        <Welcome onComplete={(lang) => {
          updateSettingsCache({ language: lang });
        }} />
      </Suspense>
    );
  }

  return (
    <Router>
      <Box sx={{ display: 'flex', height: '100vh', width: '100vw', overflow: 'hidden', position: 'relative', userSelect: 'none' }}>
        <ToastProvider />
        <Sidebar open={drawerOpen} onNavigate={() => setDrawerOpen(false)} />
        <Box
          ref={glowRef}
          onMouseMove={handleGlowMove}
          sx={{
            flexGrow: 1, display: 'flex', flexDirection: 'column', position: 'relative', bgcolor: 'background.default', minWidth: 0,
            '&::before': {
              content: '""', position: 'absolute', inset: 0, pointerEvents: 'none', zIndex: 0,
              backgroundImage: (theme: any) => {
                const line = theme.palette.mode === 'dark' ? 'rgba(255,255,255,0.06)' : 'rgba(0,0,0,0.08)';
                const glow = theme.palette.mode === 'dark' ? 'rgba(255,255,255,0.1)' : alpha(theme.palette.primary.main, 0.12);
                return `
                  linear-gradient(${line} 1px, transparent 1px),
                  linear-gradient(90deg, ${line} 1px, transparent 1px),
                  radial-gradient(ellipse 800px 500px at ${glowPos.x * 100}% ${glowPos.y * 100}%, ${glow} 0%, transparent 70%)
                `;
              },
              backgroundSize: '48px 48px, 48px 48px, 100% 100%',
              opacity: 1,
            },
          }}>
          <AppBar position="fixed" sx={{
            zIndex: (theme) => theme.zIndex.drawer + 1,
            bgcolor: (theme) => alpha(theme.palette.background.paper, 0.64),
            backdropFilter: 'blur(20px) saturate(180%)',
            WebkitBackdropFilter: 'blur(20px) saturate(180%)',
            boxShadow: '0 1px 0 rgba(127,127,127,0.12)',
          }}>
            <Toolbar variant="dense" sx={{ '--wails-draggable': 'drag', gap: 1.5 }}>
              <IconButton
                size="small"
                aria-label={t('sidebar.menu_aria')}
                onClick={() => setDrawerOpen((v) => !v)}
                sx={{ color: 'text.primary', display: { xs: 'inline-flex', md: 'none' }, ml: -0.5 }}
              >
                <Menu size={20} />
              </IconButton>
              <Box
                component="img"
                src={logoUrl}
                alt="SniShaper"
                sx={{ width: 22, height: 22, objectFit: 'contain', flexShrink: 0 }}
              />
              <Typography
                variant="subtitle1"
                noWrap
                sx={{
                  fontWeight: 700,
                  letterSpacing: '0.1em',
                  color: 'text.primary',
                  opacity: 0.82,
                  userSelect: 'none',
                }}
              >
                SniShaper
              </Typography>
              <Box sx={{ flexGrow: 1 }} />
              {!isAndroid && <WindowControls />}
            </Toolbar>
          </AppBar>
          <Box component="main" sx={{ flexGrow: 1, pt: { xs: 2, md: 3 }, px: { xs: 2, md: 3 }, pb: 0, overflow: 'hidden', display: 'flex', flexDirection: 'column', position: 'relative', zIndex: 1 }}>
            <Toolbar sx={{ visibility: 'hidden' }} />
            <AppRoutes
              settingsCache={settingsCache}
              updateSettingsCache={updateSettingsCache}
              themeId={themeId}
              onThemeChange={onThemeChange}
            />
            <Footer />
          </Box>
        </Box>
        {showTutorial && (
          <Suspense fallback={null}>
            <Tutorial onFinish={onTutorialFinish} />
          </Suspense>
        )}
        <Modal
          isOpen={!!updateAvailableVersion}
          onClose={() => setUpdateAvailableVersion('')}
          title={t('about.update_available')}
          maxWidth="xs"
          footer={
            <>
              <Button variant="text" onClick={() => setUpdateAvailableVersion('')}>{t('common.cancel')}</Button>
              <Button variant="contained" onClick={() => {
                setUpdateAvailableVersion('');
                window.location.hash = '#/about';
                // HashRouter mounts About asynchronously; defer the event so its
                // listener is registered. Already on About: same behavior as before.
                setTimeout(() => window.dispatchEvent(new Event('app:open-updater')), 0);
              }}>{t('about.download')}</Button>
            </>
          }
        >
          <Typography variant="body2" sx={{ whiteSpace: 'pre-line' }}>
            {t('about.update_available_desc', { version: updateAvailableVersion })}
          </Typography>
        </Modal>
        <DownloadDock />
      </Box>
    </Router>
  );
};

export default App;