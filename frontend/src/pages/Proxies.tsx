import React, { useState, useEffect, useContext, useRef } from 'react';
import {
  Delete, Shield, Bolt, Lock, History, AddCircle, Globe, Activity, AlertCircle
} from '../lib/icons';
import {
  GetECHProfiles, DeleteECHProfile, GetNAT64Profiles, DeleteNAT64Profile, TestNAT64Profile,
  GetMigrationServer, SetMigrationServer, TestMigration
} from '../api/bindings';
import {
  Box, Typography, Button, IconButton, TextField, Grid, useColorScheme,
} from '@mui/material';
import { alpha } from '@mui/material/styles';
import Modal from '../components/Modal';
import ECHProfileForm from '../components/ECHProfileForm';
import NAT64ProfileForm from '../components/NAT64ProfileForm';
import { useTranslation } from '../i18n/I18nContext';
import { toast } from '../lib/toast';
import { SettingsCtx } from '../App';

const Proxies: React.FC = () => {
  const { t } = useTranslation();
  const { mode } = useColorScheme();
  const { cache } = useContext(SettingsCtx);
  const ipv6Available = cache.ipv6Available !== false;
  const [echProfiles, setEchProfiles] = useState<any[]>([]);
  const [nat64Profiles, setNat64Profiles] = useState<any[]>([]);

  const [isModalOpen, setIsModalOpen] = useState(false);
  const [editingProfile, setEditingProfile] = useState<any>(null);

  const [isNAT64ModalOpen, setIsNAT64ModalOpen] = useState(false);
  const [editingNAT64, setEditingNAT64] = useState<any>(null);

  const [testingMap, setTestingMap] = useState<Record<string, boolean>>({});
  const [testResults, setTestResults] = useState<Record<string, string>>({});

  const [migrationServer, setMigrationServerState] = useState('');
  const [migrationServerInput, setMigrationServerInput] = useState('');
  const migrationInputDirtyRef = useRef(false);
  const [migrationSaving, setMigrationSaving] = useState(false);
  const [migrationTesting, setMigrationTesting] = useState(false);

  const loadData = async () => {
    try {
      const [e, n, ms] = await Promise.all([GetECHProfiles(), GetNAT64Profiles(), GetMigrationServer()]);
      setEchProfiles(e || []);
      setNat64Profiles(n || []);
      setMigrationServerState(String(ms || ''));
      if (!migrationInputDirtyRef.current) {
        setMigrationServerInput(String(ms || ''));
      }
    } catch { /* backend busy */ }
  };

  const handleTestNAT64 = async (profile: any, e: React.MouseEvent) => {
    e.stopPropagation();
    const id = profile.id;
    setTestingMap((prev) => ({ ...prev, [id]: true }));
    setTestResults((prev) => ({ ...prev, [id]: '' }));
    try {
      const ms = await TestNAT64Profile(profile.prefix);
      setTestResults((prev) => ({ ...prev, [id]: `${ms} ms` }));
      toast.success(t('proxies.notifications.connect_success', { name: profile.name, ms }));
    } catch (err: any) {
      const errMsg = err?.message || String(err);
      setTestResults((prev) => ({ ...prev, [id]: t('common.failed') }));
      toast.error(t('proxies.notifications.connect_failed', { name: profile.name, error: errMsg }));
    } finally {
      setTestingMap((prev) => ({ ...prev, [id]: false }));
    }
  };

  useEffect(() => {
    loadData();
    const timer = setInterval(loadData, 3000);
    return () => clearInterval(timer);
  }, []);

  const handleAddProfile = () => { setEditingProfile(null); setIsModalOpen(true); };
  const handleEditProfile = (profile: any) => { setEditingProfile(profile); setIsModalOpen(true); };
  const handleDeleteProfile = async (id: string, e: React.MouseEvent) => {
    e.stopPropagation();
    if (confirm(t('proxies.delete_confirm'))) { await DeleteECHProfile(id); loadData(); }
  };
  const handleFormSuccess = () => { setIsModalOpen(false); loadData(); };

  const handleAddNAT64 = () => { setEditingNAT64(null); setIsNAT64ModalOpen(true); };
  const handleEditNAT64 = (profile: any) => { setEditingNAT64(profile); setIsNAT64ModalOpen(true); };
  const handleDeleteNAT64 = async (id: string, e: React.MouseEvent) => {
    e.stopPropagation();
    if (confirm(t('proxies.delete_nat64_confirm'))) { await DeleteNAT64Profile(id); loadData(); }
  };
  const handleNAT64FormSuccess = () => { setIsNAT64ModalOpen(false); loadData(); };

  const handleSaveMigration = async () => {
    setMigrationSaving(true);
    try {
      await SetMigrationServer(migrationServerInput.trim());
      migrationInputDirtyRef.current = false;
      setMigrationServerState(migrationServerInput.trim());
      toast.success(t('common.success'));
    } catch (err: any) {
      toast.error(err?.message || String(err));
    } finally {
      setMigrationSaving(false);
    }
  };

  const handleTestMigration = async () => {
    const server = migrationServerInput.trim() || migrationServer;
    if (!server) {
      toast.error(t('proxies.notifications.migration_required'));
      return;
    }
    setMigrationTesting(true);
    try {
      const msg = await TestMigration(server);
      toast.success(msg || t('proxies.notifications.test_success'));
    } catch (err: any) {
      toast.error(err?.message || String(err));
    } finally {
      setMigrationTesting(false);
    }
  };

  const cardHoverSx = (enabled: boolean) => enabled
    ? { cursor: 'pointer', '&:hover': { boxShadow: 3, borderColor: 'primary.main' } }
    : { cursor: 'default' };

  return (
    <Box sx={{ flexGrow: 1, minHeight: 0, width: '100%', display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
      <Box sx={{ pt: 4, flexShrink: 0, display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: { xs: 'flex-start', sm: 'flex-end' }, gap: 2, mb: 6 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
          <Box sx={{ p: 1.25, borderRadius: 1.5, border: 1, color: 'primary.main', bgcolor: (theme) => alpha(theme.palette.primary.main, 0.1), borderColor: (theme) => alpha(theme.palette.primary.main, 0.1), display: 'flex' }}>
            <Shield size={20} />
          </Box>
          <Typography variant="h5" sx={{ fontWeight: 700, letterSpacing: '-0.02em' }}>{t('proxies.title')}</Typography>
        </Box>
      </Box>

      <Box sx={{ flexGrow: 1, minHeight: 0, overflowY: 'auto', overflowX: 'hidden', width: '100%', pb: 6 }}>
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, px: 0.5, color: 'text.secondary' }}>
          <Globe size={18} aria-hidden />
          <Typography variant="body2" sx={{ fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.05em', display: 'flex', alignItems: 'center', gap: 1 }}>
            {t('proxies.migration_service')}
          </Typography>
        </Box>

        <Box sx={{ p: 2.5, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2, boxShadow: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Typography variant="caption" sx={{ fontSize: 11, color: 'text.secondary' }}>{t('proxies.migration_service_desc')}</Typography>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
            <TextField
              type="text"
              size="small"
              value={migrationServerInput}
              onChange={(e) => { migrationInputDirtyRef.current = true; setMigrationServerInput(e.target.value); }}
              placeholder={t('proxies.migration_service_hint')}
              sx={{ flex: 1, '& input': { fontSize: '0.75rem', fontWeight: 500 } }}
            />
            <Button onClick={handleSaveMigration} disabled={migrationSaving} variant="outlined" size="small" sx={{ flexShrink: 0 }}>
              {migrationSaving ? '...' : t('common.save')}
            </Button>
            <Button onClick={handleTestMigration} disabled={migrationTesting} variant="outlined" size="small" sx={{ flexShrink: 0 }}>
              {migrationTesting ? t('proxies.testing') : t('proxies.test_connect')}
            </Button>
          </Box>
        </Box>
      </Box>

      <Box sx={{ mt: 5, display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', px: 0.5 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'text.secondary' }}>
            <Shield size={18} aria-hidden />
            <Typography variant="body2" sx={{ fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.05em' }}>{t('proxies.ech_management')}</Typography>
          </Box>
          <Button onClick={handleAddProfile} variant="outlined" size="small" startIcon={<AddCircle size={14} />}>
            {t('proxies.add_ech')}
          </Button>
        </Box>

        <Grid container spacing={2}>
          {echProfiles.length === 0 ? (
            <Grid size={12}>
              <Box sx={{ py: 12, display: 'flex', flexDirection: 'column', alignItems: 'center', color: 'text.secondary', opacity: 0.7, bgcolor: 'background.paper', border: '1px dashed', borderColor: 'divider', borderRadius: 2 }}>
                <Lock size={32} strokeWidth={1.5} />
                <Typography variant="body2" sx={{ mt: 1.5 }}>{t('proxies.no_ech')}</Typography>
              </Box>
            </Grid>
          ) : (
            echProfiles.map((p) => (
              <Grid key={p.id} size={{ xs: 12, md: 6, xl: 4 }}>
                <Box
                  onClick={() => handleEditProfile(p)}
                  sx={{
                    display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 2,
                    p: 2.5, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2,
                    boxShadow: 1, transition: 'all 0.2s',
                    ...cardHoverSx(true),
                  }}
                >
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, minWidth: 0 }}>
                    <Box sx={{ width: 40, height: 40, borderRadius: 2, bgcolor: 'rgba(34,197,94,0.1)', color: 'success.main', display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0 }}>
                      <Bolt size={18} fill="currentColor" aria-hidden />
                    </Box>
                    <Box sx={{ minWidth: 0 }}>
                      <Typography variant="body2" sx={{ fontWeight: 700, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%' }}>{p.name}</Typography>
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mt: 0.25, color: 'text.secondary' }}>
                        <History size={10} aria-hidden />
                        <Typography variant="caption" sx={{ fontSize: 10, fontWeight: 700, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%' }}>
                          {p.auto_update ? t('proxies.auto_sync') : t('proxies.static_config')}
                        </Typography>
                      </Box>
                    </Box>
                  </Box>
                  <IconButton
                    size="small"
                    aria-label={t('proxies.delete_aria', { name: p.name })}
                    onClick={(e) => handleDeleteProfile(p.id, e)}
                    sx={{ color: 'text.secondary', flexShrink: 0, '&:hover': { color: 'error.main', bgcolor: 'action.hover' } }}
                  >
                    <Delete size={18} />
                  </IconButton>
                </Box>
              </Grid>
            ))
          )}
        </Grid>
      </Box>

      <Box sx={{ mt: 5, display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', px: 0.5 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'text.secondary' }}>
            <Globe size={18} aria-hidden />
            <Typography variant="body2" sx={{ fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.05em' }}>{t('proxies.nat64_management')}</Typography>
          </Box>
          <Button onClick={handleAddNAT64} variant="outlined" size="small" startIcon={<AddCircle size={14} />}>
            {t('proxies.add_nat64')}
          </Button>
        </Box>

        {!ipv6Available && (
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, px: 1.5, py: 1, borderRadius: 2, bgcolor: 'rgba(245,158,11,0.05)', border: 1, borderColor: 'rgba(245,158,11,0.3)', color: 'warning.main', minWidth: 0 }}>
              <AlertCircle size={14} aria-hidden />
              <Typography variant="caption" sx={{ fontSize: 11, fontWeight: 700, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', py: 0.25, outline: '1px solid transparent' }}>
                {t('network.ipv6_disabled_title')}：{t('network.ipv6_disabled_desc')}
              </Typography>
            </Box>
        )}

        <Grid container spacing={2}>
          {nat64Profiles.length === 0 ? (
            <Grid size={12}>
              <Box sx={{ py: 12, display: 'flex', flexDirection: 'column', alignItems: 'center', color: 'text.secondary', opacity: 0.7, bgcolor: 'background.paper', border: '1px dashed', borderColor: 'divider', borderRadius: 2 }}>
                <Activity size={32} strokeWidth={1.5} />
                <Typography variant="body2" sx={{ mt: 1.5 }}>{t('proxies.no_nat64')}</Typography>
              </Box>
            </Grid>
          ) : (
            nat64Profiles.map((p) => (
              <Grid key={p.id} size={{ xs: 12, md: 6, xl: 4 }}>
                <Box
                  onClick={() => handleEditNAT64(p)}
                  sx={{
                    display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 2,
                    p: 2.5, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2,
                    boxShadow: 1, transition: 'all 0.2s',
                    ...cardHoverSx(true),
                  }}
                >
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, minWidth: 0 }}>
                    <Box sx={{ width: 40, height: 40, borderRadius: 2, bgcolor: (theme) => alpha(theme.palette.primary.main, 0.1), color: 'primary.main', display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0 }}>
                      <Globe size={18} aria-hidden />
                    </Box>
                    <Box sx={{ minWidth: 0 }}>
                      <Typography variant="body2" sx={{ fontWeight: 700, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%' }}>{p.name}</Typography>
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mt: 0.25, color: 'text.secondary', minWidth: 0 }}>
                        <Activity size={10} aria-hidden />
                        <Typography variant="caption" sx={{ fontSize: 10, fontWeight: 700, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%' }}>
                          {t('rules.form.prefix_label', { prefix: p.prefix })}
                        </Typography>
                      </Box>
                    </Box>
                  </Box>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexShrink: 0 }}>
                    {testResults[p.id] && (
                      <Box
                        component="span"
                        sx={{
                          fontSize: 10, fontWeight: 700, px: 1, py: 0.25, borderRadius: 1, border: 1,
                          color: testResults[p.id] === t('common.failed') ? 'error.main' : 'success.main',
                          borderColor: testResults[p.id] === t('common.failed') ? 'rgba(239,68,68,0.2)' : 'rgba(34,197,94,0.2)',
                          bgcolor: testResults[p.id] === t('common.failed') ? 'rgba(239,68,68,0.1)' : 'rgba(34,197,94,0.1)',
                        }}
                      >
                        {testResults[p.id]}
                      </Box>
                    )}
                    <Button
                      size="small"
                      variant="outlined"
                      disabled={testingMap[p.id]}
                      onClick={(e) => handleTestNAT64(p, e)}
                      sx={{ fontSize: 10, fontWeight: 700, minWidth: 0, flexShrink: 0 }}
                    >
                      {testingMap[p.id] ? t('proxies.testing') : t('proxies.test_connect')}
                    </Button>
                    <IconButton
                      size="small"
                      aria-label={t('proxies.delete_aria', { name: p.name })}
                      onClick={(e) => handleDeleteNAT64(p.id, e)}
                      sx={{ color: 'text.secondary', flexShrink: 0, '&:hover': { color: 'error.main', bgcolor: 'action.hover' } }}
                    >
                      <Delete size={16} />
                    </IconButton>
                  </Box>
                </Box>
              </Grid>
            ))
          )}
        </Grid>
      </Box>
      </Box>

      <Modal
        isOpen={isModalOpen}
        onClose={() => setIsModalOpen(false)}
        title={editingProfile ? t('proxies.edit_ech') : t('proxies.probe_ech')}
        subtitle={editingProfile ? `${t('proxies.modifying')}: ${editingProfile.name || editingProfile.Name}` : t('proxies.probe_hint')}
        maxWidth="48rem"
      >
        <ECHProfileForm initialData={editingProfile} onSuccess={handleFormSuccess} onCancel={() => setIsModalOpen(false)} />
      </Modal>

      <Modal
        isOpen={isNAT64ModalOpen}
        onClose={() => setIsNAT64ModalOpen(false)}
        title={editingNAT64 ? t('proxies.edit_nat64') : t('proxies.add_nat64')}
        subtitle={editingNAT64 ? `${t('proxies.modifying')}: ${editingNAT64.name}` : t('proxies.nat64_form_subtitle')}
        maxWidth="48rem"
      >
        <NAT64ProfileForm initialData={editingNAT64} onSuccess={handleNAT64FormSuccess} onCancel={() => setIsNAT64ModalOpen(false)} />
      </Modal>
    </Box>
  );
};

export default Proxies;
