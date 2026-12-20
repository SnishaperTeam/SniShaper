import { Call, Events, setTransport } from '@wailsio/runtime';

// True when running inside the Android WebView (WailsJavascriptInterface
// exposes window.wails.invokeAsync). Desktop Wails never defines it, so this
// is the platform discriminator for the single shared frontend build.
export const isAndroid =
  typeof globalThis !== 'undefined' &&
  typeof (globalThis as any).wails !== 'undefined' &&
  typeof (globalThis as any).wails.invokeAsync === 'function';

// Android transport: forward runtime calls to the Kotlin bridge. Only
// installed when the Android bridge is present; desktop keeps the default
// Wails transport untouched.
const installAndroidTransport = () => {
  const native = () => {
    const w = (globalThis as any).wails;
    return w && typeof w.invokeAsync === 'function' ? w : null;
  };

  const pending = new Map<string, { resolve: (v: any) => void; reject: (e: any) => void }>();

  (globalThis as any)._wailsAndroidCallback = (id: string, response: string | null, error: string | null) => {
    const entry = pending.get(id);
    if (!entry) return;
    pending.delete(id);
    if (error) {
      entry.reject(new Error(error));
      return;
    }
    try {
      const envelope = JSON.parse(response ?? '{}');
      if (!envelope.ok) {
        entry.reject(new Error(envelope.error ?? 'unknown runtime call error'));
        return;
      }
      entry.resolve('text' in envelope ? envelope.text : envelope.data);
    } catch (e) {
      entry.reject(e);
    }
  };

  let counter = 0;
  const nextId = () => `snishaper-${Date.now().toString(36)}-${(counter++).toString(36)}`;

  setTransport({
    call(objectID: number, method: number, windowName: string, args: any) {
      return new Promise((resolve, reject) => {
        const bridge = native();
        if (!bridge) {
          reject(new Error('Snishaper native bridge is unavailable'));
          return;
        }
        const id = nextId();
        pending.set(id, { resolve, reject });
        try {
          bridge.invokeAsync(
            id,
            JSON.stringify({
              object: objectID,
              method,
              windowName,
              args: args ?? null,
              clientId: 'snishaper-android',
            }),
          );
        } catch (e) {
          pending.delete(id);
          reject(e);
        }
      });
    },
  });
};

if (isAndroid) installAndroidTransport();

const appCall = (name: string, ...args: any[]) => Call.ByName(`snishaper/app.App.${name}`, ...args);

export const EventsOn = (eventName: string, callback: (data: any) => void) =>
  Events.On(eventName, (event) => callback(event.data));

export const GetAutoStart = () => appCall('GetAutoStart');
export const SetAutoStart = (enabled: boolean) => appCall('SetAutoStart', enabled);
export const GetAutoStartMethod = () => appCall('GetAutoStartMethod');
export const SetAutoStartMethod = (method: string) => appCall('SetAutoStartMethod', method);
export const GetShowMainWindowOnAutoStart = () => appCall('GetShowMainWindowOnAutoStart');
export const SetShowMainWindowOnAutoStart = (enabled: boolean) => appCall('SetShowMainWindowOnAutoStart', enabled);
export const GetAutoEnableProxyOnAutoStart = () => appCall('GetAutoEnableProxyOnAutoStart');
export const SetAutoEnableProxyOnAutoStart = (enabled: boolean) => appCall('SetAutoEnableProxyOnAutoStart', enabled);
export const GetAutoEnableSysProxyOnAutoStart = () => appCall('GetAutoEnableSysProxyOnAutoStart');
export const SetAutoEnableSysProxyOnAutoStart = (enabled: boolean) => appCall('SetAutoEnableSysProxyOnAutoStart', enabled);
export const GetAutoUpdateRules = () => appCall('GetAutoUpdateRules');
export const SetAutoUpdateRules = (enabled: boolean) => appCall('SetAutoUpdateRules', enabled);
export const UpdateRules = () => appCall('UpdateRules');
export const GetLanguage = () => appCall('GetLanguage');
export const SetLanguage = (lang: string) => appCall('SetLanguage', lang);
export const GetTheme = () => appCall('GetTheme');
export const SetTheme = (theme: string) => appCall('SetTheme', theme);
export const GetAppearanceMode = () => appCall('GetAppearanceMode');
export const SetAppearanceMode = (mode: string) => appCall('SetAppearanceMode', mode);
export const GetTUNConfig = () => appCall('GetTUNConfig');
export const UpdateTUNConfig = (cfg: any) => appCall('UpdateTUNConfig', cfg);
export const GetTUNStatus = () => appCall('GetTUNStatus');
export const GetFragmentConfig = () => appCall('GetFragmentConfig');
export const SetFragmentConfig = (cfg: any) => appCall('SetFragmentConfig', cfg);
export const ResetFragmentConfig = () => appCall('ResetFragmentConfig');
export const GetNetworkInterfaces = () => appCall('GetNetworkInterfaces');
export const SetTUNInterface = (name: string) => appCall('SetTUNInterface', name);
export const SetTUNInterfaceExclude = (exclude: string) => appCall('SetTUNInterfaceExclude', exclude);
export const GetIPv6Available = () => appCall('GetIPv6Available');
export const RefreshIPv6Check = () => appCall('RefreshIPv6Check');
export const StartTUN = () => appCall('StartTUN');
export const StopTUN = () => appCall('StopTUN');
export const AddSiteGroup = (sg: any) => appCall('AddSiteGroup', sg);
export const AddUpstream = (u: any) => appCall('AddUpstream', u);
export const ClearLogs = () => appCall('ClearLogs');
export const CleanOldLogs = () => appCall('CleanOldLogs');
export const DeleteECHProfile = (id: string) => appCall('DeleteECHProfile', id);
export const DeleteSiteGroup = (id: string) => appCall('DeleteSiteGroup', id);
export const DeleteUpstream = (id: string) => appCall('DeleteUpstream', id);
export const GetRulesLayerInfo = () => appCall('GetRulesLayerInfo');
export const GetUpstreamSiteGroup = (id: string) => appCall('GetUpstreamSiteGroup', id);
export const RevertSiteGroupToUpstream = (id: string) => appCall('RevertSiteGroupToUpstream', id);
export const RevertUpstreamConfigToUpstream = (id: string) => appCall('RevertUpstreamConfigToUpstream', id);
export const DisableSystemProxy = () => appCall('DisableSystemProxy');
export const EnableSystemProxy = () => appCall('EnableSystemProxy');
export const ExportCert = () => appCall('ExportCert');
export const ExportConfig = () => appCall('ExportConfig');

