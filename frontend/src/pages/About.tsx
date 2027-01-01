import React, { useEffect, useState, useRef, useCallback } from 'react';
import { Box, Button, Grid, Typography } from '@mui/material';
import { alpha } from '@mui/material/styles';
import { useTranslation } from '../i18n/I18nContext';
import {
  Globe, Link as LinkIcon, Users, Shield, Heart, RefreshCw,
  Download, Sparkles, Bolt, Lock, Code2, RefreshCcw, Megaphone, Map, ExternalLink,
  FolderOpen, AlertCircle
} from '../lib/icons';
import logoUrl from '../assets/logo.svg';
import { GetAppVersion, GetReleaseChannel, GetPendingUpdate, CheckUpdate, OpenURL, DownloadUpdateAsset, InstallUpdateAsset, EventsOn, isAndroid } from '../api/bindings';
import Modal from '../components/Modal';
import { downloadStore } from '../lib/downloadManager';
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

const softBg = (token: string, opacity: number) => (theme: any) =>
  alpha(theme.palette[token.split('.')[0]][token.split('.')[1]], opacity);

const fmtSize = (bytes: number) => {
  if (!bytes || bytes <= 0) return '---';
  if (bytes >= 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${bytes} B`;
};

const About: React.FC = () => {
  const { t } = useTranslation();
  const [version, setVersion] = useState<string>('1.29');
  const [checkingUpdate, setCheckingUpdate] = useState<boolean>(false);
  const [showUpdateModal, setShowUpdateModal] = useState<boolean>(false);
  const [showRestartPrompt, setShowRestartPrompt] = useState<boolean>(false);
  const [updateInfo, setUpdateInfo] = useState<UpdateResult | null>(null);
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

  // 进度展示统一在右下角下载管理器（DownloadDock），这里不再消费
  // update:download_progress 事件。

  const channelMap: Record<string, { key: string; color: string }> = {
    alpha: { key: 'about.channel_alpha', color: 'error.main' },
    beta: { key: 'about.channel_beta', color: 'warning.main' },
    rc: { key: 'about.channel_rc', color: 'primary.main' },
    stable: { key: 'about.channel_stable', color: 'success.main' },
  };
  const channelConf = channelMap[releaseChannel] || channelMap.stable;

  const handleOpenWebsite = () => OpenURL('https://snishaperteam.dpdns.org');
  const handleOpenGitHub = () => OpenURL('https://github.com/SnishaperTeam/SniShaper');
  const handleOpenAdaptation = () => OpenURL('https://github.com/SnishaperTeam/SniShaper/issues/195');
  const handleOpenDevPlan = () => OpenURL('https://github.com/SnishaperTeam/SniShaper/blob/main/todo.md');
  const handleOpenMatrix = () => OpenURL('https://matrix.to/#/!j7cXGinN6v1-6-FyjGKxAfoZrVjzQWRgrOmc3l6zxj4?via=matrix.org');
  const handleOpenAfdian = () => OpenURL('https://afdian.com/a/Snishaper');

  const handleCheckUpdate = async () => {
    if (checkingUpdate) return;
    setCheckingUpdate(true);
    try {
      const result: UpdateResult = await CheckUpdate();
      switch (result.message) {
        case 'update_available':
          setUpdateInfo(result);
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

  // 启动自动检查发现新版时，App 弹提示并把用户带到这里，直接跑一次检查
  // 展示更新弹窗（替代旧的证书弹窗同期的启动行为）。
  const checkRef = useRef(handleCheckUpdate);
  checkRef.current = handleCheckUpdate;
  useEffect(() => {
    const open = () => { checkRef.current(); };
    window.addEventListener('app:open-updater', open);
    return () => window.removeEventListener('app:open-updater', open);
  }, []);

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

  // 下载交给右下角下载管理器：注册任务 → 关闭选择弹窗 → 后台跑完管线
  // （下载完成仍按原逻辑走安装/重启提示）。取消由管理器发起，管线拒绝
  // 被吞掉不再按失败提示。
  const handleDownload = (asset: UpdateAsset) => {
    if (downloadingRef.current) return;
    downloadingRef.current = asset.name;
    downloadStore.start({ id: asset.name, name: asset.name, url: asset.download_url, sourceKey: 'downloads.origin_update' });
    setShowUpdateModal(false);
    toast.info(t('downloads.started'), asset.name);
    void (async () => {
      try {
        const result = await DownloadUpdateAsset(asset.download_url);
        downloadStore.finish(asset.name);
        await refreshPending();
        toast.success(t('about.download_done'), asset.name);
        if (asset.kind === 'zip' || asset.kind === '7z') {
          setShowRestartPrompt(true);
        } else {
          await handleInstall(result?.local_path || '');
        }
      } catch (err: any) {
        if (!downloadStore.cancelled(asset.name)) {
          downloadStore.fail(asset.name);
          toast.error(t('about.download_failed'), String(err?.message || err));
        }
      } finally {
        downloadingRef.current = null;
      }
    })();
  };

  const features = [
    { icon: <Lock size={20} />, title: t('about.feature_ech'), desc: t('about.feature_ech_desc'), color: 'primary.main' },
    { icon: <Bolt size={20} />, title: t('about.feature_fast'), desc: t('about.feature_fast_desc'), color: 'success.main' },
    { icon: <Code2 size={20} />, title: t('about.feature_open'), desc: t('about.feature_open_desc'), color: 'warning.main' },
  ];

  const communityCards = [
    { onClick: handleOpenAdaptation, icon: <Megaphone size={24} />, title: t('about.site_adaptation'), desc: t('about.site_adaptation_desc'), action: t('about.participate_now'), color: 'primary.main', full: false },
    { onClick: handleOpenDevPlan, icon: <Map size={24} />, title: t('about.development_plan'), desc: t('about.development_plan_desc'), action: t('about.view_plan'), color: 'success.main', full: false },
    { onClick: handleOpenMatrix, icon: <Users size={24} />, title: t('about.matrix'), desc: t('about.matrix_desc'), action: t('about.join_group'), color: 'warning.main', full: true },
    { onClick: handleOpenAfdian, icon: <Heart size={24} />, title: t('about.sponsor'), desc: t('about.sponsor_desc'), action: t('about.sponsor_action'), color: 'error.main', full: true },
  ];

  const infoCards = [
    { icon: <Heart size={22} />, title: t('about.contributors'), value: contributors, color: 'success.main', valueColor: 'text.primary' },
    { icon: <Users size={22} />, title: t('about.maintainers'), value: 'JetCPP Team, SniShaper Team', color: 'warning.main', valueColor: 'text.primary' },
    { icon: <Globe size={22} />, title: t('about.website'), value: 'snishaperteam.dpdns.org', color: 'primary.main', valueColor: 'primary.main', onClick: handleOpenWebsite },
    { icon: <RefreshCcw size={22} />, title: 'GitHub', value: 'SnishaperTeam/SniShaper', color: 'text.primary', valueColor: 'text.primary', onClick: handleOpenGitHub }
  ];

  return (
    <Box sx={{ flexGrow: 1, minHeight: 0, width: '100%', display: 'flex', flexDirection: 'column', overflowY: 'auto', overflowX: 'hidden' }}>
      <Box sx={{ flex: 1, p: 4, maxWidth: '64rem', mx: 'auto', width: '100%' }}>
        <Box sx={{ position: 'relative', mb: 6, p: 4, borderRadius: 3, border: 1, borderColor: 'divider', overflow: 'hidden', background: (theme) => `linear-gradient(135deg, ${alpha(theme.palette.primary.main, 0.05)}, ${theme.palette.background.paper}, ${alpha(theme.palette.primary.main, 0.05)})` }}>
          <Box sx={{ position: 'absolute', inset: 0, opacity: 0.5, background: (theme) => `radial-gradient(ellipse at top right, ${alpha(theme.palette.primary.main, 0.08)}, transparent 50%)` }} />
          <Box sx={{ position: 'relative', display: 'flex', flexDirection: 'column', alignItems: 'center', textAlign: 'center' }}>
            <Box sx={{ position: 'relative', mb: 3 }}>
              <Box sx={{ position: 'absolute', inset: 0, borderRadius: '50%', bgcolor: (theme) => alpha(theme.palette.primary.main, 0.2), filter: 'blur(24px)' }} />
              <Box component="img" src={logoUrl} alt="SniShaper logo" sx={{ position: 'relative', width: 112, height: 112, objectFit: 'contain', filter: 'drop-shadow(0 10px 30px rgba(33, 150, 243, 0.3))' }} />
            </Box>
            <Typography variant="h1" sx={{ fontSize: '2.25rem', fontWeight: 900, color: 'text.primary', mb: 0.5, letterSpacing: '-0.025em' }}>SniShaper</Typography>
            <Typography sx={{ fontSize: '1.125rem', fontWeight: 500, color: 'text.secondary', mb: 2 }}>{t('about.title')}</Typography>
            <Box sx={{ display: 'inline-flex', alignItems: 'center', gap: 1.5, px: 2.5, py: 1.25, borderRadius: '999px', bgcolor: (theme) => alpha(theme.palette.primary.main, 0.1), border: 1, borderColor: (theme) => alpha(theme.palette.primary.main, 0.2) }}>
              <Shield size={16} aria-hidden />
              <Typography variant="body2" sx={{ fontWeight: 700, color: 'primary.main' }}>{t('about.version')}: {version}</Typography>
              <Box component="span" sx={{ px: 1, py: 0.25, borderRadius: '999px', fontSize: '0.6875rem', fontWeight: 700, letterSpacing: '0.03em', color: channelConf.color, bgcolor: (theme) => {
                const parts = channelConf.color.split('.');
                return alpha((theme.palette as any)[parts[0]]?.[parts[1]] ?? theme.palette.primary.main, 0.12);
              } }}>
                {t(channelConf.key)}
              </Box>
            </Box>
          </Box>
        </Box>

        <Box sx={{ mb: 5, p: 3, borderRadius: 2, bgcolor: 'background.paper', border: 1, borderColor: 'divider' }}>
          <Typography sx={{ color: 'text.secondary', textAlign: 'center', lineHeight: 1.625, fontSize: '0.9375rem' }}>{t('about.description')}</Typography>
        </Box>

        <Box sx={{ mb: 5 }}>
          <Typography variant="h2" sx={{ fontSize: '1.125rem', fontWeight: 700, color: 'text.primary', mb: 2.5, display: 'flex', alignItems: 'center', gap: 1 }}>
            <Box component="span" sx={{ display: 'inline-flex', color: 'primary.main' }}><Sparkles size={20} aria-hidden /></Box>
            {t('about.features')}
          </Typography>
          <Grid container spacing={2}>
            {features.map((f, i) => (
              <Grid key={i} size={{ xs: 12, md: 4 }}>
                <Box sx={{ height: '100%', p: 3, borderRadius: 2, bgcolor: 'background.paper', border: 1, borderColor: 'divider' }}>
                  <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', width: 44, height: 44, borderRadius: 2, bgcolor: softBg(f.color, 0.1), color: f.color }}>{f.icon}</Box>
                  <Typography sx={{ mt: 2, fontWeight: 700, color: 'text.primary' }}>{f.title}</Typography>
                  <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, lineHeight: 1.625 }}>{f.desc}</Typography>
                </Box>
              </Grid>
            ))}
          </Grid>
        </Box>

        <Box sx={{ mb: 5 }}>
          <Typography variant="h2" sx={{ fontSize: '1.125rem', fontWeight: 700, color: 'text.primary', mb: 2.5, display: 'flex', alignItems: 'center', gap: 1 }}>
            <Box component="span" sx={{ display: 'inline-flex', color: 'error.main' }}><Heart size={20} aria-hidden /></Box>
            {t('about.community')}
          </Typography>
          <Grid container spacing={2.5}>
            {communityCards.map((c, i) => (
              <Grid key={i} size={{ xs: 12, md: c.full ? 12 : 6 }}>
                <Box
                  role="button"
                  tabIndex={0}
                  onClick={c.onClick}
                  onKeyDown={(e) => e.key === 'Enter' && c.onClick()}
                  aria-label={c.title}
                  sx={{
                    p: 3,
                    borderRadius: 2,
                    cursor: 'pointer',
                    border: 1,
                    borderColor: 'divider',
                    transition: 'all 0.3s',
                    background: (theme: any) => `linear-gradient(135deg, ${alpha(theme.palette[c.color.split('.')[0]][c.color.split('.')[1]], 0.05)}, ${theme.palette.background.paper})`,
                    '--reveal': 0,
                    '--chip-bg': softBg(c.color, 0.1),
                    '&:hover': {
                      borderColor: softBg(c.color, 0.3),
                      boxShadow: 8,
                      transform: 'translateY(-2px)',
                      '--reveal': 1,
                      '--chip-bg': softBg(c.color, 0.15),
                    },
                  }}
                >
                  <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 2 }}>
                    <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', p: 1.5, borderRadius: 2, bgcolor: 'var(--chip-bg)', color: c.color, transition: 'background-color 0.3s' }}>{c.icon}</Box>
                    <Box sx={{ flex: 1, minWidth: 0 }}>
                      <Typography sx={{ fontSize: '1rem', fontWeight: 700, color: 'text.primary', mb: 0.75, display: 'flex', alignItems: 'center', gap: 1, overflow: 'hidden', textOverflow: 'ellipsis', maxWidth: '100%' }}>
                        {c.title}
                        <Box component="span" sx={{ display: 'inline-flex', color: 'text.secondary', opacity: 'var(--reveal, 0)', transition: 'opacity 0.3s' }}><ExternalLink size={14} /></Box>
                      </Typography>
                      <Typography sx={{ fontSize: '0.875rem', color: 'text.secondary', mb: 1.5, lineHeight: 1.625 }}>{c.desc}</Typography>
                      <Box component="span" sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.75, fontSize: '0.875rem', fontWeight: 700, color: c.color }}>
                        {c.action}
                        <ExternalLink size={14} />
                      </Box>
                    </Box>
                  </Box>
                </Box>
              </Grid>
            ))}
          </Grid>
        </Box>

        <Grid container spacing={2.5} sx={{ mb: 5 }}>
          {infoCards.map((c, i) => (
            <Grid key={i} size={{ xs: 12, md: 6 }}>
              <Box
                {...(c.onClick ? { role: 'button', tabIndex: 0, onClick: c.onClick, onKeyDown: (e: React.KeyboardEvent) => e.key === 'Enter' && c.onClick() } : {})}
                sx={{
                  p: 2.5,
                  borderRadius: 2,
                  bgcolor: 'background.paper',
                  border: 1,
                  borderColor: 'divider',
                  transition: 'all 0.3s',
                  ...(c.onClick ? { cursor: 'pointer' } : {}),
                  '--chip-bg': softBg(c.color, 0.1),
                  '&:hover': {
                    borderColor: softBg(c.color, 0.3),
                    boxShadow: 8,
                    '--chip-bg': softBg(c.color, 0.15),
                  },
                }}
              >
                <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 2 }}>
                  <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', p: 1.5, borderRadius: 2, bgcolor: 'var(--chip-bg)', color: c.color, transition: 'background-color 0.3s' }}>{c.icon}</Box>
                  <Box sx={{ flex: 1, minWidth: 0 }}>
                    <Typography sx={{ fontSize: '0.75rem', fontWeight: 700, color: 'text.secondary', textTransform: 'uppercase', letterSpacing: '0.05em', mb: 0.75 }}>{c.title}</Typography>
                    <Typography sx={{ fontSize: '0.9375rem', fontWeight: 600, color: c.valueColor, lineHeight: 1.375 }}>{c.value}</Typography>
                  </Box>
                </Box>
              </Box>
            </Grid>
          ))}
        </Grid>

        <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'center', gap: 2, mb: 6 }}>
          {/* In-app updater. Desktop: extract & restart; Android: the bridge
              downloads the release APK into the cache and hands it to the
              system package installer (ApkUpdater.kt). */}
          {pendingUpdate ? (
            <Button onClick={() => handleInstall(pendingUpdate)} variant="contained" size="large" startIcon={<RefreshCw size={18} />}>
              {isAndroid ? t('about.install_pending_update') : t('about.restart_to_update')}
            </Button>
          ) : (
            <Button onClick={handleCheckUpdate} variant="contained" size="large" loading={checkingUpdate} loadingPosition="start" startIcon={checkingUpdate ? undefined : <RefreshCw size={18} />}>
              {checkingUpdate ? t('about.checking') : t('about.check_update')}
            </Button>
          )}
          <Button onClick={handleOpenWebsite} variant="outlined" size="large" startIcon={<Globe size={18} />}>{t('about.website')}</Button>
          <Button onClick={handleOpenGitHub} variant="outlined" size="large" startIcon={<LinkIcon size={18} />}>GitHub</Button>
          <Button onClick={handleOpenMatrix} variant="outlined" size="large" startIcon={<Users size={18} />}>{t('about.matrix')}</Button>
        </Box>

        <Box component="footer" sx={{ textAlign: 'center', pb: 2 }}>
          <Typography variant="caption" sx={{ display: 'block', fontSize: '0.75rem', color: 'text.secondary' }}>Copyleft 🄯 © 2025-2026 SniShaper Team and JetCPP Team. {t('about.rights_reserved')}</Typography>
          <Typography variant="caption" sx={{ display: 'block', fontSize: '0.6875rem', color: 'text.secondary', opacity: 0.6, mt: 1 }}>{t('about.made_with')} ❤️ {t('about.by_community')}</Typography>
        </Box>
      </Box>

      <Modal isOpen={showUpdateModal} onClose={() => setShowUpdateModal(false)} title={t('about.update_available')}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          {updateInfo && (
            <>
              <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 1.5, p: 2, bgcolor: (theme) => alpha(theme.palette.primary.main, 0.1), border: 1, borderColor: (theme) => alpha(theme.palette.primary.main, 0.2), borderRadius: 2 }}>
                <Box component="span" sx={{ display: 'inline-flex', color: 'primary.main', flexShrink: 0, mt: 0.25 }}><Download size={20} aria-hidden /></Box>
                <Box sx={{ minWidth: 0 }}>
                  <Typography sx={{ fontSize: '0.875rem', fontWeight: 700, color: 'text.primary', mb: 0.5 }}>{t('about.update_available')}</Typography>
                  <Typography sx={{ fontSize: '0.75rem', color: 'text.secondary', wordBreak: 'break-all' }}>
                    {updateInfo.release_name || updateInfo.latest_version}
                  </Typography>
                  <Typography sx={{ fontSize: '0.6875rem', color: 'text.secondary', mt: 0.5, textTransform: 'uppercase', letterSpacing: '0.04em' }}>
                    {updateInfo.channel} · {updateInfo.latest_version}
                  </Typography>
                </Box>
              </Box>

              {updateInfo.assets && updateInfo.assets.length > 0 ? (
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
                  <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.secondary', textTransform: 'uppercase', letterSpacing: '0.05em' }}>
                    {t('about.choose_download')}
                  </Typography>
                  {updateInfo.assets.map((asset) => {
                    const isArchive = asset.kind === 'zip' || asset.kind === '7z';
                    const archiveLabel =
                      asset.kind === 'zip' ? 'about.asset_zip' :
                        asset.kind === '7z' ? 'about.asset_7z' :
                          asset.kind === 'apk' ? 'about.asset_apk' : 'about.asset_exe';
                    const isDownloading = downloadingRef.current === asset.name;
                    return (
                      <Box key={asset.name} sx={{ p: 1.5, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1.5, border: 1, borderColor: 'divider', borderRadius: 1.5, bgcolor: 'background.default' }}>
                        <Box sx={{ display: 'flex', gap: 1.5, alignItems: 'center', minWidth: 0, flex: 1 }}>
                          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', width: 36, height: 36, borderRadius: 1, flexShrink: 0, bgcolor: isArchive ? 'rgba(234,179,8,0.12)' : 'rgba(33,150,243,0.12)', color: isArchive ? 'warning.main' : 'primary.main' }}>
                            {isArchive ? <FolderOpen size={18} /> : <Download size={18} />}
                          </Box>
                          <Box sx={{ minWidth: 0 }}>
                            <Typography sx={{ fontSize: '0.75rem', fontWeight: 'bold', color: 'text.primary', wordBreak: 'break-all', display: 'block' }}>
                              {asset.name}
                            </Typography>
                            <Typography variant="caption" sx={{ fontSize: '0.6875rem', color: 'text.secondary', display: 'block' }}>
                              {t(archiveLabel)} · {t('about.asset_size')}: {fmtSize(asset.size)}
                            </Typography>
                          </Box>
                        </Box>
                        {isDownloading ? (
                          <Button size="small" variant="outlined" disabled sx={{ flexShrink: 0 }}>
                            {t('about.downloading')}
                          </Button>
                        ) : (
                          <Button size="small" variant="outlined" startIcon={<Download size={14} />} sx={{ flexShrink: 0 }} onClick={() => handleDownload(asset)}>
                            {t('about.download')}
                          </Button>
                        )}
                      </Box>
                    );
                  })}
                </Box>
              ) : (
                <Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 1, py: 2, color: 'text.secondary' }}>
                  <AlertCircle size={28} />
                  <Typography sx={{ fontSize: '0.8125rem', fontWeight: 700 }}>{t('about.no_assets')}</Typography>
                  <Typography sx={{ fontSize: '0.75rem', color: 'text.secondary', textAlign: 'center' }}>{t('about.no_assets_desc')}</Typography>
                  <Button size="small" variant="outlined" sx={{ mt: 1 }} startIcon={<ExternalLink size={14} />} onClick={() => OpenURL('https://github.com/SnishaperTeam/SniShaper/releases')}>
                    {t('about.open_github')}
                  </Button>
                </Box>
              )}

              <Box sx={{ display: 'flex', gap: 1.5, justifyContent: 'flex-end' }}>
                <Button onClick={() => setShowUpdateModal(false)} variant="outlined">{t('common.cancel')}</Button>
              </Box>
            </>
          )}
        </Box>
      </Modal>

      <Modal isOpen={showRestartPrompt} onClose={() => setShowRestartPrompt(false)} title={t('about.download_done')}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Typography sx={{ fontSize: '0.8125rem', color: 'text.secondary', lineHeight: 1.625 }}>{t('about.restart_prompt_desc')}</Typography>
          <Box sx={{ display: 'flex', gap: 1.5, justifyContent: 'flex-end' }}>
            <Button variant="contained" onClick={() => pendingUpdate && handleInstall(pendingUpdate)}>{t('about.restart_now')}</Button>
            <Button variant="outlined" onClick={() => setShowRestartPrompt(false)}>{t('about.restart_later')}</Button>
          </Box>
        </Box>
      </Modal>
    </Box>
  );
};

export default About;
