import React, { useState, useEffect, useContext } from 'react';
import {
  Delete, Shield, Bolt, Lock, History, AddCircle, Globe, Activity, AlertCircle
} from '../lib/icons';
import {
  GetECHProfiles, DeleteECHProfile, GetNAT64Profiles, DeleteNAT64Profile, TestNAT64Profile,
  GetMigrationServer, SetMigrationServer, TestMigration
} from '../api/bindings';
import { Button, Input, TextField } from '@heroui/react';
import Modal from '../components/Modal';
import ECHProfileForm from '../components/ECHProfileForm';
import NAT64ProfileForm from '../components/NAT64ProfileForm';
import { useTranslation } from '../i18n/I18nContext';
import { toast } from '../lib/toast';
import { SettingsCtx } from '../App';

const Proxies: React.FC = () => {
  const { t } = useTranslation();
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
  const [migrationSaving, setMigrationSaving] = useState(false);
  const [migrationTesting, setMigrationTesting] = useState(false);

  const loadData = async () => {
    const [e, n, ms] = await Promise.all([GetECHProfiles(), GetNAT64Profiles(), GetMigrationServer()]);
    setEchProfiles(e || []);
    setNat64Profiles(n || []);
    setMigrationServerState(String(ms || ''));
    setMigrationServerInput(String(ms || ''));
  };

  const handleTestNAT64 = async (profile: any) => {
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
  const handleDeleteProfile = async (id: string) => {
    if (confirm(t('proxies.delete_confirm'))) { await DeleteECHProfile(id); loadData(); }
  };
  const handleFormSuccess = () => { setIsModalOpen(false); loadData(); };

  const handleAddNAT64 = () => { setEditingNAT64(null); setIsNAT64ModalOpen(true); };
  const handleEditNAT64 = (profile: any) => { setEditingNAT64(profile); setIsNAT64ModalOpen(true); };
  const handleDeleteNAT64 = async (id: string) => {
    if (confirm(t('proxies.delete_nat64_confirm'))) { await DeleteNAT64Profile(id); loadData(); }
  };
  const handleNAT64FormSuccess = () => { setIsNAT64ModalOpen(false); loadData(); };

  const handleSaveMigration = async () => {
    setMigrationSaving(true);
    try {
      await SetMigrationServer(migrationServerInput.trim());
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

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-hidden">
      <div className="mb-6 flex shrink-0 flex-wrap items-end justify-between gap-4 pt-8">
        <div className="flex items-center gap-2.5">
          <div className="flex rounded-xl border border-accent/10 bg-accent/10 p-1.5 text-accent">
            <Shield size={20} />
          </div>
          <h2 className="text-xl font-bold tracking-tight">{t('proxies.title')}</h2>
        </div>
      </div>

      <div className="min-h-0 w-full grow overflow-x-hidden overflow-y-auto pb-6">
      <div className="flex flex-col gap-4">
        <div className="flex items-center gap-1.5 px-1 text-muted">
          <Globe size={18} aria-hidden />
          <p className="flex items-center gap-1.5 text-sm font-bold uppercase tracking-wider">
            {t('proxies.migration_service')}
          </p>
        </div>

        <div className="flex flex-col gap-4 rounded-xl border border-separator bg-surface p-5 shadow-sm">
          <p className="text-[11px] text-muted">{t('proxies.migration_service_desc')}</p>
          <div className="flex items-center gap-3">
            <TextField
              className="grow"
              value={migrationServerInput}
              onChange={setMigrationServerInput}
              aria-label={t('proxies.migration_service_hint')}
            >
              <Input
                className="w-full text-xs font-medium"
                placeholder={t('proxies.migration_service_hint')}
              />
            </TextField>
            <Button isDisabled={migrationSaving} variant="outline" size="sm" className="shrink-0" onPress={handleSaveMigration}>
              {migrationSaving ? '...' : t('common.save')}
            </Button>
            <Button isDisabled={migrationTesting} variant="outline" size="sm" className="shrink-0" onPress={handleTestMigration}>
              {migrationTesting ? t('proxies.testing') : t('proxies.test_connect')}
            </Button>
          </div>
        </div>
      </div>

      <div className="mt-10 flex flex-col gap-4">
        <div className="flex items-center justify-between px-1">
          <div className="flex items-center gap-1.5 text-muted">
            <Shield size={18} aria-hidden />
            <p className="text-sm font-bold uppercase tracking-wider">{t('proxies.ech_management')}</p>
          </div>
          <Button variant="outline" size="sm" onPress={handleAddProfile}>
            <AddCircle size={14} />
            {t('proxies.add_ech')}
          </Button>
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4">
          {echProfiles.length === 0 ? (
            <div className="col-span-full flex flex-col items-center rounded-xl border border-dashed border-separator bg-surface py-12 text-muted opacity-70">
              <Lock size={32} strokeWidth={1.5} />
              <p className="mt-3 text-sm">{t('proxies.no_ech')}</p>
            </div>
          ) : (
            echProfiles.map((p) => (
              <div
                key={p.id}
                onClick={() => handleEditProfile(p)}
                className="ss-card-hover flex cursor-pointer items-center justify-between gap-4 rounded-xl border border-separator bg-surface p-5 shadow-sm hover:border-accent hover:shadow-lg"
              >
                <div className="flex min-w-0 items-center gap-2.5">
                  <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-success/10 text-success">
                    <Bolt size={18} fill="currentColor" aria-hidden />
                  </div>
                  <div className="min-w-0">
                    <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap text-sm font-bold">{p.name}</p>
                    <div className="mt-0.5 flex items-center gap-1 text-muted">
                      <History size={10} aria-hidden />
                      <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap text-[10px] font-bold">
                        {p.auto_update ? t('proxies.auto_sync') : t('proxies.static_config')}
                      </p>
                    </div>
                  </div>
                </div>
                <span onClick={(e) => e.stopPropagation()}>
                  <Button
                    isIconOnly
                    size="sm"
                    variant="tertiary"
                    aria-label={t('proxies.delete_aria', { name: p.name })}
                    className="shrink-0 text-muted hover:bg-danger/10 hover:text-danger"
                    onPress={() => handleDeleteProfile(p.id)}
                  >
                    <Delete size={18} />
                  </Button>
                </span>
              </div>
            ))
          )}
        </div>
      </div>

      <div className="mt-10 flex flex-col gap-4">
        <div className="flex items-center justify-between px-1">
          <div className="flex items-center gap-1.5 text-muted">
            <Globe size={18} aria-hidden />
            <p className="text-sm font-bold uppercase tracking-wider">{t('proxies.nat64_management')}</p>
          </div>
          <Button variant="outline" size="sm" onPress={handleAddNAT64}>
            <AddCircle size={14} />
            {t('proxies.add_nat64')}
          </Button>
        </div>

        {!ipv6Available && (
            <div className="flex min-w-0 items-center gap-1.5 rounded-xl border border-warning/30 bg-warning/5 px-3 py-2 text-warning">
              <AlertCircle size={14} aria-hidden />
              <p className="overflow-hidden text-ellipsis whitespace-nowrap py-0.5 text-[11px] font-bold">
                {t('network.ipv6_disabled_title')}：{t('network.ipv6_disabled_desc')}
              </p>
            </div>
        )}

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4">
          {nat64Profiles.length === 0 ? (
            <div className="col-span-full flex flex-col items-center rounded-xl border border-dashed border-separator bg-surface py-12 text-muted opacity-70">
              <Activity size={32} strokeWidth={1.5} />
              <p className="mt-3 text-sm">{t('proxies.no_nat64')}</p>
            </div>
          ) : (
            nat64Profiles.map((p) => (
              <div
                key={p.id}
                onClick={() => handleEditNAT64(p)}
                className="ss-card-hover flex cursor-pointer items-center justify-between gap-4 rounded-xl border border-separator bg-surface p-5 shadow-sm hover:border-accent hover:shadow-lg"
              >
                <div className="flex min-w-0 items-center gap-2.5">
                  <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-accent/10 text-accent">
                    <Globe size={18} aria-hidden />
                  </div>
                  <div className="min-w-0">
                    <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap text-sm font-bold">{p.name}</p>
                    <div className="mt-0.5 flex min-w-0 items-center gap-1 text-muted">
                      <Activity size={10} aria-hidden />
                      <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap text-[10px] font-bold">
                        {t('rules.form.prefix_label', { prefix: p.prefix })}
                      </p>
                    </div>
                  </div>
                </div>
                <div className="flex shrink-0 items-center gap-1.5">
                  {testResults[p.id] && (
                    <span
                      className={`rounded-md border px-2 py-0.5 text-[10px] font-bold ${testResults[p.id] === t('common.failed')
                        ? 'border-danger/20 bg-danger/10 text-danger'
                        : 'border-success/20 bg-success/10 text-success'}`}
                    >
                      {testResults[p.id]}
                    </span>
                  )}
                  <span onClick={(e) => e.stopPropagation()}>
                    <Button
                      size="sm"
                      variant="outline"
                      isDisabled={testingMap[p.id]}
                      className="min-w-0 shrink-0 text-[10px] font-bold"
                      onPress={() => handleTestNAT64(p)}
                    >
                      {testingMap[p.id] ? t('proxies.testing') : t('proxies.test_connect')}
                    </Button>
                  </span>
                  <span onClick={(e) => e.stopPropagation()}>
                    <Button
                      isIconOnly
                      size="sm"
                      variant="tertiary"
                      aria-label={t('proxies.delete_aria', { name: p.name })}
                      className="shrink-0 text-muted hover:bg-danger/10 hover:text-danger"
                      onPress={() => handleDeleteNAT64(p.id)}
                    >
                      <Delete size={16} />
                    </Button>
                  </span>
                </div>
              </div>
            ))
          )}
        </div>
      </div>
      </div>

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
    </div>
  );
};

export default Proxies;
