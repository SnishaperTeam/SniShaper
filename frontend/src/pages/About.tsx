import React, { useEffect, useState, useRef, useCallback } from 'react';
import { Button, ProgressBar, Spinner } from '@heroui/react';
import { useTranslation } from '../i18n/I18nContext';
import {
  Globe, Link as LinkIcon, Users, Shield, Heart, RefreshCw,
  Download, Sparkles, Bolt, Lock, Code2, RefreshCcw, Megaphone, Map, ExternalLink,
  FolderOpen, AlertCircle
} from '../lib/icons';
import logoUrl from '../assets/logo.svg';
import { GetAppVersion, GetReleaseChannel, GetPendingUpdate, CheckUpdate, OpenURL, DownloadUpdateAsset, InstallUpdateAsset, EventsOn, isAndroid } from '../api/bindings';
import Modal from '../components/Modal';
import { toast } from '../lib/toast';

interface UpdateAsset {
  name: string;
  size: number;
  download_url: string;
  kind: string;
}

interface UpdateResult {
  has_update: boolean;
  latest_version: string;
  channel: string;
  release_name: string;
  assets: UpdateAsset[];
  download_url: string;
  message: string;
  error_detail?: string;
}

const fmtSize = (bytes: number) => {
  if (!bytes || bytes <= 0) return '---';
  if (bytes >= 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${bytes} B`;
};

const fmtSpeed = (bps: number) => {
  if (!bps || bps <= 0) return '';
  if (bps >= 1024 * 1024) return `${(bps / 1024 / 1024).toFixed(1)} MB/s`;
  if (bps >= 1024) return `${(bps / 1024).toFixed(0)} KB/s`;
  return `${bps.toFixed(0)} B/s`;
};

const About: React.FC = () => {
  const { t } = useTranslation();
  const [version, setVersion] = useState<string>('1.29');
  const [checkingUpdate, setCheckingUpdate] = useState<boolean>(false);
  const [showUpdateModal, setShowUpdateModal] = useState<boolean>(false);
  const [showRestartPrompt, setShowRestartPrompt] = useState<boolean>(false);
  const [updateInfo, setUpdateInfo] = useState<UpdateResult | null>(null);
  const [downloadProgress, setDownloadProgress] = useState<number>(0);
  const [downloadSpeed, setDownloadSpeed] = useState<number>(0);
  const [downloadReceived, setDownloadReceived] = useState<number>(0);
  const [downloadTotal, setDownloadTotal] = useState<number>(0);
  const [pendingUpdate, setPendingUpdate] = useState<string | null>(null);
  const [releaseChannel, setReleaseChannel] = useState<string>('stable');
  const [contributors, setContributors] = useState<string>('wuguo13842, Calvin1-tech, lzpls');
  const downloadingRef = useRef<string | null>(null);

  const refreshPending = useCallback(async () => {
    try {
      const p = await GetPendingUpdate();
      setPendingUpdate(p || null);
    } catch { /* ignore */ }
  }, []);

  useEffect(() => {
    GetAppVersion().then((v) => { if (v) setVersion(v); }).catch(() => setVersion('1.29'));
  }, []);

  useEffect(() => {
    GetReleaseChannel().then((c) => { if (c) setReleaseChannel(c); }).catch(() => {});
  }, []);

  useEffect(() => {
    refreshPending();
  }, [refreshPending]);

  useEffect(() => {
    // Show cached contributors immediately; refreshed below when GitHub is reachable.
    try {
      const cached = localStorage.getItem('about.contributors');
      if (cached) setContributors(cached);
    } catch { /* ignore */ }
    fetch('https://api.github.com/repos/SnishaperTeam/SniShaper/contributors?per_page=100')
      .then((r) => (r.ok ? r.json() : Promise.reject(r.status)))
      .then((list: { login: string; type: string }[]) => {
        const names = list.filter((c) => c.type !== 'Bot').map((c) => c.login);
        if (names.length) {
          const joined = names.join(', ');
          try { localStorage.setItem('about.contributors', joined); } catch { /* ignore */ }
          setContributors(joined);
        }
      })
      .catch(() => { /* unreachable: keep cached or static list */ });
  }, []);

  useEffect(() => {
    const off = EventsOn('update:download_progress', (data: any) => {
      if (data && downloadingRef.current && data.asset_name === downloadingRef.current) {
        setDownloadProgress(Math.round(data.percent || 0));
        setDownloadSpeed(data.speed || 0);
        setDownloadReceived(data.received || 0);
        setDownloadTotal(data.total || 0);
      }
    });
    return off;
  }, []);

  const channelMap: Record<string, { key: string; cls: string }> = {
    alpha: { key: 'about.channel_alpha', cls: 'text-danger bg-danger/10' },
    beta: { key: 'about.channel_beta', cls: 'text-warning bg-warning/10' },
    rc: { key: 'about.channel_rc', cls: 'text-accent bg-accent/10' },
    stable: { key: 'about.channel_stable', cls: 'text-success bg-success/10' },
  };
  const channelConf = channelMap[releaseChannel] || channelMap.stable;

  const handleOpenWebsite = () => OpenURL('https://jetcpp.ccwu.cc');
  const handleOpenGitHub = () => OpenURL('https://github.com/SnishaperTeam/SniShaper');
  const handleOpenAdaptation = () => OpenURL('https://github.com/SnishaperTeam/SniShaper/issues/195');
  const handleOpenDevPlan = () => OpenURL('https://github.com/SnishaperTeam/SniShaper/blob/main/todo.md');
  const handleOpenMatrix = () => OpenURL('https://matrix.to/#/!j7cXGinN6v1-6-FyjGKxAfoZrVjzQWRgrOmc3l6zxj4?via=matrix.org');

  const handleCheckUpdate = async () => {
    if (checkingUpdate) return;
    setCheckingUpdate(true);
    try {
      const result: UpdateResult = await CheckUpdate();
      switch (result.message) {
        case 'update_available':
          setUpdateInfo(result);
          setDownloadProgress(0);
          setShowUpdateModal(true);
          break;
        case 'up_to_date':
          toast.success(t('about.up_to_date'), t('about.up_to_date_desc').replace('{version}', version));
          break;
        case 'dev_version':
          toast.info(t('about.dev_version'), t('about.dev_version_desc').replace('{version}', version).replace('{latestVersion}', result.latest_version));
          break;
        case 'no_release_found':
          toast.info(t('about.no_release_found'), t('about.no_release_found_desc'));
          break;
        case 'check_failed':
        default: {
          const errorKey = result.error_detail || 'check_failed';
          const errText = t(`about.${errorKey}`);
          const errorDesc = errText === `about.${errorKey}` ? t('about.check_failed_desc') : errText;
          toast.error(t('about.check_failed'), errorDesc);
          break;
        }
      }
    } catch (error) {
      toast.error(t('about.check_failed'), t('about.check_failed_desc'));
    } finally { setCheckingUpdate(false); }
  };

  const handleInstall = async (localPath: string) => {
    if (!localPath) return;
    try {
      await InstallUpdateAsset(localPath);
      const isArchive = /\.(zip|7z)$/i.test(localPath);
      setShowRestartPrompt(false);
      setPendingUpdate(null);
      setShowUpdateModal(false);
      toast.success(isArchive ? t('about.install_archive_started') : t('about.install_started'));
    } catch (err: any) {
      const msg = String(err?.message || err);
      const keyMap: Record<string, string> = {
        dir_not_writable: t('about.dir_not_writable'),
        extract_failed: t('about.extract_failed'),
        bad_archive: t('about.bad_archive'),
        install_unknown_sources: t('about.install_unknown_sources'),
      };
      toast.error(t('about.install_failed'), keyMap[msg] || msg);
    }
  };

  const handleDownload = async (asset: UpdateAsset) => {
    if (downloadingRef.current) return;
    downloadingRef.current = asset.name;
    setDownloadProgress(0);
    try {
      const result = await DownloadUpdateAsset(asset.download_url);
      await refreshPending();
      toast.success(t('about.download_done'), asset.name);
      if (asset.kind === 'zip' || asset.kind === '7z') {
        setShowRestartPrompt(true);
      } else {
        await handleInstall(result?.local_path || '');
      }
    } catch (err: any) {
      toast.error(t('about.download_failed'), String(err?.message || err));
    } finally {
      downloadingRef.current = null;
    }
  };

  const features = [
    { icon: <Lock size={20} />, title: t('about.feature_ech'), desc: t('about.feature_ech_desc'), cls: 'bg-accent/10 text-accent' },
    { icon: <Bolt size={20} />, title: t('about.feature_fast'), desc: t('about.feature_fast_desc'), cls: 'bg-success/10 text-success' },
    { icon: <Code2 size={20} />, title: t('about.feature_open'), desc: t('about.feature_open_desc'), cls: 'bg-warning/10 text-warning' },
  ];

  const communityCards = [
    { onClick: handleOpenAdaptation, icon: <Megaphone size={24} />, title: t('about.site_adaptation'), desc: t('about.site_adaptation_desc'), action: t('about.participate_now'), cls: 'text-accent', full: false },
    { onClick: handleOpenDevPlan, icon: <Map size={24} />, title: t('about.development_plan'), desc: t('about.development_plan_desc'), action: t('about.view_plan'), cls: 'text-success', full: false },
    { onClick: handleOpenMatrix, icon: <Users size={24} />, title: t('about.matrix'), desc: t('about.matrix_desc'), action: t('about.join_group'), cls: 'text-warning', full: true },
  ];

  const infoCards = [
    { icon: <Heart size={22} />, title: t('about.contributors'), value: contributors, cls: 'bg-success/10 text-success', valueCls: 'text-foreground' },
    { icon: <Users size={22} />, title: t('about.maintainers'), value: 'JetCPP Team, SniShaper Team', cls: 'bg-warning/10 text-warning', valueCls: 'text-foreground' },
    { icon: <Globe size={22} />, title: t('about.website'), value: 'jetcpp.ccwu.cc', cls: 'bg-accent/10 text-accent', valueCls: 'text-accent', onClick: handleOpenWebsite },
    { icon: <RefreshCcw size={22} />, title: 'GitHub', value: 'SnishaperTeam/SniShaper', cls: 'bg-surface-hover text-foreground', valueCls: 'text-foreground', onClick: handleOpenGitHub }
  ];

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-y-auto overflow-x-hidden">
      <div className="mx-auto w-full max-w-4xl grow p-8">
        <div className="relative mb-10 overflow-hidden rounded-3xl border border-separator bg-surface p-8">
          <div className="pointer-events-none absolute inset-0 opacity-50" style={{ background: 'radial-gradient(ellipse at top right, var(--accent-soft), transparent 50%)' }} />
          <div className="relative flex flex-col items-center text-center">
            <div className="relative mb-6">
              <div className="absolute inset-0 rounded-full bg-accent/20 blur-3xl" />
              <img src={logoUrl} alt="SniShaper logo" className="relative size-28 object-contain" style={{ filter: 'drop-shadow(0 10px 30px rgba(33, 150, 243, 0.3))' }} />
            </div>
            <h1 className="mb-1 text-4xl font-black tracking-tight">SniShaper</h1>
            <p className="mb-4 text-lg font-medium text-muted">{t('about.title')}</p>
            <div className="inline-flex items-center gap-3 rounded-full border border-accent/20 bg-accent/10 px-5 py-2.5">
              <Shield size={16} aria-hidden />
              <p className="text-sm font-bold text-accent">{t('about.version')}: {version}</p>
              <span className={`rounded-full px-2 py-0.5 text-[0.6875rem] font-bold tracking-[0.03em] ${channelConf.cls}`}>
                {t(channelConf.key)}
              </span>
            </div>
          </div>
        </div>

        <div className="mb-10 rounded-2xl border border-separator bg-surface p-6">
          <p className="text-center text-[0.9375rem] leading-relaxed text-muted">{t('about.description')}</p>
        </div>

        <div className="mb-10">
          <h2 className="mb-5 flex items-center gap-2 text-lg font-bold">
            <span className="inline-flex text-accent"><Sparkles size={20} aria-hidden /></span>
            {t('about.features')}
          </h2>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
            {features.map((f, i) => (
              <div key={i} className="h-full rounded-2xl border border-separator bg-surface p-6">
                <div className={`flex size-11 items-center justify-center rounded-2xl ${f.cls}`}>{f.icon}</div>
                <p className="mt-4 font-bold">{f.title}</p>
                <p className="mt-1 text-sm leading-relaxed text-muted">{f.desc}</p>
              </div>
            ))}
          </div>
        </div>

        <div className="mb-10">
          <h2 className="mb-5 flex items-center gap-2 text-lg font-bold">
            <span className="inline-flex text-danger"><Heart size={20} aria-hidden /></span>
            {t('about.community')}
          </h2>
          <div className="grid grid-cols-1 gap-5">
            {communityCards.map((c, i) => (
              <div
                key={i}
                role="button"
                tabIndex={0}
                onClick={c.onClick}
                onKeyDown={(e) => e.key === 'Enter' && c.onClick()}
                aria-label={c.title}
                className={`group cursor-pointer rounded-2xl border border-separator bg-surface p-6 transition-all duration-300 hover:-translate-y-0.5 hover:border-accent/30 hover:shadow-lg ${
                  c.full ? '' : 'md:max-w-[calc(50%-0.625rem)]'
                }`}
              >
                <div className="flex items-start gap-4">
                  <div className={`flex items-center justify-center rounded-2xl bg-surface-hover p-3 ${c.cls}`}>{c.icon}</div>
                  <div className="min-w-0 grow">
                    <p className="mb-3 flex max-w-full items-center gap-2 overflow-hidden text-base font-bold text-ellipsis">
                      {c.title}
                      <span className={`inline-flex text-muted opacity-0 transition-opacity duration-300 group-hover:opacity-100`}><ExternalLink size={14} /></span>
                    </p>
                    <p className="mb-3 text-sm leading-relaxed text-muted">{c.desc}</p>
                    <span className={`inline-flex items-center gap-1.5 text-sm font-bold ${c.cls}`}>
                      {c.action}
                      <ExternalLink size={14} />
                    </span>
                  </div>
                </div>
              </div>
            ))}
          </div>
        </div>

        <div className="mb-10 grid grid-cols-1 gap-5 md:grid-cols-2">
          {infoCards.map((c, i) => (
            <div
              key={i}
              {...(c.onClick ? { role: 'button', tabIndex: 0, onClick: c.onClick, onKeyDown: (e: React.KeyboardEvent) => e.key === 'Enter' && c.onClick() } : {})}
              className={`rounded-2xl border border-separator bg-surface p-5 transition-all duration-300 hover:border-accent/30 hover:shadow-lg ${c.onClick ? 'cursor-pointer' : ''}`}
            >
              <div className="flex items-start gap-4">
                <div className={`flex items-center justify-center rounded-2xl p-3 ${c.cls}`}>{c.icon}</div>
                <div className="min-w-0 grow">
                  <p className="mb-3 text-xs font-bold uppercase tracking-[0.05em] text-muted">{c.title}</p>
                  <p className={`text-[0.9375rem] font-semibold leading-snug ${c.valueCls}`}>{c.value}</p>
                </div>
              </div>
            </div>
          ))}
        </div>

        <div className="mb-10 flex flex-wrap justify-center gap-4">
          {/* In-app updater. Desktop: extract & restart; Android: the bridge
              downloads the release APK into the cache and hands it to the
              system package installer (ApkUpdater.kt). */}
          {pendingUpdate ? (
            <Button onPress={() => handleInstall(pendingUpdate)} variant="primary" size="lg">
              <RefreshCw size={18} />
              {isAndroid ? t('about.install_pending_update') : t('about.restart_to_update')}
            </Button>
          ) : (
            <Button onPress={handleCheckUpdate} variant="primary" size="lg" isDisabled={checkingUpdate}>
              {checkingUpdate ? <Spinner size="sm" /> : <RefreshCw size={18} />}
              {checkingUpdate ? t('about.checking') : t('about.check_update')}
            </Button>
          )}
          <Button onPress={handleOpenWebsite} variant="outline" size="lg"><Globe size={18} />{t('about.website')}</Button>
          <Button onPress={handleOpenGitHub} variant="outline" size="lg"><LinkIcon size={18} />GitHub</Button>
          <Button onPress={handleOpenMatrix} variant="outline" size="lg"><Users size={18} />{t('about.matrix')}</Button>
        </div>

        <footer className="pb-4 text-center">
          <p className="block text-xs text-muted">Copyleft 🄯 © 2025-2026 SniShaper Team and JetCPP Team. {t('about.rights_reserved')}</p>
          <p className="mt-2 block text-[0.6875rem] text-muted opacity-60">{t('about.made_with')} ❤️ {t('about.by_community')}</p>
        </footer>
      </div>

      <Modal isOpen={showUpdateModal} onClose={() => setShowUpdateModal(false)} title={t('about.update_available')}>
        <div className="flex flex-col gap-4">
          {updateInfo && (
            <>
              <div className="flex items-start gap-3 rounded-2xl border border-accent/20 bg-accent/10 p-4">
                <span className="mt-0.5 inline-flex shrink-0 text-accent"><Download size={20} aria-hidden /></span>
                <div className="min-w-0">
                  <p className="mb-1 text-sm font-bold">{t('about.update_available')}</p>
                  <p className="text-xs break-all text-muted">
                    {updateInfo.release_name || updateInfo.latest_version}
                  </p>
                  <p className="mt-1 text-[0.6875rem] uppercase tracking-[0.04em] text-muted">
                    {updateInfo.channel} · {updateInfo.latest_version}
                  </p>
                </div>
              </div>

              {updateInfo.assets && updateInfo.assets.length > 0 ? (
                <div className="flex flex-col gap-2">
                  <p className="text-xs font-bold uppercase tracking-[0.05em] text-muted">
                    {t('about.choose_download')}
                  </p>
                  {updateInfo.assets.map((asset) => {
                    const isArchive = asset.kind === 'zip' || asset.kind === '7z';
                    const archiveLabel =
                      asset.kind === 'zip' ? 'about.asset_zip' :
                        asset.kind === '7z' ? 'about.asset_7z' :
                          asset.kind === 'apk' ? 'about.asset_apk' : 'about.asset_exe';
                    const isDownloading = downloadingRef.current === asset.name;
                    return (
                      <div key={asset.name} className="flex items-center justify-between gap-3 rounded-2xl border border-separator bg-surface-hover p-3">
                        <div className="flex min-w-0 grow items-center gap-3">
                          <span className={`flex size-9 shrink-0 items-center justify-center rounded-lg ${isArchive ? 'bg-warning/10 text-warning' : 'bg-accent/10 text-accent'}`}>
                            {isArchive ? <FolderOpen size={18} /> : <Download size={18} />}
                          </span>
                          <div className="min-w-0">
                            <p className="block text-xs font-bold break-all text-foreground">
                              {asset.name}
                            </p>
                            <p className="block text-[0.6875rem] text-muted">
                              {t(archiveLabel)} · {t('about.asset_size')}: {fmtSize(asset.size)}
                            </p>
                          </div>
                        </div>
                        {isDownloading ? (
                          <div className="flex w-32 shrink-0 flex-col items-end gap-1">
                            <div className="flex w-full items-center gap-2">
                              <ProgressBar value={downloadProgress} className="grow" aria-label={t('about.downloading')}>
                                <ProgressBar.Track>
                                  <ProgressBar.Fill />
                                </ProgressBar.Track>
                              </ProgressBar>
                              <p className="shrink-0 text-[0.6875rem] text-muted">
                                {downloadProgress}%
                              </p>
                            </div>
                            <p className="flex gap-2 text-[0.6875rem] text-muted">
                              <span>{fmtSize(downloadReceived)} / {fmtSize(downloadTotal)}</span>
                              {downloadSpeed > 0 && <span className="text-accent">{fmtSpeed(downloadSpeed)}</span>}
                            </p>
                          </div>
                        ) : (
                          <Button size="sm" variant="outline" className="shrink-0" onPress={() => handleDownload(asset)}>
                            <Download size={14} />
                            {t('about.download')}
                          </Button>
                        )}
                      </div>
                    );
                  })}
                </div>
              ) : (
                <div className="flex flex-col items-center gap-2 py-4 text-muted">
                  <AlertCircle size={28} />
                  <p className="text-[0.8125rem] font-bold">{t('about.no_assets')}</p>
                  <p className="text-center text-xs text-muted">{t('about.no_assets_desc')}</p>
                  <Button size="sm" variant="outline" className="mt-2" onPress={() => OpenURL('https://github.com/SnishaperTeam/SniShaper/releases')}>
                    <ExternalLink size={14} />
                    {t('about.open_github')}
                  </Button>
                </div>
              )}

              <div className="flex justify-end gap-3">
                <Button onPress={() => setShowUpdateModal(false)} variant="outline">{t('common.cancel')}</Button>
              </div>
            </>
          )}
        </div>
      </Modal>

      <Modal isOpen={showRestartPrompt} onClose={() => setShowRestartPrompt(false)} title={t('about.download_done')}>
        <div className="flex flex-col gap-4">
          <p className="text-[0.8125rem] leading-relaxed text-muted">{t('about.restart_prompt_desc')}</p>
          <div className="flex justify-end gap-3">
            <Button variant="primary" onPress={() => pendingUpdate && handleInstall(pendingUpdate)}>{t('about.restart_now')}</Button>
            <Button variant="outline" onPress={() => setShowRestartPrompt(false)}>{t('about.restart_later')}</Button>
          </div>
        </div>
      </Modal>
    </div>
  );
};

export default About;
