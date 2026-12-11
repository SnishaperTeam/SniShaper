import React, { useState, useEffect, useContext } from 'react';
import {
  Bolt,
  Globe,
  Monitor,
  ChevronDown,
  ChevronUp,
  Plus,
  Delete,
  Lock,
  RefreshCw,
  Settings,
  AlertCircle
} from '../lib/icons';
import {
  Button, Input, TextArea, TextField, Label, Switch,
} from '@heroui/react';
import { AddSiteGroup, UpdateSiteGroup, GetECHProfiles, GetNAT64Profiles, GetIPPools } from '../api/bindings';
import { useTranslation } from '../i18n/I18nContext';
import { SettingsCtx } from '../App';
import { toast } from '../lib/toast';

interface RuleFormProps {
  initialData?: any;
  onSuccess: () => void;
  onCancel: () => void;
}

const FRAG_DEFAULTS = { num_records: 4, num_segments: 1, interval_ms: 50, mod_minor_ver: true, oob: false, randomize: false, random_min_secs: 30, random_max_secs: 300 };

const fragFromBackend = (raw: any) => {
  const r = raw || {};
  const records = Number(r.num_records ?? FRAG_DEFAULTS.num_records) || FRAG_DEFAULTS.num_records;
  return {
    num_records: records,
    num_segments: Number(r.num_segments ?? FRAG_DEFAULTS.num_segments) || FRAG_DEFAULTS.num_segments,
    interval_ms: Math.max(0, Number(r.interval_ms ?? FRAG_DEFAULTS.interval_ms) || 0),
    mod_minor_ver: r.mod_minor_ver === undefined || r.mod_minor_ver === null
      ? FRAG_DEFAULTS.mod_minor_ver
      : Boolean(r.mod_minor_ver),
    oob: Boolean(r.oob),
    randomize: r.randomize === undefined || r.randomize === null
      ? FRAG_DEFAULTS.randomize
      : Boolean(r.randomize),
    random_min_secs: Math.max(1, Number(r.random_min_secs) || FRAG_DEFAULTS.random_min_secs),
    random_max_secs: Math.max(1, Number(r.random_max_secs) || FRAG_DEFAULTS.random_max_secs),
    tcp_only: records === 1
  };
};

const QUIC_REWRITE_FIELDS = [
  'reserved_bits',
  'prepend_ack',
  'decoy_crypto',
  'fragment_crypto',
  'double_hello',
  'punycode_sni'
] as const;

const quicFromBackend = (raw: any) => {
  const r = raw || {};
  const flags: Record<string, boolean> = {};
  QUIC_REWRITE_FIELDS.forEach((f) => {
    flags[f] = Boolean(r[f]);
  });
  return flags;
};

const normalizeCertVerify = (value: any) => {
  const next = {
    mode: '',
    names: [] as string[],
    suffixes: [] as string[],
    spki_sha256: [] as string[],
    allow_unknown_authority: false
  };
  if (!value || typeof value !== 'object') {
    return next;
  }

  next.mode = String(value.mode || '').trim();
  next.names = Array.isArray(value.names)
    ? value.names
    : Array.isArray(value.allowed_names)
      ? value.allowed_names
      : [];
  next.suffixes = Array.isArray(value.suffixes)
    ? value.suffixes
    : Array.isArray(value.allowed_suffixes)
      ? value.allowed_suffixes
      : [];
  next.spki_sha256 = Array.isArray(value.spki_sha256)
    ? value.spki_sha256
    : Array.isArray(value.allowed_spki)
      ? value.allowed_spki
      : [];
  next.allow_unknown_authority = Boolean(value.allow_unknown_authority);
  return next;
};

