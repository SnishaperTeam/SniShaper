import React, { useState, useEffect } from 'react';
import {
  Plus, Antenna, Edit, Delete, ChevronUp, ChevronDown,
  Bolt, CheckCircle, Shield, Globe, AlertCircle
} from '../lib/icons';
import {
  GetDNSNodes, AddDNSNode, UpdateDNSNode, DeleteDNSNode,
  SetDNSNodePriority, TestDNSNode, GetDefaultDNSMode, SetDefaultDNSMode
} from '../api/bindings';
import Modal from '../components/Modal';
import { toast } from '../lib/toast';
import { splitListInput, joinListInput } from '../lib/utils';
import { useTranslation } from '../i18n/I18nContext';

import {
  Button, Input, TextArea, TextField, Switch, Spinner,
} from '@heroui/react';

interface CertVerifyConfig {
  mode: string; names: string[]; suffixes: string[]; spki_sha256: string[]; allow_unknown_authority: boolean;
}
interface DNSNode {
  id: string; name: string; url: string; sni?: string; ips?: string[];
  ech_enabled: boolean; ech_profile_id?: string; quic: boolean;
  cert_verify: CertVerifyConfig; enabled: boolean;
}

const createDefaultCertVerify = () => ({ mode: '', names: [], suffixes: [], spki_sha256: [], allow_unknown_authority: false });
const defaultNode: Partial<DNSNode> = { name: '', url: '', sni: '', ips: [], ech_enabled: false, ech_profile_id: '', quic: false, cert_verify: createDefaultCertVerify(), enabled: true };

const DNSNodeItem: React.FC<{
  node: DNSNode; index: number; total: number;
  onEdit: (node: DNSNode) => void; onDelete: (id: string) => void;
  onMoveUp: (id: string, idx: number) => void; onMoveDown: (id: string, idx: number) => void;
  onTest: (id: string) => void; testResult: any; isTesting: boolean;
}> = ({ node, index, total, onEdit, onDelete, onMoveUp, onMoveDown, onTest, testResult, isTesting }) => {
  const { t } = useTranslation();
  const tagBase = 'rounded-full border px-2 py-0.5 text-[9px] font-bold leading-[1.6]';
  const tags: { label: string; cls: string }[] = [];
  if (node.ech_enabled) tags.push({ label: 'ECH', cls: 'border-[rgba(6,182,212,0.2)] bg-[rgba(6,182,212,0.1)] text-[#06b6d4]' });
  if (node.quic) tags.push({ label: 'QUIC', cls: 'border-success/20 bg-success/10 text-success' });
  if (node.sni) tags.push({ label: `${t('evolution.sni')}: ${node.sni}`, cls: 'border-accent/20 bg-accent/10 text-accent' });

  const vMode = node.cert_verify?.mode;
  if (vMode) {
    const modeLabels: Record<string, string> = {
      '': t('dns.modes.default'), 'strict_real': t('dns.modes.strict'),
      'allow_names': t('dns.modes.names'), 'allow_suffixes': t('dns.modes.suffixes'),
      'allow_spki': t('dns.modes.spki'), 'chain_only': t('dns.modes.chain')
    };
    tags.push({ label: `${t('dns.verify_mode')}: ${modeLabels[vMode] || vMode}`, cls: 'border-[rgba(210,153,34,0.2)] bg-[rgba(210,153,34,0.1)] text-warning' });
  }
  if (node.cert_verify?.allow_unknown_authority) tags.push({ label: t('dns.allow_unknown'), cls: 'border-danger/20 bg-danger/10 text-danger' });

  return (
    <div className="flex min-w-0 items-center gap-4 border-b border-separator px-4 py-3 transition-colors duration-200 hover:bg-surface-hover">
      <div className="flex shrink-0 flex-col items-center gap-1">
        <span className={`inline-flex ${index === 0 ? 'opacity-20' : ''}`}>
          <Button isIconOnly size="sm" variant="ghost" aria-label={t('dns.move_up')} onPress={() => onMoveUp(node.id, index)} isDisabled={index === 0} className="text-muted hover:text-accent">
            <ChevronUp size={14} />
          </Button>
        </span>
        <p className="w-5 text-center text-xs font-black text-muted">{index + 1}</p>
        <span className={`inline-flex ${index === total - 1 ? 'opacity-20' : ''}`}>
          <Button isIconOnly size="sm" variant="ghost" aria-label={t('dns.move_down')} onPress={() => onMoveDown(node.id, index)} isDisabled={index === total - 1} className="text-muted hover:text-accent">
            <ChevronDown size={14} />
          </Button>
        </span>
      </div>

      <div className="min-w-0 grow">
        <div className="flex items-center gap-2">
          <span className={`size-2 shrink-0 rounded-full ${node.enabled ? 'bg-success shadow-[0_0_6px_rgba(34,197,94,0.4)]' : 'bg-muted'}`} />
          <p className="max-w-full truncate py-0.5 text-sm font-bold">{node.name || t('common.unknown')}</p>
        </div>
        <p className="mt-0.5 block max-w-full truncate text-xs text-muted">{node.url}</p>
        {tags.length > 0 && (
          <div className="mt-1.5 flex flex-wrap gap-1.5">
            {tags.map((tag, i) => (
              <span key={i} className={`${tagBase} ${tag.cls}`}>
                {tag.label}
              </span>
            ))}
          </div>
        )}
        {node.ips && node.ips.length > 0 && (
          <div className="mt-1 flex flex-wrap gap-1.5">
            {node.ips.map((ip, i) => (
              <span key={i} className="rounded-md border border-separator bg-surface-hover px-2 py-0.5 text-[9px] text-muted">
                {ip}
              </span>
            ))}
          </div>
        )}
      </div>

      <div className="flex w-28 shrink-0 justify-end">
        {isTesting ? (
          <div className="flex items-center gap-1.5 text-accent">
            <Spinner size="sm" />
            <p className="text-xs font-bold">{t('dns.test')}...</p>
          </div>
        ) : testResult ? (
          testResult.success ? (
            <div className="flex flex-col items-end gap-0.5">
              <div className="flex items-center gap-1 text-success">
                <CheckCircle size={12} />
                <p className="text-xs font-black">{testResult.latency}</p>
              </div>
              <p className="max-w-28 truncate text-xs text-muted">{testResult.ips?.[0]}</p>
            </div>
          ) : (
            <div className="flex items-center gap-1 text-danger" title={testResult.error}>
              <AlertCircle size={12} />
              <p className="text-xs font-bold">{testResult.error || t('common.failed')}</p>
            </div>
          )
        ) : null}
      </div>

      <div className="flex shrink-0 gap-1">
        <Button size="sm" variant="ghost" onPress={() => onTest(node.id)} isDisabled={isTesting}>{t('dns.test')}</Button>
        <Button isIconOnly size="sm" variant="ghost" aria-label={t('common.edit')} onPress={() => onEdit(node)} className="text-muted hover:bg-surface-hover hover:text-accent">
          <Edit size={14} />
        </Button>
        <Button isIconOnly size="sm" variant="ghost" aria-label={t('common.delete')} onPress={() => onDelete(node.id)} className="text-muted hover:text-danger">
          <Delete size={14} />
        </Button>
      </div>
    </div>
  );
};