// 通用文件保存：桌面端弹系统保存对话框；Android 端写入缓存并拉起系统分享。
export const SaveFile = (name: string, content: string) => appCall('SaveFile', name, content);
export const FetchECHConfig = (domain: string, dohURL: string) => appCall('FetchECHConfig', domain, dohURL);
export const ForceFetchCloudflareIPs = () => appCall('ForceFetchCloudflareIPs');
export const GetCACertPEM = () => appCall('GetCACertPEM');
export const GetCACertPath = () => appCall('GetCACertPath');
export const GetCAInstallStatus = () => appCall('GetCAInstallStatus');
export const GetCloseToTray = () => appCall('GetCloseToTray');
export const GetCloudflareConfig = () => appCall('GetCloudflareConfig');
export const GetCloudflareIPStats = () => appCall('GetCloudflareIPStats');
export const GetECHProfiles = () => appCall('GetECHProfiles');
export const GetInstalledCerts = () => appCall('GetInstalledCerts');
export const IsLogCaptureEnabled = () => appCall('IsLogCaptureEnabled');
export const GetListenPort = () => appCall('GetListenPort');
export const GetListenAddress = () => appCall('GetListenAddress');
export const SetListenAddress = (addr: string) => appCall('SetListenAddress', addr);
export const GetPortOccupant = (port: number) => appCall('GetPortOccupant', port);
export const KillPortOccupant = (port: number, pid: number) => appCall('KillPortOccupant', port, pid);
export const OpenLogFile = (name: string) => appCall('OpenLogFile', name);
export const GetLogFiles = () => appCall('GetLogFiles');
export const GetProxyDiagnostics = () => appCall('GetProxyDiagnostics');
export const GetProxyMode = () => appCall('GetProxyMode');
export const GetRecentLogs = (limit: number) => appCall('GetRecentLogs', limit);

// Live connection viewer
export const GetActiveConnections = () => appCall('GetActiveConnections');
export const CloseConnection = (id: number) => appCall('CloseConnection', id);

// Rule match explanation (simulated, same pipeline as live matching)
export const ExplainMatch = (host: string, process: string) => appCall('ExplainMatch', host, process);

// Diagnostic export (sanitized zip for bug reports)
export const PreviewDiagnosticsExport = () => appCall('PreviewDiagnosticsExport');
export const ExportDiagnostics = () => appCall('ExportDiagnostics');
export const RevealDiagnosticsExport = (path: string) => appCall('RevealDiagnosticsExport', path);

// Startup network recovery (leftover system proxy from a crashed run)
export const GetNetworkRecoveryReport = () => appCall('GetNetworkRecoveryReport');

