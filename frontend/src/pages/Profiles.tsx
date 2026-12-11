import React, { useState, useEffect, useCallback, useRef } from 'react';
import {
  Button, Input, TextField, Label, Chip, Spinner,
} from '@heroui/react';
import { Plus, Edit, Copy, RefreshCw, Download, CheckCircle, Map, Delete } from '../lib/icons';
import { toast } from '../lib/toast';
import { useTranslation } from '../i18n/I18nContext';
import Modal from '../components/Modal';
import {
  ListProfiles, GetActiveProfile, CreateProfile, RenameProfile, DuplicateProfile,
  SwitchProfile, ExportProfile, ImportProfile, RevealProfileExport, DeleteProfile,
  ImportRulesAsProfile, AddSiteGroup, UpdateSiteGroup, GetSiteGroups, isAndroid,
} from '../api/bindings';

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

// 配置文件管理页：命名快照（settings + rules）的创建 / 重命名 / 复制 /
// 切换 / 导入 / 导出。切换会停止代理并断开活动连接，由确认对话框明确告知。
// 页面布局：图标页头 + 描述 + 卡片网格。
const Profiles: React.FC = () => {
  const { t } = useTranslation();
  const [profiles, setProfiles] = useState<any[]>([]);
  const [active, setActive] = useState<string>('');
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  // 切换确认
  const [switchTarget, setSwitchTarget] = useState<string | null>(null);
  // 删除确认
  const [deleteTarget, setDeleteTarget] = useState<string | null>(null);
  // 名称输入对话框（create / rename / duplicate 共用）
  const [nameDialog, setNameDialog] = useState<{ mode: 'create' | 'rename' | 'duplicate'; source?: string } | null>(null);
  const [nameInput, setNameInput] = useState('');
  const fileInputRef = useRef<HTMLInputElement>(null);
  // 从 Rules 页搬入的规则导入（存为新 Profile）与配置合并（并入当前规则）
  const importRulesFileRef = useRef<HTMLInputElement | null>(null);
  const mergeFileRef = useRef<HTMLInputElement | null>(null);
  const [importDraft, setImportDraft] = useState<{ name: string; content: string } | null>(null);
  const [importing, setImporting] = useState(false);
  const [mergeDraft, setMergeDraft] = useState<{ newGroups: any[]; conflicts: { current: any; incoming: any; useIncoming: boolean }[] } | null>(null);
  const [merging, setMerging] = useState(false);

  const reload = useCallback(async () => {
    try {
      const [list, act] = await Promise.all([ListProfiles(), GetActiveProfile()]);
      setProfiles(Array.isArray(list) ? list : []);
      setActive(typeof act === 'string' ? act : '');
    } catch { /* keep last known state */ }
  }, []);

  useEffect(() => {
    reload().finally(() => setLoading(false));
  }, [reload]);

  const runAction = async (action: () => Promise<void>, successKey?: string) => {
    setBusy(true);
    try {
      await action();
      if (successKey) toast.success(t(successKey));
      await reload();
    } catch (e: any) {
      toast.error(t('profiles.action_failed'), String(e || ''));
    } finally {
      setBusy(false);
    }
  };

  const openNameDialog = (mode: 'create' | 'rename' | 'duplicate', source?: string) => {
    setNameDialog({ mode, source });
    setNameInput(mode === 'create' ? '' : (source || ''));
  };

  const submitNameDialog = () => {
    if (!nameDialog) return;
    const name = nameInput.trim();
    if (!name) return;
    const dialog = nameDialog;
    setNameDialog(null);
    if (dialog.mode === 'create') {
      runAction(async () => { await CreateProfile(name); }, 'profiles.created');
    } else if (dialog.mode === 'rename' && dialog.source) {
      runAction(async () => { await RenameProfile(dialog.source!, name); }, 'profiles.renamed');
    } else if (dialog.mode === 'duplicate' && dialog.source) {
      runAction(async () => { await DuplicateProfile(dialog.source!, name); }, 'profiles.duplicated');
    }
  };

  const confirmSwitch = async () => {
    const target = switchTarget;
    setSwitchTarget(null);
    if (!target) return;
    setBusy(true);
    try {
      await SwitchProfile(target);
      toast.success(t('profiles.switched'), target);
      // 后端已重载全部配置与端口，前端整体刷新以重建所有页面状态。
      window.location.reload();
    } catch (e: any) {
      toast.error(t('profiles.action_failed'), String(e || ''));
      setBusy(false);
    }
  };

  const confirmDelete = () => {
    const target = deleteTarget;
    setDeleteTarget(null);
    if (!target) return;
    runAction(async () => { await DeleteProfile(target); }, 'profiles.deleted');
  };

  const handleImportFile = async (file: File | undefined) => {
    if (!file) return;
    setBusy(true);
    try {
      const content = await file.text();
      const result = await ImportProfile(content);
      if (result?.warnings?.length) {
        toast.info(t('profiles.imported_with_warnings'), result.warnings.join('; '));
      } else {
        toast.success(t('profiles.imported'), result?.name || '');
      }
      await reload();
    } catch (e: any) {
      toast.error(t('profiles.import_invalid'), String(e || ''));
    } finally {
      setBusy(false);
      if (fileInputRef.current) fileInputRef.current.value = '';
    }
  };

  // 导入规则：校验后弹出命名对话框，确认为新配置文件（Profile），不动当前配置。
  const handleImportRulesFile = async (file: File | undefined) => {
    if (importRulesFileRef.current) importRulesFileRef.current.value = '';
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
      await reload();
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
      const groups = (await GetSiteGroups()) as any[];
      // 注意：本文件导入了 Map 图标，不能使用 new Map
      const byKey: Record<string, any> = {};
      for (const g of groups || []) {
        const key = mergeKey(g);
        if (key) byKey[key] = g;
      }
      const newGroups: any[] = [];
      const conflicts: { current: any; incoming: any; useIncoming: boolean }[] = [];
      const seen = new Set<string>();
      for (const inc of incoming) {
        const key = mergeKey(inc);
        if (!key || seen.has(key)) continue;
        seen.add(key);
        const cur = byKey[key];
        if (cur) conflicts.push({ current: cur, incoming: inc, useIncoming: false });
        else newGroups.push(inc);
      }
      if (newGroups.length === 0 && conflicts.length === 0) { toast.info(t('rules.merge_nothing')); return; }
      if (conflicts.length === 0) {
        setMerging(true);
        try {
          for (const g of newGroups) await AddSiteGroup(g);
          toast.success(t('rules.merge_summary', { added: String(newGroups.length), replaced: '0', kept: '0' }));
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
    } catch (err: any) {
      const detail = err && typeof err.message === 'string' && err.message ? err.message : err ? String(err) : '';
      toast.error(t('rules.merge_failed'), detail);
    } finally {
      setMerging(false);
    }
  };

  const nameDialogLabels: Record<string, { title: string; action: string }> = {
    create: { title: 'profiles.create_title', action: 'profiles.create' },
    rename: { title: 'profiles.rename_title', action: 'profiles.rename' },
    duplicate: { title: 'profiles.duplicate_title', action: 'profiles.duplicate' },
  };

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-hidden">
      <div className="mb-8 flex shrink-0 flex-wrap items-end justify-between gap-4 pt-8">
        <div className="flex items-center gap-3">
          <div className="flex rounded-xl border border-accent/10 bg-accent/10 p-2.5 text-accent">
            <Map size={20} aria-hidden />
          </div>
          <p className="text-2xl font-bold tracking-tight">{t('profiles.title')}</p>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Chip
            size="sm"
            color={active ? 'success' : 'default'}
            variant={active ? 'soft' : 'tertiary'}
          >
            {active ? `${t('profiles.active')}: ${active}` : t('profiles.none_active')}
          </Chip>
          <Button size="sm" variant="outline" isDisabled={busy} onPress={() => fileInputRef.current?.click()}>
            {t('profiles.import')}
          </Button>
          <Button size="sm" variant="outline" isDisabled={busy || importing} onPress={() => importRulesFileRef.current?.click()}>
            <Download size={14} />
            {t('rules.import_rules')}
          </Button>
          <Button size="sm" variant="outline" isDisabled={busy || merging} onPress={() => mergeFileRef.current?.click()}>
            <Copy size={14} />
            {t('rules.merge_config')}
          </Button>
          <Button size="sm" variant="outline" isDisabled={busy} onPress={() => openNameDialog('create')}>
            <Plus size={14} />
            {t('profiles.create')}
          </Button>
          <input
            ref={fileInputRef}
            type="file"
            accept="application/json,.json"
            style={{ display: 'none' }}
            onChange={(e) => handleImportFile(e.target.files?.[0])}
          />
          <input ref={importRulesFileRef} type="file" accept=".json,application/json" hidden onChange={(e) => { void handleImportRulesFile(e.target.files?.[0]); }} />
          <input ref={mergeFileRef} type="file" accept=".json,application/json" hidden onChange={(e) => { void handleMergeFile(e.target.files?.[0]); }} />
        </div>
      </div>

      <div className="flex min-h-0 grow flex-col gap-4 overflow-y-auto overflow-x-hidden pb-10">
        <p className="text-sm text-muted">{t('profiles.desc')}</p>

        {loading ? (
          <div className="flex justify-center py-12">
            <Spinner size="sm" />
          </div>
        ) : profiles.length === 0 ? (
          <div className="flex flex-col items-center rounded-2xl border border-dashed border-separator bg-surface py-16 text-muted opacity-70">
            <Map size={30} aria-hidden />
            <p className="mt-3 text-sm">{t('profiles.empty')}</p>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
            {profiles.map((p) => (
              <div
                key={p.name}
                className={`flex h-full flex-col gap-4 rounded-2xl border bg-surface p-5 shadow-sm transition-all duration-200 hover:shadow-md ${
                  p.name === active ? 'border-accent' : 'border-separator hover:border-accent'
                }`}
              >
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <p className="truncate text-sm font-bold">
                        {p.name}
                      </p>
                      {p.name === active && (
                        <CheckCircle size={14} aria-hidden className="shrink-0 text-accent" />
                      )}
                    </div>
                    {p.updated_at ? (
                      <p className="mt-0.5 block text-[10px] font-bold text-muted">
                        {t('profiles.updated')}: {new Date(p.updated_at).toLocaleString()}
                      </p>
                    ) : null}
                  </div>
                </div>

                <div className="mt-auto flex flex-wrap gap-1">
                  <Button
                    size="sm"
                    variant="outline"
                    isDisabled={busy || p.name === active}
                    onPress={() => setSwitchTarget(p.name)}
                  >
                    <RefreshCw size={14} />
                    {t('profiles.switch')}
                  </Button>
                  <Button size="sm" variant="ghost" isDisabled={busy} onPress={() => openNameDialog('rename', p.name)}>
                    <Edit size={14} />
                    {t('profiles.rename')}
                  </Button>
                  <Button size="sm" variant="ghost" isDisabled={busy} onPress={() => openNameDialog('duplicate', p.name)}>
                    <Copy size={14} />
                    {t('profiles.duplicate')}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    isDisabled={busy}
                    onPress={() => runAction(async () => {
                      const path = await ExportProfile(p.name);
                      if (isAndroid) {
                        RevealProfileExport(path as unknown as string);
                      } else if (path) {
                        toast.success(t('profiles.exported'), String(path));
                      }
                    }, isAndroid ? 'profiles.exported' : undefined)}
                  >
                    <Download size={14} />
                    {t('profiles.export')}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    isDisabled={busy || p.name === active}
                    onPress={() => setDeleteTarget(p.name)}
                    className="text-danger"
                  >
                    <Delete size={14} />
                    {t('common.delete')}
                  </Button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* 切换确认：明确说明安全行为 */}
      <Modal isOpen={!!switchTarget} onClose={() => setSwitchTarget(null)} title={t('profiles.switch_confirm_title')} maxWidth="28rem"
        footer={<>
          <Button variant="outline" size="sm" onPress={() => setSwitchTarget(null)}>{t('common.cancel')}</Button>
          <Button variant="primary" size="sm" onPress={confirmSwitch}>{t('profiles.switch')}</Button>
        </>}>
        <p className="text-sm">{t('profiles.switch_confirm_desc', { name: switchTarget || '' })}</p>
      </Modal>

      {/* 删除确认：不可撤销的破坏性操作 */}
      <Modal isOpen={!!deleteTarget} onClose={() => setDeleteTarget(null)} title={t('profiles.delete_confirm_title')} maxWidth="28rem"
        footer={<>
          <Button variant="outline" size="sm" onPress={() => setDeleteTarget(null)}>{t('common.cancel')}</Button>
          <Button variant="danger" size="sm" onPress={confirmDelete}>{t('common.delete')}</Button>
        </>}>
        <p className="text-sm">{t('profiles.delete_confirm_desc', { name: deleteTarget || '' })}</p>
      </Modal>

      {/* 名称输入（创建 / 重命名 / 复制共用） */}
      <Modal isOpen={!!nameDialog} onClose={() => setNameDialog(null)} title={nameDialog ? t(nameDialogLabels[nameDialog.mode].title) : ''} maxWidth="28rem"
        footer={<>
          <Button variant="outline" size="sm" onPress={() => setNameDialog(null)}>{t('common.cancel')}</Button>
          <Button variant="primary" size="sm" onPress={submitNameDialog} isDisabled={!nameInput.trim()}>
            {nameDialog ? t(nameDialogLabels[nameDialog.mode].action) : ''}
          </Button>
        </>}>
        <TextField
          aria-label={t('profiles.name_label')}
          className="w-full"
          value={nameInput}
          onChange={setNameInput}
        >
          <Label>{t('profiles.name_label')}</Label>
          <Input autoFocus onKeyDown={(e) => { if (e.key === 'Enter') submitNameDialog(); }} />
        </TextField>
      </Modal>

      {/* 导入规则命名确认（从 Rules 页搬入） */}
      <Modal isOpen={Boolean(importDraft)} onClose={() => setImportDraft(null)} title={t('rules.import_rules')} subtitle={t('rules.import_profile_hint')} maxWidth="28rem"
        footer={<>
          <Button type="button" variant="outline" size="sm" onPress={() => setImportDraft(null)}>{t('common.cancel')}</Button>
          <Button type="button" variant="primary" size="sm" isDisabled={importing || !importDraft?.name.trim()} onPress={() => { void handleImportConfirm(); }}>
            {importing ? <Spinner color="current" size="sm" /> : t('rules.import_confirm')}
          </Button>
        </>}>
        <div className="flex flex-col gap-3">
          <TextField
            aria-label={t('rules.import_profile_name')}
            className="w-full"
            value={importDraft?.name || ''}
            onChange={(v) => setImportDraft((prev) => prev ? { ...prev, name: v } : prev)}
          >
            <Label>{t('rules.import_profile_name')}</Label>
            <Input autoFocus />
          </TextField>
          <p className="text-xs text-muted">{t('rules.import_profile_hint')}</p>
        </div>
      </Modal>

      {/* 合并配置冲突处理（从 Rules 页搬入） */}
      <Modal isOpen={Boolean(mergeDraft)} onClose={() => setMergeDraft(null)} title={t('rules.merge_config')} subtitle={t('rules.merge_hint')} maxWidth="36rem"
        footer={<>
          <Button type="button" variant="outline" size="sm" onPress={() => setMergeDraft(null)}>{t('common.cancel')}</Button>
          <Button type="button" variant="primary" size="sm" isDisabled={merging} onPress={() => { void handleMergeApply(); }}>
            {merging ? <Spinner color="current" size="sm" /> : t('rules.merge_apply')}
          </Button>
        </>}>
        <div className="flex flex-col gap-3">
          <p className="text-sm text-muted">
            {t('rules.merge_summary_preview', { added: String(mergeDraft?.newGroups.length ?? 0), conflicts: String(mergeDraft?.conflicts.length ?? 0) })}
          </p>
          {(mergeDraft?.conflicts || []).map((c, i) => (
            <div key={`${c.current.id}-${i}`} className="flex flex-col gap-2 rounded-xl border border-separator p-3">
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <Chip size="sm" color="warning" variant="soft" className="shrink-0">
                  {t('rules.merge_conflict')}
                </Chip>
                <p className="break-words text-sm font-bold">{c.incoming.name || c.current.name}</p>
                <p className="truncate text-xs text-muted">
                  {(Array.isArray(c.incoming.domains) ? c.incoming.domains.slice(0, 3).join(', ') : '')}{Array.isArray(c.incoming.domains) && c.incoming.domains.length > 3 ? '…' : ''}
                </p>
              </div>
              <div className="flex gap-2">
                <Button size="sm" variant={c.useIncoming ? 'outline' : 'primary'}
                  onPress={() => setMergeDraft((prev) => prev ? { ...prev, conflicts: prev.conflicts.map((x, j) => j === i ? { ...x, useIncoming: false } : x) } : prev)}>
                  {t('rules.merge_keep_current')}
                </Button>
                <Button size="sm" variant={c.useIncoming ? 'primary' : 'outline'}
                  onPress={() => setMergeDraft((prev) => prev ? { ...prev, conflicts: prev.conflicts.map((x, j) => j === i ? { ...x, useIncoming: true } : x) } : prev)}>
                  {t('rules.merge_use_incoming')}
                </Button>
              </div>
            </div>
          ))}
        </div>
      </Modal>
    </div>
  );
};

export default Profiles;