const DNSNodeForm: React.FC<{ initialData?: DNSNode | null; onSubmit: (data: any) => void }> = ({ initialData, onSubmit }) => {
  const { t } = useTranslation();
  const [form, setForm] = useState<any>({ ...defaultNode, ...initialData });
  const [ipInput, setIpInput] = useState((initialData?.ips || []).join('\n'));

  const CERT_VERIFY_MODES = [
    { id: '', label: t('dns.modes.default'), desc: t('dns.mode_descs.default') },
    { id: 'strict_real', label: t('dns.modes.strict'), desc: t('dns.mode_descs.strict') },
    { id: 'allow_names', label: t('dns.modes.names'), desc: t('dns.mode_descs.names') },
    { id: 'allow_suffixes', label: t('dns.modes.suffixes'), desc: t('dns.mode_descs.suffixes') },
    { id: 'allow_spki', label: t('dns.modes.spki'), desc: t('dns.mode_descs.spki') },
    { id: 'chain_only', label: t('dns.modes.chain'), desc: t('dns.mode_descs.chain') }
  ];

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const ips = splitListInput(ipInput);
    onSubmit({ ...form, ips });
  };

  const sectionLabelClass = 'text-[0.625rem] font-black uppercase tracking-[0.1em] text-muted';

  return (
    <form id="dns-form" onSubmit={handleSubmit}>
      <div className="flex flex-col gap-8">
        <div className="grid grid-cols-1 gap-6 md:grid-cols-2 xl:grid-cols-3">
          <div className="flex flex-col gap-2">
            <p className={sectionLabelClass}>
              <span className="mr-1 inline-flex items-center gap-1">
                <Antenna size={10} className="text-accent" />
              </span>
              {t('dns.node_name')}
            </p>
            <TextField
              id="dns-name"
              aria-label={t('dns.node_name')}
              value={form.name}
              onChange={(v) => setForm({ ...form, name: v })}
              isRequired
            >
              <Input />
            </TextField>
          </div>
          <div className="flex flex-col gap-2">
            <p className={sectionLabelClass}>
              <span className="mr-1 inline-flex items-center gap-1">
                <Globe size={10} className="text-accent" />
              </span>
              {t('dns.doh_url')}
            </p>
            <TextField
              id="dns-url"
              aria-label={t('dns.doh_url')}
              value={form.url}
              onChange={(v) => setForm({ ...form, url: v })}
              isRequired
            >
              <Input />
            </TextField>
          </div>
        </div>

        <div className="grid grid-cols-1 gap-6 md:grid-cols-2 xl:grid-cols-3">
          <div className="flex flex-col gap-2">
            <p className={sectionLabelClass}>{t('dns.sni_fake')}</p>
            <TextField
              aria-label={t('dns.sni_fake')}
              value={form.sni || ''}
              onChange={(v) => setForm({ ...form, sni: v })}
            >
              <Input />
            </TextField>
          </div>
          <div className="flex flex-col gap-2">
            <p className={sectionLabelClass}>{t('dns.bootstrap_ips')}</p>
            <TextField
              aria-label={t('dns.bootstrap_ips')}
              value={ipInput}
              onChange={setIpInput}
            >
              <TextArea rows={2} className="resize-none text-xs leading-relaxed" />
            </TextField>
          </div>
        </div>

        <div className="grid grid-cols-2 gap-3 rounded-2xl border border-separator bg-surface p-4 md:grid-cols-3">
          {[
            { label: t('common.enabled'), field: 'enabled' },
            { label: 'ECH', field: 'ech_enabled' },
            { label: 'QUIC', field: 'quic' },
          ].map(({ label, field }) => (
            <div
              key={field}
              onClick={() => setForm({ ...form, [field]: !form[field] })}
              className="flex min-w-0 cursor-pointer items-center justify-between rounded-2xl border border-separator px-4 py-3 transition-all duration-200 hover:border-accent"
            >
              <p className="max-w-full truncate py-0.5 text-xs font-bold">{label}</p>
              <Switch aria-label={label} isSelected={Boolean(form[field])} className="shrink-0">
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                </Switch.Content>
              </Switch>
            </div>
          ))}
        </div>

        <div className="flex flex-col gap-6 pt-2">
          <div className="relative flex flex-col gap-3 rounded-2xl border border-warning bg-surface p-4">
            <div className="mb-2 flex items-center gap-2 text-warning">
              <AlertCircle size={16} />
              <p className="text-xs font-bold uppercase tracking-[0.05em]">{t('dns.cert_policy')}</p>
            </div>
            <div className="flex flex-col gap-2">
              <p className="text-xs font-bold text-muted">{t('dns.verify_mode')}</p>
              <div className="grid grid-cols-2 gap-2 md:grid-cols-3">
                {CERT_VERIFY_MODES.map((cm) => {
                  const active = (form.cert_verify?.mode || '') === cm.id;
                  return (
                    <Button
                      key={cm.id || 'default'}
                      type="button"
                      size="sm"
                      variant="ghost"
                      onPress={() => setForm({ ...form, cert_verify: { ...form.cert_verify, mode: cm.id } })}
                      className={`justify-start rounded-lg border px-3 py-2 text-left transition-all duration-200 ${
                        active ? 'border-warning bg-[rgba(210,153,34,0.1)] text-warning' : 'border-separator bg-surface-hover text-muted hover:border-warning hover:text-foreground'
                      }`}
                    >
                      <span className="text-xs font-black tracking-[0.05em]">{cm.label}</span>
                    </Button>
                  );
                })}
              </div>
            </div>

            <div
              onClick={() => setForm({ ...form, cert_verify: { ...form.cert_verify, allow_unknown_authority: !form.cert_verify?.allow_unknown_authority } })}
              className={`flex min-w-0 cursor-pointer items-center justify-between rounded-2xl border px-4 py-3 transition-all duration-200 ${
                form.cert_verify?.allow_unknown_authority
                  ? 'border-warning bg-[rgba(210,153,34,0.1)]'
                  : 'border-separator bg-surface-hover hover:border-warning'
              }`}
            >
              <p className="max-w-full truncate py-0.5 text-xs font-bold">{t('dns.allow_unknown')}</p>
              <Switch aria-label={t('dns.allow_unknown')} isSelected={Boolean(form.cert_verify?.allow_unknown_authority)} className="shrink-0">
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                </Switch.Content>
              </Switch>
            </div>

            {(form.cert_verify?.mode === 'allow_names') && (
              <div className="flex flex-col gap-2">
                <p className="text-xs font-bold text-muted">{t('dns.allow_names')}</p>
                <TextField
                  aria-label={t('dns.allow_names')}
                  value={joinListInput(form.cert_verify?.names)}
                  onChange={(v) => setForm({ ...form, cert_verify: { ...form.cert_verify, names: splitListInput(v) } })}
                >
                  <TextArea rows={3} className="resize-none text-xs leading-relaxed" />
                </TextField>
              </div>
            )}

            {(form.cert_verify?.mode === 'allow_suffixes') && (
              <div className="flex flex-col gap-2">
                <p className="text-xs font-bold text-muted">{t('dns.allow_suffixes')}</p>
                <TextField
                  aria-label={t('dns.allow_suffixes')}
                  value={joinListInput(form.cert_verify?.suffixes)}
                  onChange={(v) => setForm({ ...form, cert_verify: { ...form.cert_verify, suffixes: splitListInput(v) } })}
                >
                  <TextArea rows={3} className="resize-none text-xs leading-relaxed" />
                </TextField>
              </div>
            )}
          </div>
        </div>
      </div>
    </form>
  );
};

