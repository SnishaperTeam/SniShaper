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
import { Box, Typography, TextField, Switch, IconButton, Button } from '@mui/material';
import { alpha } from '@mui/material/styles';
import { AddSiteGroup, UpdateSiteGroup, GetECHProfiles, GetNAT64Profiles, GetIPPools } from '../api/bindings';
import { useTranslation } from '../i18n/I18nContext';
import { SettingsCtx } from '../App';
import { toast } from '../lib/toast';
import { uniqueIPEntries } from '../lib/utils';
import { splitListInput } from '../lib/utils';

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
    upstreams: [] as string[],
    domains: [] as string[],
    process: '',
    dns_mode: '',
    sni_policy: '',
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
  const [upstreamsText, setUpstreamsText] = useState('');
  const [certNamesText, setCertNamesText] = useState('');
  const [certSuffixesText, setCertSuffixesText] = useState('');
  const [certSpkiText, setCertSpkiText] = useState('');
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
      const upstreams = Array.isArray(data.upstreams) ? data.upstreams.map(String) : [];
      const legacy = String(data.upstream || '').trim();
      if (legacy && legacy.toUpperCase() !== 'DIRECT' && !upstreams.includes(legacy)) {
        upstreams.unshift(legacy);
      }
      data.upstreams = upstreams;
      data.nat64_enabled = Boolean(data.nat64_enabled);
      data.nat64_profile_id = String(data.nat64_profile_id || '');
      data.ip_pool = String(data.ip_pool || '');
      data.sni_policy = String(data.sni_policy || '');
      const initialMode = String(data.mode || '').trim().toLowerCase();
      if ((initialMode === 'direct' || initialMode === 'transparent') && data.sni_policy !== 'spoof') {
        data.sni_policy = '';
      }
      data.process = String(data.process || '');
      setFormData(data);
      setUpstreamsText(upstreams.join('\n'));
      setCertNamesText((data.cert_verify.names || []).join('\n'));
      setCertSuffixesText((data.cert_verify.suffixes || []).join('\n'));
      setCertSpkiText((data.cert_verify.spki_sha256 || []).join('\n'));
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
      cert_verify: normalizeCertVerify({
        ...formData.cert_verify,
        names: splitListInput(certNamesText),
        suffixes: splitListInput(certSuffixesText),
        spki_sha256: splitListInput(certSpkiText)
      }),
      upstream: '',
      upstreams: splitListInput(upstreamsText),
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
  const tunnelSpoofMode = currentMode === 'direct' || currentMode === 'transparent';
  const SNI_POLICY_OPTIONS = tunnelSpoofMode
    ? [
        { id: '', labelKey: 'rules.form.sni_policy_default', descKey: 'rules.form.sni_policy_default_desc' },
        { id: 'spoof', labelKey: 'rules.form.sni_policy_spoof', descKey: 'rules.form.sni_policy_spoof_desc' }
      ]
    : [
        { id: '', labelKey: 'rules.form.sni_policy_default', descKey: 'rules.form.sni_policy_default_desc' },
        { id: 'none', labelKey: 'rules.form.sni_policy_none', descKey: 'rules.form.sni_policy_none_desc' },
        { id: 'original', labelKey: 'rules.form.sni_policy_original', descKey: 'rules.form.sni_policy_original_desc' },
        { id: 'fake', labelKey: 'rules.form.sni_policy_fake', descKey: 'rules.form.sni_policy_fake_desc' },
        { id: 'upstream', labelKey: 'rules.form.sni_policy_upstream', descKey: 'rules.form.sni_policy_upstream_desc' },
        ...(currentMode === 'mitm' ? [{ id: 'spoof', labelKey: 'rules.form.sni_policy_spoof', descKey: 'rules.form.sni_policy_spoof_desc' }] : [])
      ];
  const handleModeChange = (modeId: string) => {
    const next: any = { ...formData, mode: modeId };
    if ((modeId === 'direct' || modeId === 'transparent') && formData.sni_policy && formData.sni_policy !== 'spoof') {
      next.sni_policy = '';
    }
    setFormData(next);
  };
  // 域名过滤：条目保留原始索引，删除操作不受过滤影响。
  const domainEntries: { d: string; i: number }[] = (Array.isArray(formData.domains) ? formData.domains : [])
    .map((d: any, i: number) => ({ d: String(d ?? ''), i }));
  const domainFilterText = domainFilter.trim().toLowerCase();
  const visibleDomains = domainFilterText
    ? domainEntries.filter(({ d }) => d.toLowerCase().includes(domainFilterText))
    : domainEntries;
  const showSniFake = ['mitm', 'quic', 'migration', 'direct', 'transparent'].includes(currentMode);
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

  const inputRootSx = {
    bgcolor: 'action.hover',
    '&:hover .MuiOutlinedInput-notchedOutline': { borderColor: 'primary.main' },
  };
  const inputSx = { '& .MuiOutlinedInput-root': inputRootSx };

  const sectionLabelSx = {
    fontWeight: 900,
    color: 'text.secondary',
    textTransform: 'uppercase',
    letterSpacing: '0.1em',
    px: 1,
  } as const;

  const cardSx = (active: boolean, opts?: { warn?: boolean; disabled?: boolean; row?: boolean; inactiveBg?: string }) => {
    const row = opts?.row;
    const disabled = opts?.disabled;
    const warn = opts?.warn;
    const accent = (theme: any) => (warn ? theme.palette.warning.main : theme.palette.primary.main);
    return {
      borderRadius: row ? 2 : 1.5,
      border: 1,
      ...(row ? { px: 2, py: 1.5 } : { p: 1.5 }),
      display: 'flex',
      flexDirection: (row ? 'row' : 'column') as 'row' | 'column',
      alignItems: (row ? 'center' : 'flex-start') as 'center' | 'flex-start',
      justifyContent: row ? 'space-between' : undefined,
      gap: row ? 1 : 0.5,
      textAlign: 'left' as const,
      cursor: disabled ? 'not-allowed' : 'pointer',
      transition: 'all 0.2s',
      opacity: disabled ? 0.5 : 1,
      bgcolor: (theme: any) => active ? alpha(accent(theme), 0.1) : (opts?.inactiveBg || theme.palette.background.paper),
      borderColor: (theme: any) => active ? accent(theme) : theme.palette.divider,
      color: (theme: any) => active ? accent(theme) : theme.palette.text.secondary,
      '&:hover': disabled ? {} : {
        borderColor: (theme: any) => active ? accent(theme) : alpha(accent(theme), 0.6),
        bgcolor: (theme: any) => active ? alpha(accent(theme), 0.1) : (opts?.inactiveBg || 'action.hover'),
        color: (theme: any) => active ? accent(theme) : theme.palette.text.primary,
      },
    };
  };

  return (
    <Box component="form" id="rule-form" onSubmit={handleSubmit} sx={{ display: 'flex', flexDirection: 'column', gap: 2, color: 'text.primary', px: 1, pb: 1 }}>
      <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 3 }}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
          <Typography variant="caption" sx={{ ...sectionLabelSx, display: 'flex', alignItems: 'center', gap: 0.75 }}>
            <Box component="span" sx={{ display: 'inline-flex', color: 'primary.main' }}><Bolt size={10} /></Box>
            {t('rules.form.name')}
          </Typography>
          <TextField
            type="text"
            required
            size="small"
            value={formData.name}
            onChange={(e) => setFormData({ ...formData, name: e.target.value })}
            placeholder={t('rules.form.name_placeholder')}
            sx={inputSx}
          />
        </Box>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
          <Typography variant="caption" sx={{ ...sectionLabelSx, display: 'flex', alignItems: 'center', gap: 0.75 }}>
            <Box component="span" sx={{ display: 'inline-flex', color: 'primary.main' }}><Settings size={10} /></Box>
            {t('rules.form.website')}
          </Typography>
          <TextField
            type="text"
            size="small"
            value={formData.website}
            onChange={(e) => setFormData({ ...formData, website: e.target.value })}
            placeholder={t('rules.form.website_placeholder')}
            sx={inputSx}
          />
        </Box>
      </Box>

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
        <Typography variant="caption" sx={sectionLabelSx}>{t('rules.form.mode')}</Typography>
        <Box sx={{ display: 'grid', gridTemplateColumns: { xs: 'repeat(2, 1fr)', lg: 'repeat(3, 1fr)' }, gap: 1.5 }}>
          {MODES.map((m) => {
            const active = formData.mode === m.id;
            return (
              <Box key={m.id} onClick={() => handleModeChange(m.id)} sx={{ position: 'relative', overflow: 'hidden', ...cardSx(active) }}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                  <Box component="span" sx={{ display: 'inline-flex', color: active ? 'primary.main' : 'text.secondary' }}>{m.icon}</Box>
                  <Typography variant="caption" sx={{ fontSize: 12, fontWeight: 900, color: active ? 'primary.main' : 'text.primary', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%' }}>{m.label}</Typography>
                </Box>
                <Typography variant="caption" sx={{ fontSize: 9, color: 'text.secondary', fontWeight: 'medium', lineHeight: 1.4, overflow: 'hidden', textOverflow: 'ellipsis', maxWidth: '100%' }}>{m.desc}</Typography>
                {active && (
                  <Box component="span" sx={{ position: 'absolute', right: -8, bottom: -8, opacity: 0.1, color: 'primary.main', transform: 'rotate(12deg)', display: 'inline-flex' }}>{m.icon}</Box>
                )}
              </Box>
            );
          })}
        </Box>
      </Box>

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <Typography variant="caption" sx={sectionLabelSx}>{t('rules.form.domains')}</Typography>
            {(domainEntries.length !== visibleDomains.length) && (
              <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary', fontWeight: 'bold' }}>
                {t('rules.form.domain_filter_count', { shown: String(visibleDomains.length), total: String(domainEntries.length) })}
              </Typography>
            )}
          </Box>
          <Box sx={{ position: 'relative' }}>
            <TextField
              type="text"
              size="small"
              value={domainInput}
              onChange={(e) => setDomainInput(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && (e.preventDefault(), handleAddDomain())}
              placeholder={t('rules.form.domain_placeholder')}
              fullWidth
              sx={{ '& .MuiOutlinedInput-root': { ...inputRootSx, pr: 6 } }}
            />
            <IconButton
              type="button"
              size="small"
              onClick={handleAddDomain}
              aria-label={t('rules.form.add_domain')}
              sx={{ position: 'absolute', right: 8, top: '50%', transform: 'translateY(-50%)', bgcolor: 'primary.main', color: 'primary.contrastText', boxShadow: 3, p: 1, '&:hover': { bgcolor: 'primary.dark' } }}
            >
              <Plus size={20} />
            </IconButton>
          </Box>
          <TextField
            type="text"
            size="small"
            value={domainFilter}
            onChange={(e) => setDomainFilter(e.target.value)}
            placeholder={t('rules.form.domain_filter')}
            fullWidth
            sx={{ '& .MuiOutlinedInput-root': inputRootSx }}
          />
        </Box>
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, maxHeight: 120, overflowY: 'auto', p: 1.5, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2 }}>
          {(domainEntries.length === 0) ? (
            <Typography variant="caption" sx={{ fontSize: 11, color: 'text.secondary', fontStyle: 'italic', px: 1 }}>{t('rules.form.no_domains')}</Typography>
          ) : (visibleDomains.length === 0) ? (
            <Typography variant="caption" sx={{ fontSize: 11, color: 'text.secondary', fontStyle: 'italic', px: 1 }}>{t('rules.form.domain_filter_empty')}</Typography>
          ) : (
            visibleDomains.map(({ d, i }) => (
              <Box key={i} sx={{ display: 'flex', alignItems: 'center', gap: 0.5, px: 1.25, py: 0.5, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: '999px', boxShadow: 1, transition: 'all 0.2s', '&:hover': { borderColor: 'error.main' } }}>
                <Typography variant="caption" sx={{ fontSize: 11, fontWeight: 'bold' }}>{d}</Typography>
                <IconButton type="button" size="small" onClick={() => handleRemoveDomain(i)} aria-label={t('rules.form.remove_domain')} sx={{ p: 0.25, color: 'text.secondary', '&:hover': { color: 'error.main' } }}>
                  <Delete size={12} />
                </IconButton>
              </Box>
            ))
          )}
        </Box>
      </Box>

      <Box sx={{ pt: 1 }}>
        <Button
          type="button"
          variant="text"
          size="small"
          onClick={() => setShowAdvanced(!showAdvanced)}
          sx={{ color: 'primary.main', fontWeight: 900, textTransform: 'uppercase', letterSpacing: '0.15em', fontSize: '0.75rem', display: 'inline-flex', alignItems: 'center', gap: 1, '&:hover': { opacity: 0.8 } }}
        >
          {showAdvanced ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
          {showAdvanced ? t('rules.form.advanced_hide') : t('rules.form.advanced_show')}
        </Button>
      </Box>

      {showAdvanced && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 3, pt: 1 }}>
          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 3 }}>
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
              <Typography variant="caption" sx={sectionLabelSx}>{t('rules.form.dns_policy')}</Typography>
              <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 1 }}>
                {DNS_OPTIONS.map((option) => {
                  const active = String(formData.dns_mode || '') === option.id;
                  const needsIPv6 = ipv6Option(option.id);
                  const warnIPv6 = needsIPv6 && !ipv6Available;
                  return (
                    <Box key={option.id || 'default'} onClick={() => setFormData({ ...formData, dns_mode: option.id })} sx={cardSx(active, { warn: warnIPv6 })}>
                      <Typography variant="caption" sx={{ fontWeight: 900, letterSpacing: '0.05em' }}>{option.label}</Typography>
                      <Typography variant="caption" sx={{ fontSize: 10, lineHeight: 1.6, opacity: 0.8 }}>{warnIPv6 ? t('network.ipv6_only_will_fail') : option.desc}</Typography>
                    </Box>
                  );
                })}
              </Box>
            </Box>
          </Box>

          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
            <Typography variant="caption" sx={sectionLabelSx}>{t('rules.form.upstreams')}</Typography>
            <TextField
              type="text"
              multiline
              minRows={2}
              size="small"
              value={upstreamsText}
              onChange={(e) => setUpstreamsText(e.target.value)}
              placeholder={t('rules.form.upstreams_placeholder')}
              sx={inputSx}
            />
          </Box>

          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
            <Typography variant="caption" sx={sectionLabelSx}>{t('rules.form.process')}</Typography>
            <TextField
              type="text"
              size="small"
              value={formData.process || ''}
              onChange={(e) => setFormData({ ...formData, process: e.target.value })}
              placeholder={t('rules.form.process_placeholder')}
              sx={inputSx}
            />
            <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary', lineHeight: 1.5 }}>{t('rules.form.process_hint')}</Typography>
          </Box>

          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 3 }}>
            {showSniFake && (
              <>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
                  <Typography variant="caption" sx={sectionLabelSx}>{t('rules.form.sni_policy')}</Typography>
                  <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }} role="radiogroup" aria-label={t('rules.form.sni_policy')}>
                    {SNI_POLICY_OPTIONS.map((option) => {
                      const active = String(formData.sni_policy || '') === option.id;
                      return (
                        <Box key={option.id || 'default'} onClick={() => setFormData({ ...formData, sni_policy: option.id })}
                          sx={cardSx(active, { row: true, inactiveBg: 'action.hover' })}
                          role="radio" aria-checked={active} aria-label={t(option.labelKey)}>
                          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                            <Typography variant="caption" sx={{ fontWeight: 900, letterSpacing: '0.05em' }}>{t(option.labelKey)}</Typography>
                            <Typography variant="caption" sx={{ fontSize: 10, lineHeight: 1.6, opacity: 0.8 }}>{t(option.descKey)}</Typography>
                          </Box>
                        </Box>
                      );
                    })}
                  </Box>
                </Box>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
                  <Typography variant="caption" sx={sectionLabelSx}>{t('dns.sni_fake')}</Typography>
                  <TextField
                    type="text"
                    size="small"
                    value={formData.sni_fake || ''}
                    onChange={(e) => setFormData({ ...formData, sni_fake: e.target.value })}
                    placeholder={t('rules.form.placeholder_mapped')}
                    sx={inputSx}
                  />
                  <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary', lineHeight: 1.5 }}>{t('rules.form.sni_fake_hint')}</Typography>
                </Box>
              </>
            )}
            {showEchConfig && (
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
                <Typography variant="caption" sx={sectionLabelSx}>{t('proxies.ech_management')}</Typography>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
                  <Box onClick={() => setFormData({ ...formData, ech_profile_id: '' })} sx={cardSx(!formData.ech_profile_id)}>
                    <Typography variant="caption" sx={{ fontWeight: 900, letterSpacing: '0.05em' }}>{t('rules.form.ech_auto')}</Typography>
                    <Typography variant="caption" sx={{ fontSize: 10, opacity: 0.8 }}>{t('rules.form.ech_auto_hint')}</Typography>
                  </Box>
                  {echProfiles.length > 0 && (
                    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1, maxHeight: 176, overflowY: 'auto', pr: 0.5 }}>
                      {echProfiles.map((p) => {
                        const active = formData.ech_profile_id === p.id;
                        return (
                          <Box key={p.id} onClick={() => setFormData({ ...formData, ech_profile_id: p.id })} sx={cardSx(active)}>
                            <Typography variant="caption" sx={{ fontWeight: 900, letterSpacing: '0.05em' }}>{p.name}</Typography>
                            <Typography variant="caption" sx={{ fontSize: 10, opacity: 0.8 }}>{p.discovery_domain || t('rules.form.manual_ech')}</Typography>
                          </Box>
                        );
                      })}
                    </Box>
                  )}
                </Box>
              </Box>
            )}
            {showNat64Config && formData.nat64_enabled && (
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75, mt: 2 }}>
                <Typography variant="caption" sx={sectionLabelSx}>{t('rules.form.nat64_profile')}</Typography>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
                  {nat64Profiles.length === 0 ? (
                    <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary', fontWeight: 'bold', px: 1 }}>
                      {t('proxies.no_nat64')}
                    </Typography>
                  ) : (
                    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1, maxHeight: 176, overflowY: 'auto', pr: 0.5 }}>
                      {nat64Profiles.map((p) => {
                        const active = formData.nat64_profile_id === p.id;
                        const warnIPv6 = !ipv6Available;
                        return (
                          <Box key={p.id} onClick={() => setFormData({ ...formData, nat64_profile_id: p.id })} sx={cardSx(active, { warn: warnIPv6 })}>
                            <Typography variant="caption" sx={{ fontWeight: 900, letterSpacing: '0.05em' }}>{p.name}</Typography>
                            <Typography variant="caption" sx={{ fontSize: 10, opacity: 0.8 }}>{t('rules.form.prefix_label', { prefix: p.prefix })}</Typography>
                          </Box>
                        );
                      })}
                    </Box>
                  )}
                </Box>
              </Box>
            )}
          </Box>

          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 1.5, p: 2, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2 }}>
            <Box onClick={() => toggleBooleanField('enabled')} sx={cardSx(formData.enabled, { row: true, inactiveBg: 'action.hover' })}>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25 }}>{t('rules.form.enable_rule')}</Typography>
                <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary' }}>{t('rules.form.enable_hint')}</Typography>
              </Box>
              <Switch size="small" checked={Boolean(formData.enabled)} />
            </Box>
            {showEchConfig && (
              <Box onClick={() => toggleBooleanField('ech_enabled')} sx={cardSx(formData.ech_enabled, { row: true, inactiveBg: 'action.hover' })}>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                  <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', display: 'flex', alignItems: 'center', gap: 0.5, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25 }}>
                    <Box component="span" sx={{ display: 'inline-flex', color: '#06b6d4' }}><Lock size={12} /></Box>
                    {t('rules.form.ech_enable')}
                  </Typography>
                  <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary' }}>{t('rules.form.ech_hint')}</Typography>
                </Box>
                <Switch size="small" checked={Boolean(formData.ech_enabled)} />
              </Box>
            )}
            {showNat64Config && (
              <Box onClick={() => toggleBooleanField('nat64_enabled')} sx={cardSx(formData.nat64_enabled, { row: true, inactiveBg: 'action.hover', warn: !ipv6Available })}>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                  <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', display: 'flex', alignItems: 'center', gap: 0.5, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25 }}>
                    <Box component="span" sx={{ display: 'inline-flex', color: 'secondary.main' }}><Globe size={12} /></Box>
                    {t('rules.form.nat64_enable')}
                  </Typography>
                  <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary' }}>{!ipv6Available ? t('network.ipv6_nat64_will_fail') : t('rules.form.nat64_hint')}</Typography>
                </Box>
                <Switch size="small" checked={Boolean(formData.nat64_enabled)} />
              </Box>
            )}
            {showCfPool && (
              <Box onClick={() => toggleBooleanField('use_cf_pool')} sx={cardSx(formData.use_cf_pool, { row: true, inactiveBg: 'action.hover' })}>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                  <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25 }}>{t('rules.form.cf_pool')}</Typography>
                  <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary' }}>{t('rules.form.cf_pool_hint')}</Typography>
                </Box>
                <Switch size="small" checked={Boolean(formData.use_cf_pool)} />
              </Box>
            )}
          </Box>

          {showCfPool && ipPools.length > 0 && (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1, p: 2, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2 }}>
              <Typography variant="caption" sx={{ fontWeight: 'bold', textTransform: 'uppercase', letterSpacing: '0.05em', color: 'text.secondary', px: 1 }}>
                {t('rules.form.ip_pool_select')}
              </Typography>
              <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 1 }}>
                {ipPools.map((pool: any) => {
                  const active = formData.ip_pool === pool.name;
                  return (
                    <Box
                      key={pool.name}
                      onClick={() => setFormData({ ...formData, ip_pool: active ? '' : pool.name })}
                      sx={cardSx(active, { row: true, inactiveBg: 'action.hover' })}
                    >
                      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                        <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25 }}>
                          <Box component="span" sx={{ display: 'inline-flex', mr: 0.5, color: 'primary.main' }}><Globe size={12} /></Box>
                          {pool.name}
                        </Typography>
                        <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary' }}>
                          {t('rules.form.ip_pool_count', { count: uniqueIPEntries(pool.preferred_ips).length })}
                        </Typography>
                      </Box>
                      <Switch size="small" checked={active} />
                    </Box>
                  );
                })}
              </Box>
            </Box>
          )}

          {showFragment && (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5, p: 2, border: 1, borderColor: 'divider', bgcolor: 'background.paper', borderRadius: 2 }}>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'primary.main' }}>
                <Monitor size={16} />
                <Typography variant="caption" sx={{ fontWeight: 'bold', textTransform: 'uppercase', letterSpacing: '0.05em' }}>
                  {t('rules.fragment.title')}
                </Typography>
                <Box sx={{ flex: 1 }} />
                <Button size="small" onClick={resetFragment} sx={{ fontSize: 10 }}>
                  {t('rules.fragment.reset')}
                </Button>
              </Box>

              <Box onClick={() => toggleFragmentField('tcp_only')} sx={cardSx(frag.tcp_only, { row: true, inactiveBg: 'action.hover' })}>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                  <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', display: 'flex', alignItems: 'center', gap: 0.5, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25 }}>
                    <Box component="span" sx={{ display: 'inline-flex', color: 'primary.main' }}><Bolt size={12} /></Box>
                    {t('rules.fragment.tcp_only')}
                  </Typography>
                </Box>
                <Switch size="small" checked={frag.tcp_only} />
              </Box>

              <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 1.5 }}>
                <TextField
                  size="small" fullWidth type="number"
                  slotProps={{ htmlInput: { min: 1, max: 8 } }}
                  label={t('rules.fragment.records')}
                  value={frag.num_records}
                  onChange={(e) => setFragField('num_records', Number(e.target.value))}
                />
                <TextField
                  size="small" fullWidth type="number"
                  slotProps={{ htmlInput: { min: 1, max: 16 } }}
                  label={t('rules.fragment.segments')}
                  value={frag.num_segments}
                  onChange={(e) => setFragField('num_segments', Number(e.target.value))}
                />
                <TextField
                  size="small" fullWidth type="number"
                  slotProps={{ htmlInput: { min: 0, max: 500 } }}
                  label={t('rules.fragment.interval')}
                  value={frag.interval_ms}
                  onChange={(e) => setFragField('interval_ms', Number(e.target.value))}
                />
              </Box>

              <Box onClick={() => toggleFragmentField('randomize')} sx={cardSx(frag.randomize, { row: true, inactiveBg: 'action.hover' })}>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                  <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', display: 'flex', alignItems: 'center', gap: 0.5, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25 }}>
                    <Box component="span" sx={{ display: 'inline-flex', color: 'primary.main' }}><RefreshCw size={12} /></Box>
                    {t('rules.fragment.randomize')}
                  </Typography>
                  <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary', display: 'block', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%' }}>
                    {t('rules.fragment.randomize_hint')}
                  </Typography>
                </Box>
                <Switch size="small" checked={frag.randomize} />
              </Box>

              {frag.randomize && (
                <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 1.5 }}>
                  <TextField
                    size="small" fullWidth type="number"
                    slotProps={{ htmlInput: { min: 1, max: 86400 } }}
                    label={t('rules.fragment.random_min')}
                    value={frag.random_min_secs}
                    onChange={(e) => setFragField('random_min_secs', Number(e.target.value))}
                  />
                  <TextField
                    size="small" fullWidth type="number"
                    slotProps={{ htmlInput: { min: 1, max: 86400 } }}
                    label={t('rules.fragment.random_max')}
                    value={frag.random_max_secs}
                    onChange={(e) => setFragField('random_max_secs', Number(e.target.value))}
                  />
                </Box>
              )}

              <Box onClick={() => toggleFragmentField('mod_minor_ver')} sx={cardSx(frag.mod_minor_ver, { row: true, inactiveBg: 'action.hover' })}>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                  <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25 }}>
                    {t('rules.fragment.minorver')}
                  </Typography>
                </Box>
                <Switch size="small" checked={frag.mod_minor_ver} />
              </Box>

              <Box onClick={() => toggleFragmentField('oob')} sx={cardSx(frag.oob, { row: true, inactiveBg: 'action.hover' })}>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                  <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25 }}>
                    {t('rules.fragment.oob')}
                  </Typography>
                </Box>
                <Switch size="small" checked={frag.oob} />
              </Box>
            </Box>
          )}

          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5, p: 2, border: 1, borderColor: 'divider', bgcolor: 'background.paper', borderRadius: 2 }}>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'primary.main' }}>
              <Globe size={16} />
              <Typography variant="caption" sx={{ fontWeight: 'bold', textTransform: 'uppercase', letterSpacing: '0.05em' }}>
                {t('rules.quic_rewrite.title')}
              </Typography>
            </Box>
            <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary' }}>
              {t('rules.quic_rewrite.hint')}
            </Typography>

            <Box onClick={toggleQuicAll} sx={cardSx(quicAnyEnabled, { row: true, inactiveBg: 'action.hover' })}>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', py: 0.25 }}>
                  {t('rules.quic_rewrite.enable')}
                </Typography>
              </Box>
              <Switch size="small" checked={quicAnyEnabled} />
            </Box>

            <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 1.5 }}>
              {QUIC_REWRITE_FIELDS.map((f) => (
                <Box key={f} onClick={() => toggleQuicField(f)} sx={cardSx(Boolean(quic[f]), { row: true, inactiveBg: 'action.hover' })}>
                  <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', py: 0.25 }}>
                    {t(`rules.quic_rewrite.${f}`)}
                  </Typography>
                  <Switch size="small" checked={Boolean(quic[f])} />
                </Box>
              ))}
            </Box>
          </Box>

          {showCertVerify && (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5, p: 2, border: 1, borderColor: 'warning.main', bgcolor: 'background.paper', borderRadius: 2, position: 'relative' }}>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'warning.main', mb: 1 }}>
                <AlertCircle size={16} />
                <Typography variant="caption" sx={{ fontWeight: 'bold', textTransform: 'uppercase', letterSpacing: '0.05em' }}>{t('dns.cert_policy')}</Typography>
              </Box>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
                <Typography variant="caption" sx={{ fontSize: 9, fontWeight: 'bold', color: 'text.secondary' }}>{t('dns.verify_mode')}</Typography>
                <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr 1fr', md: 'repeat(3, 1fr)' }, gap: 1 }}>
                  {CERT_VERIFY_MODES.map((cm) => {
                    const active = certVerifyMode === cm.id;
                    return (
                      <Box key={cm.id || 'default'} onClick={() => setCertVerify({ mode: cm.id })} sx={cardSx(active, { warn: true, inactiveBg: 'action.hover' })}>
                        <Typography variant="caption" sx={{ fontWeight: 900, letterSpacing: '0.05em' }}>{cm.label}</Typography>
                        <Typography variant="caption" sx={{ fontSize: 10, lineHeight: 1.6, opacity: 0.8 }}>{cm.desc}</Typography>
                      </Box>
                    );
                  })}
                </Box>
              </Box>

              <Box onClick={() => setCertVerify({ allow_unknown_authority: !formData.cert_verify.allow_unknown_authority })} sx={cardSx(Boolean(formData.cert_verify.allow_unknown_authority), { warn: true, row: true, inactiveBg: 'action.hover' })}>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, minWidth: 0 }}>
                  <Typography variant="caption" sx={{ fontWeight: 'bold', color: 'text.primary', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: '100%', py: 0.25 }}>{t('dns.allow_unknown')}</Typography>
                  <Typography variant="caption" sx={{ fontSize: 10, color: 'text.secondary' }}>{t('rules.form.cert_verify_warn')}</Typography>
                </Box>
                <Switch size="small" color="warning" checked={Boolean(formData.cert_verify.allow_unknown_authority)} />
              </Box>

              {certVerifyMode === 'allow_names' && (
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
                  <Typography variant="caption" sx={{ fontSize: 9, fontWeight: 'bold', color: 'text.secondary' }}>{t('dns.allow_names')}</Typography>
                  <TextField
                    multiline
                    rows={4}
                    size="small"
                    value={certNamesText}
                    onChange={(e) => setCertNamesText(e.target.value)}
                    placeholder={t('rules.form.placeholder_domains')}
                    sx={{ ...inputSx, '& textarea': { fontSize: '0.75rem', lineHeight: 1.6, resize: 'none' } }}
                  />
                </Box>
              )}

              {certVerifyMode === 'allow_suffixes' && (
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
                  <Typography variant="caption" sx={{ fontSize: 9, fontWeight: 'bold', color: 'text.secondary' }}>{t('dns.allow_suffixes')}</Typography>
                  <TextField
                    multiline
                    rows={4}
                    size="small"
                    value={certSuffixesText}
                    onChange={(e) => setCertSuffixesText(e.target.value)}
                    placeholder={t('rules.form.placeholder_suffixes')}
                    sx={{ ...inputSx, '& textarea': { fontSize: '0.75rem', lineHeight: 1.6, resize: 'none' } }}
                  />
                </Box>
              )}

              {certVerifyMode === 'allow_spki' && (
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
                  <Typography variant="caption" sx={{ fontSize: 9, fontWeight: 'bold', color: 'text.secondary' }}>{t('rules.form.allow_spki_list')}</Typography>
                  <TextField
                    multiline
                    rows={4}
                    size="small"
                    value={certSpkiText}
                    onChange={(e) => setCertSpkiText(e.target.value)}
                    placeholder={t('rules.form.placeholder_spki')}
                    sx={{ ...inputSx, '& textarea': { fontSize: '0.75rem', lineHeight: 1.6, resize: 'none', } }}
                  />
                </Box>
              )}
            </Box>
          )}
        </Box>
      )}
    </Box>
  );
};

export default RuleForm;