const RuleForm: React.FC<RuleFormProps> = ({ initialData, onSuccess, onCancel }) => {
  const { t } = useTranslation();
  const { cache } = useContext(SettingsCtx);
  const ipv6Available = cache.ipv6Available !== false;
  const ipv6Option = (id: string) => id === 'prefer_ipv6' || id === 'ipv6_only';

  const MODES = [
    { id: 'mitm', label: 'MITM', icon: <Bolt size={14} />, desc: t('rules.modes.mitm') },
    { id: 'tls-rf', label: t('rules.display.fragment'), icon: <Monitor size={14} />, desc: t('rules.modes.tls-rf') },
    { id: 'quic', label: 'QUIC', icon: <Bolt size={14} />, desc: t('rules.modes.quic') },
    { id: 'transparent', label: t('rules.display.transparent'), icon: <Monitor size={14} />, desc: t('rules.modes.transparent') },
    { id: 'direct', label: t('rules.display.direct'), icon: <Globe size={14} />, desc: t('rules.modes.direct') },
    { id: 'migration', label: t('rules.display.migration'), icon: <Globe size={14} />, desc: t('rules.modes.migration') }
  ];

  const DNS_OPTIONS = [
    { id: '', label: t('rules.dns_options.default'), desc: '' },
    { id: 'system', label: t('rules.dns_options.system'), desc: t('rules.dns_options.system_desc') },
    { id: 'prefer_ipv4', label: t('rules.dns_options.prefer_ipv4'), desc: t('rules.dns_options.prefer_ipv4') },
    { id: 'prefer_ipv6', label: t('rules.dns_options.prefer_ipv6'), desc: t('rules.dns_options.prefer_ipv6') },
    { id: 'ipv4_only', label: t('rules.dns_options.ipv4_only'), desc: t('rules.dns_options.ipv4_only') },
    { id: 'ipv6_only', label: t('rules.dns_options.ipv6_only'), desc: t('rules.dns_options.ipv6_only') }
  ];

  const CERT_VERIFY_MODES = [
    { id: 'strict_real', label: t('dns.modes.strict'), desc: t('dns.mode_descs.strict') },
    { id: 'allow_names', label: t('dns.modes.names'), desc: t('dns.mode_descs.names') },
    { id: 'allow_suffixes', label: t('dns.modes.suffixes'), desc: t('dns.mode_descs.suffixes') },
    { id: 'allow_spki', label: t('dns.modes.spki'), desc: t('dns.mode_descs.spki') },
    { id: 'chain_only', label: t('dns.modes.chain'), desc: t('dns.mode_descs.chain') },
    { id: '', label: t('rules.cert_policy.ignore'), desc: t('rules.cert_policy.ignore_hint') }
  ];

  const [formData, setFormData] = useState<any>({
    id: '',
    name: '',
    website: '',
    mode: 'mitm',
    upstream: '',
    domains: [] as string[],
    process: '',
    dns_mode: '',
    sni_fake: '',
    enabled: true,
    ech_enabled: false,
    ech_profile_id: '',
    ech_domain: '',
    use_cf_pool: false,
    ip_pool: '',
    nat64_enabled: false,
    nat64_profile_id: '',
    cert_verify: {
      mode: '',
      names: [],
      suffixes: [],
      spki_sha256: [],
      allow_unknown_authority: false
    }
  });
  const [domainInput, setDomainInput] = useState('');
  const [domainFilter, setDomainFilter] = useState('');
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [echProfiles, setEchProfiles] = useState<any[]>([]);
  const [nat64Profiles, setNat64Profiles] = useState<any[]>([]);
  const [ipPools, setIPPools] = useState<any[]>([]);

  useEffect(() => {
    const loadProfiles = async () => {
      const [ps, ns, pools] = await Promise.all([GetECHProfiles(), GetNAT64Profiles(), GetIPPools()]);
      setEchProfiles(ps || []);
      setNat64Profiles(ns || []);
      setIPPools(Array.isArray(pools) ? pools : []);
    };
    loadProfiles();

    if (initialData) {
      const data = { ...initialData };
      if (String(data.upstream || '').trim().toUpperCase() === 'DIRECT') {
        data.upstream = '';
      }
      data.cert_verify = normalizeCertVerify(data.cert_verify);
      data.nat64_enabled = Boolean(data.nat64_enabled);
      data.nat64_profile_id = String(data.nat64_profile_id || '');
      data.ip_pool = String(data.ip_pool || '');
      data.process = String(data.process || '');
      setFormData(data);
      setFrag(fragFromBackend(data.frag));
      setQuic(quicFromBackend(data.quic));
      setDomainFilter('');
    }
  }, [initialData]);

  const handleAddDomain = () => {
    if (!domainInput.trim()) return;
    const split = domainInput.split(/[\s,;]+/).filter(Boolean);
    setFormData((prev: any) => ({
      ...prev,
      domains: [...new Set([...split, ...(prev.domains || [])])]
    }));
    setDomainInput('');
  };

  const handleRemoveDomain = (idx: number) => {
    setFormData((prev: any) => ({
      ...prev,
      domains: prev.domains.filter((_: any, i: number) => i !== idx)
    }));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const payload = {
      ...formData,
      cert_verify: normalizeCertVerify(formData.cert_verify),
      upstream: String(formData.upstream || '').trim().toUpperCase() === 'DIRECT'
        ? ''
        : String(formData.upstream || '').trim(),
      frag: currentMode === 'tls-rf' ? buildFragPayload() : null,
      quic: buildQuicPayload()
    };
    try {
      if (formData.id) {
        await UpdateSiteGroup(payload);
      } else {
        await AddSiteGroup(payload);
      }
      toast.success(t('rules.notifications.save_success'));
      onSuccess();
    } catch (err: any) {
      const detail = err && typeof err.message === 'string' && err.message ? err.message : err ? String(err) : '';
      toast.error(t('rules.notifications.save_error'), detail || t('rules.notifications.save_error_hint'));
    }
  };

  const certVerifyMode = String(formData.cert_verify?.mode || '').trim();
  const setCertVerify = (patch: Record<string, any>) => setFormData({
    ...formData,
    cert_verify: {
      ...formData.cert_verify,
      ...patch
    }
  });
  const toggleBooleanField = (field: 'enabled' | 'ech_enabled' | 'use_cf_pool' | 'nat64_enabled') =>
    setFormData({ ...formData, [field]: !formData[field] });

  const currentMode = String(formData.mode || '').trim().toLowerCase();
  // 域名过滤：条目保留原始索引，删除操作不受过滤影响。
  const domainEntries: { d: string; i: number }[] = (Array.isArray(formData.domains) ? formData.domains : [])
    .map((d: any, i: number) => ({ d: String(d ?? ''), i }));
  const domainFilterText = domainFilter.trim().toLowerCase();
  const visibleDomains = domainFilterText
    ? domainEntries.filter(({ d }) => d.toLowerCase().includes(domainFilterText))
    : domainEntries;
  const showSniFake = ['mitm', 'quic', 'migration'].includes(currentMode);
  const showEchConfig = ['mitm', 'quic'].includes(currentMode);
  const showCertVerify = ['mitm', 'quic', 'migration'].includes(currentMode);
  const showNat64Config = ['mitm', 'quic', 'tls-rf', 'transparent', 'migration'].includes(currentMode);
  const showCfPool = ['mitm', 'transparent', 'tls-rf', 'quic'].includes(currentMode);
  const showFragment = currentMode === 'tls-rf';

  const [frag, setFrag] = useState<any>(fragFromBackend(null));
  const [quic, setQuic] = useState<any>(quicFromBackend(null));

  const setFragField = (field: string, value: any) => {
    setFrag((prev: any) => ({ ...prev, [field]: value }));
  };
  const toggleFragmentField = (field: 'tcp_only' | 'mod_minor_ver' | 'oob' | 'randomize') => {
    setFrag((prev: any) => {
      const next = { ...prev };
      if (field === 'tcp_only') {
        next.tcp_only = !next.tcp_only;
        next.num_records = next.tcp_only ? 1 : FRAG_DEFAULTS.num_records;
        next.num_segments = next.tcp_only ? 4 : FRAG_DEFAULTS.num_segments;
      } else {
        next[field] = !next[field];
      }
      return next;
    });
  };
  const resetFragment = () => setFrag(fragFromBackend(null));

  const buildFragPayload = () => ({
    num_records: Number(frag.num_records) || 4,
    num_segments: Number(frag.num_segments) || 1,
    interval_ms: Math.max(0, Number(frag.interval_ms) || 0),
    mod_minor_ver: Boolean(frag.mod_minor_ver),
    oob: Boolean(frag.oob),
    randomize: Boolean(frag.randomize),
    random_min_secs: Math.max(1, Number(frag.random_min_secs) || FRAG_DEFAULTS.random_min_secs),
    random_max_secs: Math.max(1, Number(frag.random_max_secs) || FRAG_DEFAULTS.random_max_secs),
    oob_ex: false
  });

  const quicAnyEnabled = QUIC_REWRITE_FIELDS.some((f) => Boolean(quic[f]));
  const toggleQuicAll = () => setQuic(() => {
    const next: Record<string, boolean> = {};
    QUIC_REWRITE_FIELDS.forEach((f) => {
      next[f] = !quicAnyEnabled && f === 'reserved_bits';
    });
    return next;
  });
  const toggleQuicField = (field: string) => setQuic((prev: any) => ({ ...prev, [field]: !prev[field] }));
  const buildQuicPayload = () => {
    if (!QUIC_REWRITE_FIELDS.some((f) => Boolean(quic[f]))) return null;
    const payload: Record<string, boolean> = {};
    QUIC_REWRITE_FIELDS.forEach((f) => {
      payload[f] = Boolean(quic[f]);
    });
    return payload;
  };

  const splitListInput = (value: string) =>
    value
      .split(/[\n,;]+/)
      .map((item) => item.trim())
      .filter(Boolean);

  const joinListInput = (items: string[] | undefined) => (items || []).join('\n');

  const sectionLabelClass = 'px-2 text-xs font-black uppercase tracking-[0.1em] text-muted';

  const cardClass = (active: boolean, opts?: { warn?: boolean; disabled?: boolean; row?: boolean; inactiveBg?: boolean }) => {
    const warn = opts?.warn;
    const row = opts?.row;
    const activeCls = warn
      ? 'border-warning bg-warning/10 text-warning'
      : 'border-accent bg-accent/10 text-accent';
    const inactiveCls = warn
      ? 'border-separator bg-surface text-muted hover:border-warning/60 hover:bg-surface-hover hover:text-foreground'
      : 'border-separator bg-surface text-muted hover:border-accent/60 hover:bg-surface-hover hover:text-foreground';
    return [
      'flex cursor-pointer border text-left transition-all duration-200',
      row ? 'flex-row items-center justify-between gap-2 rounded-2xl px-4 py-3' : 'flex-col items-start gap-1 rounded-xl p-3',
      opts?.disabled ? 'pointer-events-none opacity-50' : '',
      active
        ? activeCls
        : opts?.inactiveBg
          ? inactiveCls.replace('bg-surface', 'bg-surface-hover')
          : inactiveCls,
    ].filter(Boolean).join(' ');
  };

  const ToggleSwitch = ({ checked, label }: { checked: boolean; label: string }) => (
    <Switch aria-label={label} isSelected={checked}>
      <Switch.Content>
        <Switch.Control>
          <Switch.Thumb />
        </Switch.Control>
      </Switch.Content>
    </Switch>
  );

  return (
    <form id="rule-form" onSubmit={handleSubmit} className="flex flex-col gap-4 px-2 pb-2 text-foreground">
      <div className="grid grid-cols-1 gap-6 md:grid-cols-2">
        <div className="flex flex-col gap-2">
          <p className={`${sectionLabelClass} flex items-center gap-2`}>
            <span className="inline-flex text-accent"><Bolt size={10} /></span>
            {t('rules.form.name')}
          </p>
          <TextField
            aria-label={t('rules.form.name')}
            value={formData.name}
            onChange={(v) => setFormData({ ...formData, name: v })}
            isRequired
          >
            <Input placeholder={t('rules.form.name_placeholder')} />
          </TextField>
        </div>
        <div className="flex flex-col gap-2">
          <p className={`${sectionLabelClass} flex items-center gap-2`}>
            <span className="inline-flex text-accent"><Settings size={10} /></span>
            {t('rules.form.website')}
          </p>
          <TextField
            aria-label={t('rules.form.website')}
            value={formData.website}
            onChange={(v) => setFormData({ ...formData, website: v })}
          >
            <Input placeholder={t('rules.form.website_placeholder')} />
          </TextField>
        </div>
      </div>

      <div className="flex flex-col gap-3">
        <p className={sectionLabelClass}>{t('rules.form.mode')}</p>
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-3">
          {MODES.map((m) => {
            const active = formData.mode === m.id;
            return (
              <div key={m.id} onClick={() => setFormData({ ...formData, mode: m.id })} className={`relative overflow-hidden ${cardClass(active)}`}>
                <div className="flex items-center gap-2">
                  <span className={`inline-flex ${active ? 'text-accent' : 'text-muted'}`}>{m.icon}</span>
                  <p className={`max-w-full truncate text-xs font-black ${active ? 'text-accent' : 'text-foreground'}`}>{m.label}</p>
                </div>
                <p className="max-w-full truncate text-[9px] font-medium leading-tight text-muted">{m.desc}</p>
                {active && (
                  <span className="absolute -bottom-2 -right-2 inline-flex rotate-12 text-accent opacity-10">{m.icon}</span>
                )}
              </div>
            );
          })}
        </div>
      </div>

      <div className="flex flex-col gap-3">
        <div className="flex flex-col gap-3">
          <div className="flex items-center gap-2">
            <p className={sectionLabelClass}>{t('rules.form.domains')}</p>
            {(domainEntries.length !== visibleDomains.length) && (
              <p className="text-[10px] font-bold text-muted">
                {t('rules.form.domain_filter_count', { shown: String(visibleDomains.length), total: String(domainEntries.length) })}
              </p>
            )}
          </div>
          <div className="flex gap-2">
            <TextField
              aria-label={t('rules.form.domains')}
              className="flex-1"
              value={domainInput}
              onChange={setDomainInput}
            >
              <Input placeholder={t('rules.form.domain_placeholder')} />
            </TextField>
            <Button type="button" aria-label={t('rules.form.add_domain')} variant="primary" size="sm" onPress={handleAddDomain}>
              <Plus size={20} />
            </Button>
          </div>
          <TextField
            aria-label={t('rules.form.domain_filter')}
            value={domainFilter}
            onChange={setDomainFilter}
          >
            <Input placeholder={t('rules.form.domain_filter')} />
          </TextField>
        </div>
        <div className="flex max-h-[120px] flex-wrap gap-2 overflow-y-auto rounded-2xl border border-separator bg-surface p-3">
          {(domainEntries.length === 0) ? (
            <p className="px-2 text-[11px] italic text-muted">{t('rules.form.no_domains')}</p>
          ) : (visibleDomains.length === 0) ? (
            <p className="px-2 text-[11px] italic text-muted">{t('rules.form.domain_filter_empty')}</p>
          ) : (
            visibleDomains.map(({ d, i }) => (
              <div key={i} className="flex items-center gap-1 rounded-full border border-separator bg-surface px-2.5 py-1 shadow-sm transition-all duration-200 hover:border-danger">
                <p className="text-[11px] font-bold">{d}</p>
                <button type="button" aria-label={t('rules.form.remove_domain')} onClick={() => handleRemoveDomain(i)} className="p-0.5 text-muted hover:text-danger">
                  <Delete size={12} />
                </button>
              </div>
            ))
          )}
        </div>
      </div>

      <div className="pt-1">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onPress={() => setShowAdvanced(!showAdvanced)}
          className="text-xs font-black uppercase tracking-[0.15em] text-accent"
        >
          {showAdvanced ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
          {showAdvanced ? t('rules.form.advanced_hide') : t('rules.form.advanced_show')}
        </Button>
      </div>

      {showAdvanced && (
        <div className="flex flex-col gap-6 pt-1">
          <div className="grid grid-cols-1 gap-6 md:grid-cols-2">
            <div className="flex flex-col gap-2">
              <p className={sectionLabelClass}>{t('rules.form.upstream')}</p>
              <TextField
                aria-label={t('rules.form.upstream')}
                value={formData.upstream}
                onChange={(v) => setFormData({ ...formData, upstream: v })}
              >
                <Input placeholder={t('rules.form.upstream_placeholder')} />
              </TextField>
            </div>
            <div className="flex flex-col gap-2">
              <p className={sectionLabelClass}>{t('rules.form.dns_policy')}</p>
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                {DNS_OPTIONS.map((option) => {
                  const active = String(formData.dns_mode || '') === option.id;
                  const needsIPv6 = ipv6Option(option.id);
                  const warnIPv6 = needsIPv6 && !ipv6Available;
                  return (
                    <div key={option.id || 'default'} onClick={() => setFormData({ ...formData, dns_mode: option.id })} className={cardClass(active, { warn: warnIPv6 })}>
                      <p className="text-xs font-black tracking-[0.05em]">{option.label}</p>
                      <p className="text-[10px] leading-relaxed opacity-80">{warnIPv6 ? t('network.ipv6_only_will_fail') : option.desc}</p>
                    </div>
                  );
                })}
              </div>
            </div>
          </div>

          <div className="flex flex-col gap-2">
            <p className={sectionLabelClass}>{t('rules.form.process')}</p>
            <TextField
              aria-label={t('rules.form.process')}
              value={formData.process || ''}
              onChange={(v) => setFormData({ ...formData, process: v })}
            >
              <Input placeholder={t('rules.form.process_placeholder')} />
            </TextField>
            <p className="text-[10px] leading-normal text-muted">{t('rules.form.process_hint')}</p>
          </div>

          <div className="grid grid-cols-1 gap-6 md:grid-cols-2">
            {showSniFake && (
              <div className="flex flex-col gap-2">
                <p className={sectionLabelClass}>{t('dns.sni_fake')}</p>
                <TextField
                  aria-label={t('dns.sni_fake')}
                  value={formData.sni_fake}
                  onChange={(v) => setFormData({ ...formData, sni_fake: v })}
                >
                  <Input placeholder={t('rules.form.placeholder_mapped')} />
                </TextField>
              </div>
            )}
            {showEchConfig && (
              <div className="flex flex-col gap-2">
                <p className={sectionLabelClass}>{t('proxies.ech_management')}</p>
                <div className="flex flex-col gap-2">
                  <div onClick={() => setFormData({ ...formData, ech_profile_id: '' })} className={cardClass(!formData.ech_profile_id)}>
                    <p className="text-xs font-black tracking-[0.05em]">{t('rules.form.ech_auto')}</p>
                    <p className="text-[10px] opacity-80">{t('rules.form.ech_auto_hint')}</p>
                  </div>
                  {echProfiles.length > 0 && (
                    <div className="flex max-h-[176px] flex-col gap-2 overflow-y-auto pr-1">
                      {echProfiles.map((p) => {
                        const active = formData.ech_profile_id === p.id;
                        return (
                          <div key={p.id} onClick={() => setFormData({ ...formData, ech_profile_id: p.id })} className={cardClass(active)}>
                            <p className="text-xs font-black tracking-[0.05em]">{p.name}</p>
                            <p className="text-[10px] opacity-80">{p.discovery_domain || t('rules.form.manual_ech')}</p>
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              </div>
            )}
            {showNat64Config && formData.nat64_enabled && (
              <div className="mt-8 flex flex-col gap-2">
                <p className={sectionLabelClass}>{t('rules.form.nat64_profile')}</p>
                <div className="flex flex-col gap-2">
                  {nat64Profiles.length === 0 ? (
                    <p className="px-2 text-[10px] font-bold text-muted">
                      {t('proxies.no_nat64')}
                    </p>
                  ) : (
                    <div className="flex max-h-[176px] flex-col gap-2 overflow-y-auto pr-1">
                      {nat64Profiles.map((p) => {
                        const active = formData.nat64_profile_id === p.id;
                        const warnIPv6 = !ipv6Available;
                        return (
                          <div key={p.id} onClick={() => setFormData({ ...formData, nat64_profile_id: p.id })} className={cardClass(active, { warn: warnIPv6 })}>
                            <p className="text-xs font-black tracking-[0.05em]">{p.name}</p>
                            <p className="text-[10px] opacity-80">{t('rules.form.prefix_label', { prefix: p.prefix })}</p>
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              </div>
            )}
          </div>

          <div className="grid grid-cols-1 gap-3 rounded-2xl border border-separator bg-surface p-4">
            <div onClick={() => toggleBooleanField('enabled')} className={cardClass(formData.enabled, { row: true, inactiveBg: true })}>
              <div className="flex min-w-0 flex-col gap-1">
                <p className="max-w-full truncate py-0.5 text-xs font-bold text-foreground">{t('rules.form.enable_rule')}</p>
                <p className="text-[10px] text-muted">{t('rules.form.enable_hint')}</p>
              </div>
              <ToggleSwitch checked={Boolean(formData.enabled)} label={t('rules.form.enable_rule')} />
            </div>
            {showEchConfig && (
              <div onClick={() => toggleBooleanField('ech_enabled')} className={cardClass(formData.ech_enabled, { row: true, inactiveBg: true })}>
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="flex max-w-full items-center gap-1 truncate py-0.5 text-xs font-bold text-foreground">
                    <span className="inline-flex text-[#06b6d4]"><Lock size={12} /></span>
                    {t('rules.form.ech_enable')}
                  </p>
                  <p className="text-[10px] text-muted">{t('rules.form.ech_hint')}</p>
                </div>
                <ToggleSwitch checked={Boolean(formData.ech_enabled)} label={t('rules.form.ech_enable')} />
              </div>
            )}
            {showNat64Config && (
              <div onClick={() => toggleBooleanField('nat64_enabled')} className={cardClass(formData.nat64_enabled, { row: true, inactiveBg: true, warn: !ipv6Available })}>
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="flex max-w-full items-center gap-1 truncate py-0.5 text-xs font-bold text-foreground">
                    <span className="inline-flex text-accent"><Globe size={12} /></span>
                    {t('rules.form.nat64_enable')}
                  </p>
                  <p className="text-[10px] text-muted">{!ipv6Available ? t('network.ipv6_nat64_will_fail') : t('rules.form.nat64_hint')}</p>
                </div>
                <ToggleSwitch checked={Boolean(formData.nat64_enabled)} label={t('rules.form.nat64_enable')} />
              </div>
            )}
            {showCfPool && (
              <div onClick={() => toggleBooleanField('use_cf_pool')} className={cardClass(formData.use_cf_pool, { row: true, inactiveBg: true })}>
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="max-w-full truncate py-0.5 text-xs font-bold text-foreground">{t('rules.form.cf_pool')}</p>
                  <p className="text-[10px] text-muted">{t('rules.form.cf_pool_hint')}</p>
                </div>
                <ToggleSwitch checked={Boolean(formData.use_cf_pool)} label={t('rules.form.cf_pool')} />
              </div>
            )}
          </div>

          {showCfPool && ipPools.length > 0 && (
            <div className="flex flex-col gap-2 rounded-2xl border border-separator bg-surface p-4">
              <p className="px-2 text-xs font-bold uppercase tracking-[0.05em] text-muted">
                {t('rules.form.ip_pool_select')}
              </p>
              <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
                {ipPools.map((pool: any) => {
                  const active = formData.ip_pool === pool.name;
                  return (
                    <div
                      key={pool.name}
                      onClick={() => setFormData({ ...formData, ip_pool: active ? '' : pool.name })}
                      className={cardClass(active, { row: true, inactiveBg: true })}
                    >
                      <div className="flex min-w-0 flex-col gap-1">
                        <p className="flex max-w-full items-center truncate py-0.5 text-xs font-bold text-foreground">
                          <span className="mr-1 inline-flex text-accent"><Globe size={12} /></span>
                          {pool.name}
                        </p>
                        <p className="text-[10px] text-muted">
                          {t('rules.form.ip_pool_count', { count: (pool.preferred_ips || []).length })}
                        </p>
                      </div>
                      <ToggleSwitch checked={active} label={pool.name} />
                    </div>
                  );
                })}
              </div>
            </div>
          )}

          {showFragment && (
            <div className="flex flex-col gap-3 rounded-2xl border border-separator bg-surface p-4">
              <div className="flex items-center gap-2 text-accent">
                <Monitor size={16} />
                <p className="text-xs font-bold uppercase tracking-[0.05em]">
                  {t('rules.fragment.title')}
                </p>
                <div className="flex-1" />
                <Button size="sm" variant="ghost" onPress={resetFragment} className="text-[10px]">
                  {t('rules.fragment.reset')}
                </Button>
              </div>

              <div onClick={() => toggleFragmentField('tcp_only')} className={cardClass(frag.tcp_only, { row: true, inactiveBg: true })}>
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="flex max-w-full items-center gap-1 truncate py-0.5 text-xs font-bold text-foreground">
                    <span className="inline-flex text-accent"><Bolt size={12} /></span>
                    {t('rules.fragment.tcp_only')}
                  </p>
                </div>
                <ToggleSwitch checked={frag.tcp_only} label={t('rules.fragment.tcp_only')} />
              </div>

              <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                <TextField
                  value={frag.num_records}
                  onChange={(v) => setFragField('num_records', Number(v))}
                  aria-label={t('rules.fragment.records')}
                >
                  <Label>{t('rules.fragment.records')}</Label>
                  <Input type="number" min={1} max={8} />
                </TextField>
                <TextField
                  value={frag.num_segments}
                  onChange={(v) => setFragField('num_segments', Number(v))}
                  aria-label={t('rules.fragment.segments')}
                >
                  <Label>{t('rules.fragment.segments')}</Label>
                  <Input type="number" min={1} max={16} />
                </TextField>
                <TextField
                  value={frag.interval_ms}
                  onChange={(v) => setFragField('interval_ms', Number(v))}
                  aria-label={t('rules.fragment.interval')}
                >
                  <Label>{t('rules.fragment.interval')}</Label>
                  <Input type="number" min={0} max={500} />
                </TextField>
              </div>

              <div onClick={() => toggleFragmentField('randomize')} className={cardClass(frag.randomize, { row: true, inactiveBg: true })}>
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="flex max-w-full items-center gap-1 truncate py-0.5 text-xs font-bold text-foreground">
                    <span className="inline-flex text-accent"><RefreshCw size={12} /></span>
                    {t('rules.fragment.randomize')}
                  </p>
                  <p className="max-w-full truncate text-[10px] text-muted">
                    {t('rules.fragment.randomize_hint')}
                  </p>
                </div>
                <ToggleSwitch checked={frag.randomize} label={t('rules.fragment.randomize')} />
              </div>

              {frag.randomize && (
                <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                  <TextField
                    value={frag.random_min_secs}
                    onChange={(v) => setFragField('random_min_secs', Number(v))}
                    aria-label={t('rules.fragment.random_min')}
                  >
                    <Label>{t('rules.fragment.random_min')}</Label>
                    <Input type="number" min={1} max={86400} />
                  </TextField>
                  <TextField
                    value={frag.random_max_secs}
                    onChange={(v) => setFragField('random_max_secs', Number(v))}
                    aria-label={t('rules.fragment.random_max')}
                  >
                    <Label>{t('rules.fragment.random_max')}</Label>
                    <Input type="number" min={1} max={86400} />
                  </TextField>
                </div>
              )}

              <div onClick={() => toggleFragmentField('mod_minor_ver')} className={cardClass(frag.mod_minor_ver, { row: true, inactiveBg: true })}>
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="max-w-full truncate py-0.5 text-xs font-bold text-foreground">
                    {t('rules.fragment.minorver')}
                  </p>
                </div>
                <ToggleSwitch checked={frag.mod_minor_ver} label={t('rules.fragment.minorver')} />
              </div>

              <div onClick={() => toggleFragmentField('oob')} className={cardClass(frag.oob, { row: true, inactiveBg: true })}>
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="max-w-full truncate py-0.5 text-xs font-bold text-foreground">
                    {t('rules.fragment.oob')}
                  </p>
                </div>
                <ToggleSwitch checked={frag.oob} label={t('rules.fragment.oob')} />
              </div>
            </div>
          )}

          <div className="flex flex-col gap-3 rounded-2xl border border-separator bg-surface p-4">
            <div className="flex items-center gap-2 text-accent">
              <Globe size={16} />
              <p className="text-xs font-bold uppercase tracking-[0.05em]">
                {t('rules.quic_rewrite.title')}
              </p>
            </div>
            <p className="text-[10px] text-muted">
              {t('rules.quic_rewrite.hint')}
            </p>

            <div onClick={toggleQuicAll} className={cardClass(quicAnyEnabled, { row: true, inactiveBg: true })}>
              <div className="flex min-w-0 flex-col gap-1">
                <p className="py-0.5 text-xs font-bold text-foreground">
                  {t('rules.quic_rewrite.enable')}
                </p>
              </div>
              <ToggleSwitch checked={quicAnyEnabled} label={t('rules.quic_rewrite.enable')} />
            </div>

            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              {QUIC_REWRITE_FIELDS.map((f) => (
                <div key={f} onClick={() => toggleQuicField(f)} className={cardClass(Boolean(quic[f]), { row: true, inactiveBg: true })}>
                  <p className="py-0.5 text-xs font-bold text-foreground">
                    {t(`rules.quic_rewrite.${f}`)}
                  </p>
                  <ToggleSwitch checked={Boolean(quic[f])} label={t(`rules.quic_rewrite.${f}`)} />
                </div>
              ))}
            </div>
          </div>

          {showCertVerify && (
            <div className="relative flex flex-col gap-3 rounded-2xl border border-warning bg-surface p-4">
              <div className="mb-1 flex items-center gap-2 text-warning">
                <AlertCircle size={16} />
                <p className="text-xs font-bold uppercase tracking-[0.05em]">{t('dns.cert_policy')}</p>
              </div>
              <div className="flex flex-col gap-2">
                <p className="text-[9px] font-bold text-muted">{t('dns.verify_mode')}</p>
                <div className="grid grid-cols-2 gap-2 md:grid-cols-3">
                  {CERT_VERIFY_MODES.map((cm) => {
                    const active = certVerifyMode === cm.id;
                    return (
                      <div key={cm.id || 'default'} onClick={() => setCertVerify({ mode: cm.id })} className={cardClass(active, { warn: true, inactiveBg: true })}>
                        <p className="text-xs font-black tracking-[0.05em]">{cm.label}</p>
                        <p className="text-[10px] leading-relaxed opacity-80">{cm.desc}</p>
                      </div>
                    );
                  })}
                </div>
              </div>

              <div onClick={() => setCertVerify({ allow_unknown_authority: !formData.cert_verify.allow_unknown_authority })} className={cardClass(Boolean(formData.cert_verify.allow_unknown_authority), { warn: true, row: true, inactiveBg: true })}>
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="max-w-full truncate py-0.5 text-xs font-bold text-foreground">{t('dns.allow_unknown')}</p>
                  <p className="text-[10px] text-muted">{t('rules.form.cert_verify_warn')}</p>
                </div>
                <ToggleSwitch checked={Boolean(formData.cert_verify.allow_unknown_authority)} label={t('dns.allow_unknown')} />
              </div>

              {certVerifyMode === 'allow_names' && (
                <div className="flex flex-col gap-1.5">
                  <p className="text-[9px] font-bold text-muted">{t('dns.allow_names')}</p>
                  <TextField
                    aria-label={t('dns.allow_names')}
                    value={joinListInput(formData.cert_verify.names)}
                    onChange={(v) => setCertVerify({ names: splitListInput(v) })}
                  >
                    <TextArea rows={4} placeholder={t('rules.form.placeholder_domains')} className="resize-none text-xs leading-relaxed" />
                  </TextField>
                </div>
              )}

              {certVerifyMode === 'allow_suffixes' && (
                <div className="flex flex-col gap-1.5">
                  <p className="text-[9px] font-bold text-muted">{t('dns.allow_suffixes')}</p>
                  <TextField
                    aria-label={t('dns.allow_suffixes')}
                    value={joinListInput(formData.cert_verify.suffixes)}
                    onChange={(v) => setCertVerify({ suffixes: splitListInput(v) })}
                  >
                    <TextArea rows={4} placeholder={t('rules.form.placeholder_suffixes')} className="resize-none text-xs leading-relaxed" />
                  </TextField>
                </div>
              )}

              {certVerifyMode === 'allow_spki' && (
                <div className="flex flex-col gap-1.5">
                  <p className="text-[9px] font-bold text-muted">{t('rules.form.allow_spki_list')}</p>
                  <TextField
                    aria-label={t('rules.form.allow_spki_list')}
                    value={joinListInput(formData.cert_verify.spki_sha256)}
                    onChange={(v) => setCertVerify({ spki_sha256: splitListInput(v) })}
                  >
                    <TextArea rows={4} placeholder={t('rules.form.placeholder_spki')} className="resize-none text-xs leading-relaxed" />
                  </TextField>
                </div>
              )}
            </div>
          )}
        </div>
      )}
    </form>
  );
};

export default RuleForm;