const DNS: React.FC = () => {
  const { t } = useTranslation();
  const [nodes, setNodes] = useState<DNSNode[]>([]);
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [editingNode, setEditingNode] = useState<DNSNode | null>(null);
  const [pendingDeleteNode, setPendingDeleteNode] = useState<DNSNode | null>(null);
  const [testResults, setTestResults] = useState<Record<string, any>>({});
  const [testingIds, setTestingIds] = useState<Set<string>>(new Set());
  const [defaultDNSMode, setDefaultDNSMode] = useState('');

  const loadData = async () => {
    try {
      setNodes((await GetDNSNodes()) || []);
    } catch { /* backend busy */ }
  };
  useEffect(() => {
    void loadData();
    GetDefaultDNSMode().then((mode: string) => setDefaultDNSMode(String(mode || ''))).catch(() => { /* backend busy */ });
  }, []);

  const handleAdd = () => { setEditingNode(null); setIsModalOpen(true); };
  const handleEdit = (node: DNSNode) => { setEditingNode(node); setIsModalOpen(true); };
  const handleFormSubmit = async (data: any) => {
    try {
      if (editingNode?.id) await UpdateDNSNode({ ...data, id: editingNode.id });
      else await AddDNSNode(data);
      setIsModalOpen(false);
      await loadData();
      toast.success(editingNode ? t('dns.notifications.updated') : t('dns.notifications.added'));
    } catch (err: any) { toast.error(t('common.failed'), String(err)); }
  };
  const handleDelete = async () => {
    if (!pendingDeleteNode?.id) return;
    try {
      await DeleteDNSNode(pendingDeleteNode.id);
      setPendingDeleteNode(null);
      await loadData();
      toast.success(t('dns.notifications.deleted'));
    } catch (err: any) { toast.error(t('common.failed'), String(err)); }
  };
  const handleMoveUp = async (id: string, idx: number) => {
    if (idx <= 0) return;
    try { await SetDNSNodePriority(id, idx - 1); await loadData(); } catch (err: any) { toast.error(t('common.failed'), String(err)); }
  };
  const handleMoveDown = async (id: string, idx: number) => {
    if (idx >= nodes.length - 1) return;
    try { await SetDNSNodePriority(id, idx + 1); await loadData(); } catch (err: any) { toast.error(t('common.failed'), String(err)); }
  };
  const handleTest = async (id: string) => {
    setTestingIds(prev => new Set(prev).add(id));
    try { const result = await TestDNSNode(id); setTestResults(prev => ({ ...prev, [id]: result })); }
    catch (err: any) { setTestResults(prev => ({ ...prev, [id]: { success: false, error: String(err) } })); }
    finally { setTestingIds(prev => { const s = new Set(prev); s.delete(id); return s; }); }
  };
  const handleTestAll = async () => { for (const node of nodes) { void handleTest(node.id); } };

  const defaultModeOptions = [
    { id: '', label: t('dns.default_resolve.doh'), desc: t('dns.default_resolve.doh_desc') },
    { id: 'system', label: t('dns.default_resolve.system'), desc: t('dns.default_resolve.system_desc') }
  ];
  const handleDefaultMode = async (mode: string) => {
    if (mode === defaultDNSMode) return;
    try {
      await SetDefaultDNSMode(mode);
      setDefaultDNSMode(mode);
      toast.success(t('dns.default_resolve.saved'));
    } catch (err: any) { toast.error(t('common.failed'), String(err)); }
  };

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-hidden">
      <div className="mb-10 flex shrink-0 flex-wrap items-end justify-between gap-4 pt-8">
        <div className="flex items-center gap-3">
          <div className="flex rounded-xl border border-accent/10 bg-accent/10 p-2.5 text-accent">
            <Antenna size={20} />
          </div>
          <p className="text-2xl font-bold tracking-tight">{t('dns.title')}</p>
        </div>
        <div className="flex gap-2">
          <Button onPress={handleTestAll} variant="outline" size="sm"><Bolt size={14} />{t('dns.test_all')}</Button>
          <Button onPress={handleAdd} variant="primary" size="sm"><Plus size={16} strokeWidth={3} />{t('dns.add_node')}</Button>
        </div>
      </div>

      <div className="min-h-0 w-full grow overflow-y-auto overflow-x-hidden pb-12">
      <div className="mb-6 flex flex-col gap-3 rounded-2xl border border-separator bg-surface p-5">
        <div className="flex items-center gap-2 text-accent">
          <Globe size={16} />
          <p className="text-xs font-bold uppercase tracking-[0.05em]">{t('dns.default_resolve.title')}</p>
        </div>
        <p className="text-[10px] text-muted">{t('dns.default_resolve.hint')}</p>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {defaultModeOptions.map((option) => {
            const active = defaultDNSMode === option.id;
            return (
              <div key={option.id || 'doh'} onClick={() => void handleDefaultMode(option.id)} className={`flex cursor-pointer flex-col gap-1 rounded-2xl border p-3 transition-all duration-200 ${
                active ? 'border-accent bg-accent/10' : 'border-transparent hover:border-muted/50'
              }`}>
                <p className={`text-xs font-black ${active ? 'text-accent' : 'text-foreground'}`}>{option.label}</p>
                <p className="text-[10px] leading-relaxed text-muted">{option.desc}</p>
              </div>
            );
          })}
        </div>
      </div>
      <div className="overflow-hidden rounded-2xl border border-separator bg-surface">
        {nodes.length === 0 ? (
          <div className="flex flex-col items-center py-12 text-muted opacity-50">
            <Antenna size={48} strokeWidth={1} />
            <p className="mt-3 text-sm">{t('dns.no_nodes')}</p>
          </div>
        ) : (
          nodes.map((node, idx) => (
            <DNSNodeItem key={node.id} node={node} index={idx} total={nodes.length}
              onEdit={handleEdit} onDelete={(id) => setPendingDeleteNode(nodes.find(n => n.id === id) || null)}
              onMoveUp={handleMoveUp} onMoveDown={handleMoveDown} onTest={handleTest}
              testResult={testResults[node.id]} isTesting={testingIds.has(node.id)} />
          ))
        )}
      </div>
      </div>

      <Modal isOpen={isModalOpen} onClose={() => setIsModalOpen(false)} title={editingNode ? t('dns.edit_node') : t('dns.add_node')} maxWidth="2xl"
        footer={<>
          <Button type="button" onPress={() => setIsModalOpen(false)} variant="outline" size="sm">{t('common.cancel')}</Button>
          <Button type="submit" form="dns-form" variant="primary" size="sm"><Shield size={16} />
            {editingNode ? t('dns.edit_node') : t('dns.add_node')}
          </Button>
        </>}>
        <DNSNodeForm initialData={editingNode} onSubmit={handleFormSubmit} />
      </Modal>

      <Modal isOpen={Boolean(pendingDeleteNode)} onClose={() => setPendingDeleteNode(null)} title={t('dns.delete_node')} subtitle={t('dns.delete_hint')} maxWidth="md"
        footer={<>
          <Button type="button" onPress={() => setPendingDeleteNode(null)} variant="outline" size="sm">{t('common.cancel')}</Button>
          <Button type="button" onPress={handleDelete} variant="danger" size="sm">{t('common.confirm')}</Button>
        </>}>
        <p className="text-sm text-muted">
          {t('common.delete')} <span className="mx-1 font-bold text-foreground">{pendingDeleteNode?.name || t('common.unknown')}</span>{t('dns.delete_warning')}
        </p>
      </Modal>
    </div>
  );
};

export default DNS;