// Configuration profiles (named snapshots of settings + rules)
export const ListProfiles = () => appCall('ListProfiles');
export const GetActiveProfile = () => appCall('GetActiveProfile');
export const CreateProfile = (name: string) => appCall('CreateProfile', name);
export const RenameProfile = (oldName: string, newName: string) => appCall('RenameProfile', oldName, newName);
export const DuplicateProfile = (srcName: string, dstName: string) => appCall('DuplicateProfile', srcName, dstName);
export const DeleteProfile = (name: string) => appCall('DeleteProfile', name);
export const SwitchProfile = (name: string) => appCall('SwitchProfile', name);
export const ExportProfile = (name: string) => appCall('ExportProfile', name);
export const ImportProfile = (bundleJson: string) => appCall('ImportProfile', bundleJson);
export const ImportRulesAsProfile = (name: string, content: string) => appCall('ImportRulesAsProfile', name, content);
export const RevealProfileExport = (path: string) => appCall('RevealProfileExport', path);

export const GetSiteGroups = () => appCall('GetSiteGroups');
export const GetStats = () => appCall('GetStats');
export const GetSystemProxyStatus = () => appCall('GetSystemProxyStatus');
export const GetUpstreams = () => appCall('GetUpstreams');
export const HandleWindowClose = () => appCall('HandleWindowClose');
export const ImportConfig = (content: string) => appCall('ImportConfig', content);
export const ImportConfigWithSummary = (content: string) => appCall('ImportConfigWithSummary', content);
export const InstallCA = () => appCall('InstallCA');
export const IsProxyRunning = () => appCall('IsProxyRunning');
export const OpenCAFile = () => appCall('OpenCAFile');
export const OpenCertDir = () => appCall('OpenCertDir');
export const ProxySelfCheck = () => appCall('ProxySelfCheck');
export const QuitApp = () => appCall('QuitApp');
export const RefreshCloudflareIPPool = () => appCall('RefreshCloudflareIPPool');
export const RegenerateCert = () => appCall('RegenerateCert');
export const RemoveInvalidCFIPs = () => appCall('RemoveInvalidCFIPs');
export const SetCloseToTray = (enabled: boolean) => appCall('SetCloseToTray', enabled);
export const SetListenPort = (port: number) => appCall('SetListenPort', port);

export const SetProxyMode = (mode: string) => appCall('SetProxyMode', mode);
export const StartLogCapture = () => appCall('StartLogCapture');
export const StartProxy = () => appCall('StartProxy');
export const StopLogCapture = () => appCall('StopLogCapture');
export const StopProxy = () => appCall('StopProxy');
export const TriggerCFHealthCheck = () => appCall('TriggerCFHealthCheck');

// Named IP pools (cloudfront, user-defined CDNs)
export const GetIPPools = () => appCall('GetIPPools');
export const UpdateIPPools = (pools: any[]) => appCall('UpdateIPPools', pools);
export const GetIPPoolStats = (name: string) => appCall('GetIPPoolStats', name);
export const ForceFetchIPPoolIPs = (name: string) => appCall('ForceFetchIPPoolIPs', name);
export const RefreshIPPool = (name: string) => appCall('RefreshIPPool', name);
export const RemoveInvalidIPPoolIPs = (name: string) => appCall('RemoveInvalidIPPoolIPs', name);
export const TriggerIPPoolHealthCheck = (name: string) => appCall('TriggerIPPoolHealthCheck', name);
export const UninstallCert = (thumbprint: string) => appCall('UninstallCert', thumbprint);
export const UpdateCloudflareConfig = (cfg: any) => appCall('UpdateCloudflareConfig', cfg);

export const UpdateSiteGroup = (sg: any) => appCall('UpdateSiteGroup', sg);
export const UpdateTrayMenu = () => appCall('UpdateTrayMenu');
export const UpdateUpstream = (u: any) => appCall('UpdateUpstream', u);
export const UpsertECHProfile = (p: any) => appCall('UpsertECHProfile', p);
export const WindowClose = () => appCall('WindowClose');
export const WindowMinimise = () => appCall('WindowMinimise');
export const WindowToggleMaximise = () => appCall('WindowToggleMaximise');
export const GetAutoRoutingConfig = () => appCall('GetAutoRoutingConfig');
export const UpdateAutoRoutingConfig = (cfg: any) => appCall('UpdateAutoRoutingConfig', cfg);
export const GetAutoRoutingStatus = () => appCall('GetAutoRoutingStatus');


export const GetTutorialDone = () => appCall('GetTutorialDone');
export const SetTutorialDone = () => appCall('SetTutorialDone');

