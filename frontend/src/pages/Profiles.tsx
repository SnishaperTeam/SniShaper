import React, { useState, useEffect, useCallback, useRef } from 'react';
import {
  Box, Button, TextField, Dialog, DialogTitle, DialogContent, DialogActions,
  Grid, Chip, Typography, CircularProgress,
} from '@mui/material';
import { alpha } from '@mui/material/styles';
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
    <Box sx={{ flexGrow: 1, minHeight: 0, width: '100%', display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
      <Box sx={{ pt: 4, flexShrink: 0, display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: { xs: 'flex-start', sm: 'flex-end' }, gap: 2, mb: 4 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
          <Box sx={{ p: 1.25, borderRadius: 1.5, border: 1, color: 'primary.main', bgcolor: (theme) => alpha(theme.palette.primary.main, 0.1), borderColor: (theme) => alpha(theme.palette.primary.main, 0.1), display: 'flex' }}>
            <Map size={20} aria-hidden />
          </Box>
          <Typography variant="h5" sx={{ fontWeight: 700, letterSpacing: '-0.02em' }}>{t('profiles.title')}</Typography>
        </Box>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, flexWrap: 'wrap' }}>
          <Chip
            size="small"
            color={active ? 'success' : 'default'}
            variant={active ? 'filled' : 'outlined'}
            label={active ? `${t('profiles.active')}: ${active}` : t('profiles.none_active')}
          />
          <Button size="small" variant="outlined" disabled={busy} onClick={() => fileInputRef.current?.click()}>
            {t('profiles.import')}
          </Button>
          <Button size="small" variant="outlined" disabled={busy || importing} startIcon={<Download size={14} />} onClick={() => importRulesFileRef.current?.click()}>
            {t('rules.import_rules')}
          </Button>
          <Button size="small" variant="outlined" disabled={busy || merging} startIcon={<Copy size={14} />} onClick={() => mergeFileRef.current?.click()}>
            {t('rules.merge_config')}
          </Button>
          <Button size="small" variant="outlined" disabled={busy} startIcon={<Plus size={14} />} onClick={() => openNameDialog('create')}>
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
        </Box>
      </Box>

      <Box sx={{ flexGrow: 1, minHeight: 0, overflowY: 'auto', overflowX: 'hidden', pb: 6, display: 'flex', flexDirection: 'column', gap: 2.5 }}>
        <Typography variant="body2" color="text.secondary">{t('profiles.desc')}</Typography>

        {loading ? (
          <Box sx={{ py: 8, display: 'flex', justifyContent: 'center' }}>
            <CircularProgress size={22} />
          </Box>
        ) : profiles.length === 0 ? (
          <Box sx={{ py: 10, display: 'flex', flexDirection: 'column', alignItems: 'center', color: 'text.secondary', opacity: 0.7, bgcolor: 'background.paper', border: '1px dashed', borderColor: 'divider', borderRadius: 2 }}>
            <Map size={30} aria-hidden />
            <Typography variant="body2" sx={{ mt: 1.5 }}>{t('profiles.empty')}</Typography>
          </Box>
        ) : (
          <Grid container spacing={2}>
            {profiles.map((p) => (
              <Grid key={p.name} size={{ xs: 12, md: 6, xl: 4 }}>
                <Box
                  sx={{
                    p: 2.5, bgcolor: 'background.paper', border: 1,
                    borderColor: p.name === active ? 'primary.main' : 'divider',
                    borderRadius: 2, boxShadow: 1, transition: 'all 0.2s',
                    '&:hover': { boxShadow: 3, borderColor: 'primary.main' },
                    height: '100%', display: 'flex', flexDirection: 'column', gap: 2,
                  }}
                >
                  <Box sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 1.5 }}>
                    <Box sx={{ minWidth: 0 }}>
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                        <Typography variant="body2" sx={{ fontWeight: 700, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                          {p.name}
                        </Typography>
                        {p.name === active && (
                          <CheckCircle size={14} aria-hidden style={{ color: 'var(--mui-palette-primary-main)', flexShrink: 0 }} />
                        )}
                      </Box>
                      {p.updated_at ? (
                        <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary', fontWeight: 700, display: 'block', mt: 0.25 }}>
                          {t('profiles.updated')}: {new Date(p.updated_at).toLocaleString()}
                        </Typography>
                      ) : null}
                    </Box>
                  </Box>

                  <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', mt: 'auto' }}>
                    <Button
                      size="small"
                      variant="outlined"
                      disabled={busy || p.name === active}
                      onClick={() => setSwitchTarget(p.name)}
                      startIcon={<RefreshCw size={14} />}
                    >
                      {t('profiles.switch')}
                    </Button>
                    <Button size="small" disabled={busy} onClick={() => openNameDialog('rename', p.name)} startIcon={<Edit size={14} />}>
                      {t('profiles.rename')}
                    </Button>
                    <Button size="small" disabled={busy} onClick={() => openNameDialog('duplicate', p.name)} startIcon={<Copy size={14} />}>
                      {t('profiles.duplicate')}
                    </Button>
                    <Button
                      size="small"
                      disabled={busy}
                      onClick={() => runAction(async () => {
                        const path = await ExportProfile(p.name);
                        if (isAndroid) {
                          RevealProfileExport(path as unknown as string);
                        } else if (path) {
                          toast.success(t('profiles.exported'), String(path));
                        }
                      }, isAndroid ? 'profiles.exported' : undefined)}
                      startIcon={<Download size={14} />}
                    >
                      {t('profiles.export')}
                    </Button>
                    <Button
                      size="small"
                      color="error"
                      disabled={busy || p.name === active}
                      onClick={() => setDeleteTarget(p.name)}
                      startIcon={<Delete size={14} />}
                    >
                      {t('common.delete')}
                    </Button>
                  </Box>
                </Box>
              </Grid>
            ))}
          </Grid>
        )}
      </Box>

      {/* 切换确认：明确说明安全行为 */}
      <Dialog open={!!switchTarget} onClose={() => setSwitchTarget(null)}>
        <DialogTitle>{t('profiles.switch_confirm_title')}</DialogTitle>
        <DialogContent>
          <Typography>{t('profiles.switch_confirm_desc', { name: switchTarget || '' })}</Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setSwitchTarget(null)}>{t('common.cancel')}</Button>
          <Button variant="contained" color="primary" onClick={confirmSwitch}>{t('profiles.switch')}</Button>
        </DialogActions>
      </Dialog>

      {/* 删除确认：不可撤销的破坏性操作 */}
      <Dialog open={!!deleteTarget} onClose={() => setDeleteTarget(null)}>
        <DialogTitle>{t('profiles.delete_confirm_title')}</DialogTitle>
        <DialogContent>
          <Typography>{t('profiles.delete_confirm_desc', { name: deleteTarget || '' })}</Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeleteTarget(null)}>{t('common.cancel')}</Button>
          <Button variant="contained" color="error" onClick={confirmDelete}>{t('common.delete')}</Button>
        </DialogActions>
      </Dialog>

      {/* 名称输入（创建 / 重命名 / 复制共用） */}
      <Dialog open={!!nameDialog} onClose={() => setNameDialog(null)}>
        <DialogTitle>{nameDialog ? t(nameDialogLabels[nameDialog.mode].title) : ''}</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            fullWidth
            margin="dense"
            label={t('profiles.name_label')}
            value={nameInput}
            onChange={(e) => setNameInput(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') submitNameDialog(); }}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setNameDialog(null)}>{t('common.cancel')}</Button>
          <Button variant="contained" onClick={submitNameDialog} disabled={!nameInput.trim()}>
            {nameDialog ? t(nameDialogLabels[nameDialog.mode].action) : ''}
          </Button>
        </DialogActions>
      </Dialog>

      {/* 导入规则命名确认（从 Rules 页搬入） */}
      <Modal isOpen={Boolean(importDraft)} onClose={() => setImportDraft(null)} title={t('rules.import_rules')} subtitle={t('rules.import_profile_hint')} maxWidth="28rem"
        footer={<>
          <Button type="button" onClick={() => setImportDraft(null)} variant="outlined" size="small">{t('common.cancel')}</Button>
          <Button type="button" onClick={() => { void handleImportConfirm(); }} variant="contained" color="primary" size="small" disabled={importing || !importDraft?.name.trim()}>
            {importing ? <CircularProgress size={16} color="inherit" /> : t('rules.import_confirm')}
          </Button>
        </>}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <TextField
            autoFocus
            fullWidth
            size="small"
            label={t('rules.import_profile_name')}
            value={importDraft?.name || ''}
            onChange={(e) => setImportDraft((prev) => prev ? { ...prev, name: e.target.value } : prev)}
          />
          <Typography variant="caption" color="text.secondary">{t('rules.import_profile_hint')}</Typography>
        </Box>
      </Modal>

      {/* 合并配置冲突处理（从 Rules 页搬入） */}
      <Modal isOpen={Boolean(mergeDraft)} onClose={() => setMergeDraft(null)} title={t('rules.merge_config')} subtitle={t('rules.merge_hint')} maxWidth="36rem"
        footer={<>
          <Button type="button" onClick={() => setMergeDraft(null)} variant="outlined" size="small">{t('common.cancel')}</Button>
          <Button type="button" onClick={() => { void handleMergeApply(); }} variant="contained" color="primary" size="small" disabled={merging}>
            {merging ? <CircularProgress size={16} color="inherit" /> : t('rules.merge_apply')}
          </Button>
        </>}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <Typography variant="body2" color="text.secondary">
            {t('rules.merge_summary_preview', { added: String(mergeDraft?.newGroups.length ?? 0), conflicts: String(mergeDraft?.conflicts.length ?? 0) })}
          </Typography>
          {(mergeDraft?.conflicts || []).map((c, i) => (
            <Box key={`${c.current.id}-${i}`} sx={{ p: 1.5, border: 1, borderColor: 'divider', borderRadius: 1.5, display: 'flex', flexDirection: 'column', gap: 1 }}>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap', minWidth: 0 }}>
                <Chip size="small" color="warning" variant="outlined" label={t('rules.merge_conflict')} sx={{ flexShrink: 0 }} />
                <Typography variant="body2" sx={{ fontWeight: 700, wordBreak: 'break-word' }}>{c.incoming.name || c.current.name}</Typography>
                <Typography variant="caption" color="text.secondary" sx={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  {(Array.isArray(c.incoming.domains) ? c.incoming.domains.slice(0, 3).join(', ') : '')}{Array.isArray(c.incoming.domains) && c.incoming.domains.length > 3 ? '…' : ''}
                </Typography>
              </Box>
              <Box sx={{ display: 'flex', gap: 1 }}>
                <Button size="small" variant={c.useIncoming ? 'outlined' : 'contained'}
                  onClick={() => setMergeDraft((prev) => prev ? { ...prev, conflicts: prev.conflicts.map((x, j) => j === i ? { ...x, useIncoming: false } : x) } : prev)}>
                  {t('rules.merge_keep_current')}
                </Button>
                <Button size="small" variant={c.useIncoming ? 'contained' : 'outlined'}
                  onClick={() => setMergeDraft((prev) => prev ? { ...prev, conflicts: prev.conflicts.map((x, j) => j === i ? { ...x, useIncoming: true } : x) } : prev)}>
                  {t('rules.merge_use_incoming')}
                </Button>
              </Box>
            </Box>
          ))}
        </Box>
      </Modal>
    </Box>
  );
};

export default Profiles;