// About API
export const GetAppVersion = () => appCall('GetAppVersion');
export const GetReleaseChannel = () => appCall('GetReleaseChannel');
export const CheckUpdate = () => appCall('CheckUpdate');
export const GetUpdateChannel = () => appCall('GetUpdateChannel');
export const SetUpdateChannel = (channel: string) => appCall('SetUpdateChannel', channel);
export const GetDownloadSource = () => appCall('GetDownloadSource');
export const SetDownloadSource = (src: string) => appCall('SetDownloadSource', src);
export const GetCustomDownloadSource = () => appCall('GetCustomDownloadSource');
export const SetCustomDownloadSource = (prefix: string) => appCall('SetCustomDownloadSource', prefix);
export const MeasureDownloadSources = () => appCall('MeasureDownloadSources');
export const GetPendingUpdate = () => appCall('GetPendingUpdate');
// Previous app version when this launch is the first after an update ("" otherwise)
export const GetPostUpdateVersion = () => appCall('GetPostUpdateVersion');
export const DownloadUpdateAsset = (url: string) => appCall('DownloadUpdateAsset', url);
export const CancelUpdateDownload = (assetName: string) => appCall('CancelUpdateDownload', assetName);
export const InstallUpdateAsset = (localPath: string) => appCall('InstallUpdateAsset', localPath);
export const OpenURL = (url: string) => appCall('OpenURL', url);

// Evolution Mode API
export const StartEvolutionTest = (domains: string[], enableIPv6: boolean, candidateIPs: string[], domainFrontingSNIs: string[]) => appCall('StartEvolutionTest', domains, enableIPv6, candidateIPs, domainFrontingSNIs);
export const ResolveEvolutionIPs = (domains: string[], enableIPv6: boolean) => appCall('ResolveEvolutionIPs', domains, enableIPv6);
export const StopEvolutionTest = () => appCall('StopEvolutionTest');
export const ApplyEvolutionRule = (ruleId: string) => appCall('ApplyEvolutionRule', ruleId);
export const GetEvolutionTestStatus = () => appCall('GetEvolutionTestStatus');

// DNS Node API
export const GetDNSNodes = () => appCall('GetDNSNodes');
export const AddDNSNode = (n: any) => appCall('AddDNSNode', n);
export const UpdateDNSNode = (n: any) => appCall('UpdateDNSNode', n);
export const DeleteDNSNode = (id: string) => appCall('DeleteDNSNode', id);
export const SetDNSNodePriority = (id: string, targetIndex: number) => appCall('SetDNSNodePriority', id, targetIndex);
export const TestDNSNode = (nodeID: string) => appCall('TestDNSNode', nodeID);
export const GetDefaultDNSMode = () => appCall('GetDefaultDNSMode');
export const SetDefaultDNSMode = (mode: string) => appCall('SetDefaultDNSMode', mode);
export const GetRespectSystemHosts = () => appCall('GetRespectSystemHosts');
export const SetRespectSystemHosts = (enabled: boolean) => appCall('SetRespectSystemHosts', enabled);

// NAT64 Profile API
export const GetNAT64Profiles = () => appCall('GetNAT64Profiles');
export const AddNAT64Profile = (p: any) => appCall('AddNAT64Profile', p);
export const UpdateNAT64Profile = (p: any) => appCall('UpdateNAT64Profile', p);
export const DeleteNAT64Profile = (id: string) => appCall('DeleteNAT64Profile', id);
export const TestNAT64Profile = (prefix: string) => appCall('TestNAT64Profile', prefix);

// Migration API
export const GetMigrationEnabled = () => appCall('GetMigrationEnabled');
export const SetMigrationEnabled = (enabled: boolean) => appCall('SetMigrationEnabled', enabled);
export const GetMigrationServer = () => appCall('GetMigrationServer');
export const SetMigrationServer = (server: string) => appCall('SetMigrationServer', server);
export const TestMigration = (server: string) => appCall('TestMigration', server);

// Config migration report (startup config load; unrelated to the migration proxy mode)
export const GetLastMigrationReport = () => appCall('GetLastMigrationReport');

// Subscription API
export const GetSubscriptions = () => appCall('GetSubscriptions');
export const AddSubscription = (name: string, url: string) => appCall('AddSubscription', name, url);
export const UpdateSubscription = (id: string) => appCall('UpdateSubscription', id);
export const DeleteSubscription = (id: string) => appCall('DeleteSubscription', id);
export const ActivateSubscription = (id: string) => appCall('ActivateSubscription', id);
export const SelectSubscriptionNode = (subscriptionID: string, group: string, node: string) =>
  appCall('SelectSubscriptionNode', subscriptionID, group, node);
export const GetActiveSubscriptionID = () => appCall('GetActiveSubscriptionID');
export const TestSubscriptionNodeByID = (subscriptionID: string, nodeName: string) =>
  appCall('TestSubscriptionNodeByID', subscriptionID, nodeName) as Promise<number>;
export const TestServiceLatency = (serviceURL: string) =>
  appCall('TestServiceLatency', serviceURL) as Promise<number>;

export const GetNotices = (force: boolean) => appCall('GetNotices', force);

