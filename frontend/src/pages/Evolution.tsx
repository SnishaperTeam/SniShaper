import React, { useState, useEffect, useRef, useContext } from 'react';
import {
  Play,
  Stop,
  Globe,
  Activity,
  Bolt,
  Shield,
  AlertCircle as ErrorIcon,
  CheckCircle,
  Cancel,
  ArrowForward,
  FileText,
  CheckSquare,
  History,
  Search,
  RefreshCw,
  Copy,
  Wifi
} from '../lib/icons';
import {
  StartEvolutionTest,
  StopEvolutionTest,
  ApplyEvolutionRule,
  GetEvolutionTestStatus,
  ResolveEvolutionIPs,
  EventsOn
} from '../api/bindings';
import Modal from '../components/Modal';
import { toast } from '../lib/toast';
import { useTranslation } from '../i18n/I18nContext';
import { SettingsCtx } from '../App';
import { Button, Input, TextArea, TextField, Switch, Spinner } from '@heroui/react';

interface TestResult {
  domain: string;
  reachable: boolean;
  method?: string;
  resolved_ips?: string[];
  best_ip?: string;
  success_ips?: string[];
  nat64_source_ip?: string;
  is_cloudflare: boolean;
  delay: number;
  error?: string;
  timestamp: string;
  step_results: StepResult[];
  generated_rule?: TempRule;
}

interface StepResult {
  step_name: string;
  success: boolean;
  delay: number;
  error?: string;
  timestamp: string;
}

interface TempRule {
  id: string;
  name: string;
  domain: string;
  mode: string;
  sni_fake?: string;
  ech_enabled: boolean;
  method: string;
  created_at: string;
  is_applied: boolean;
}

type TabType = 'test' | 'rules' | 'results';

const getMethodIcon = (method?: string) => {
  switch (method) {
    case 'direct': return <Globe size={16} />;
    case 'domain_fronting': return <Shield size={16} />;
    case 'tls_fragment': return <Globe size={16} />;
    case 'ech': return <Bolt size={16} />;
    case 'quic': return <Activity size={16} />;
    default: return <ErrorIcon size={16} />;
  }
};

const getMethodColors = (method?: string) => {
  switch (method) {
    case 'direct': return 'border-success/20 bg-success/10 text-success';
    case 'domain_fronting': return 'border-[rgba(234,88,12,0.2)] bg-[rgba(234,88,12,0.1)] text-warning';
    case 'tls_fragment': return 'border-accent/20 bg-accent/10 text-accent';
    case 'ech': return 'border-[rgba(6,182,212,0.2)] bg-[rgba(6,182,212,0.1)] text-[#06b6d4]';
    case 'quic': return 'border-[rgba(6,182,212,0.2)] bg-[rgba(6,182,212,0.1)] text-[#06b6d4]';
    default: return 'border-danger/20 bg-danger/10 text-danger';
  }
};

const Evolution: React.FC = () => {
  const { t } = useTranslation();
  const { cache } = useContext(SettingsCtx);
  const ipv6Available = cache.ipv6Available !== false;
  const [activeTab, setActiveTab] = useState<TabType>('test');
  const [domains, setDomains] = useState<string>('');
  const [enableIPv6, setEnableIPv6] = useState(false);
  const [isRunning, setIsRunning] = useState(false);
  const [results, setResults] = useState<TestResult[]>([]);
  const [progress, setProgress] = useState({ current: 0, total: 0 });
  const [tempRules, setTempRules] = useState<TempRule[]>([]);
  const [isOperating, setIsOperating] = useState(false);
  const [candidateIPs, setCandidateIPs] = useState<string>('');
  const [isResolving, setIsResolving] = useState(false);
  const [frontingSNIs, setFrontingSNIs] = useState<string>('');
  const [appliedRuleIds, setAppliedRuleIds] = useState<Set<string>>(new Set());
  const [showRuleModal, setShowRuleModal] = useState(false);
  const [selectedRule, setSelectedRule] = useState<TempRule | null>(null);
  const logsEndRef = useRef<HTMLDivElement>(null);

  const scrollToBottom = () => {
    logsEndRef.current?.scrollIntoView({ behavior: "smooth" });
  };

  useEffect(() => {
    scrollToBottom();
  }, [tempRules]);

  const getMethodLabel = (method?: string): string => {
    const key = method || 'unreachable';
    const label = t(`evolution.methods.${key}`);
    return label === `evolution.methods.${key}` ? key : label;
  };

  const getStepLabel = (stepName: string): string => {
    const key = stepName.replace(/-/g, '_');
    const label = t(`evolution.steps.${key}`);
    return label === `evolution.steps.${key}` ? stepName.replace(/_/g, ' ') : label;
  };

  // 解析候选 IP 文本框：每行一个，去空白行。
  const parseCandidateIPs = () =>
    candidateIPs.split('\n').map(s => s.trim()).filter(s => s.length > 0);

  // 复制单个 IP（结果区的 IP 均可点击复制）。
  const copyText = (text: string) => {
    navigator.clipboard?.writeText(text).then(
      () => toast.success(t('evolution.ip_copied')),
      () => toast.error(t('evolution.copy_failed'))
    );
  };

  const handleQueryIPs = async () => {
    const domainList = domains.split('\n').map(d => d.trim()).filter(d => d.length > 0);
    if (domainList.length === 0) {
      toast.error(t('evolution.empty_rules'));
      return;
    }
    setIsResolving(true);
    try {
      const ips = (await ResolveEvolutionIPs(domainList, enableIPv6)) as string[];
      setCandidateIPs((ips || []).join('\n'));
      toast.success(t('evolution.query_ips_success', { count: (ips || []).length }));
    } catch (error: any) {
      toast.error(t('evolution.query_ips_failed', { error: error?.message || error }));
    } finally {
      setIsResolving(false);
    }
  };

  const handleRandomIPs = () => {
    const lines = parseCandidateIPs();
    const existing = new Set(lines);
    const prefixes = new Set<string>();
    const v4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;
    for (const line of lines) {
      const match = line.match(v4);
      if (match && Number(match[1]) <= 255 && Number(match[2]) <= 255 && Number(match[3]) <= 255 && Number(match[4]) <= 255) {
        prefixes.add(`${match[1]}.${match[2]}.${match[3]}`);
      }
    }
    if (prefixes.size === 0) {
      toast.error(t('evolution.random_ips_need_ipv4'));
      return;
    }
    // 同网段随机生成候选：每个 /24 前缀生成 3 个未出现过的主机地址。
    const added: string[] = [];
    for (const prefix of prefixes) {
      let generated = 0;
      let attempts = 0;
      while (generated < 3 && attempts < 60) {
        attempts++;
        const ip = `${prefix}.${1 + Math.floor(Math.random() * 254)}`;
        if (existing.has(ip)) continue;
        existing.add(ip);
        added.push(ip);
        generated++;
      }
    }
    if (added.length === 0) {
      toast.error(t('evolution.random_ips_full'));
      return;
    }
    setCandidateIPs([...lines, ...added].join('\n'));
    toast.success(t('evolution.random_ips_success', { count: added.length }));
  };

  // 解析域前置 SNI 输入：逗号 / 空白分隔，留空使用默认候选。
  const parseFrontingSNIs = () =>
    frontingSNIs.split(/[\s,，]+/).map(s => s.trim()).filter(s => s.length > 0);

  const handleStartTest = async () => {
    const domainList = domains.split('\n').map(d => d.trim()).filter(d => d.length > 0);

    if (domainList.length === 0) {
      toast.error(t('evolution.empty_rules'));
      return;
    }

    const candidateList = parseCandidateIPs();
    const frontingSNIList = parseFrontingSNIs();
    setIsOperating(true);
    setIsRunning(true);
    setProgress({ current: 0, total: domainList.length });

    try {
      await StartEvolutionTest(domainList, enableIPv6, candidateList, frontingSNIList);
      toast.success(t('evolution.start_success', { count: domainList.length }));
    } catch (error: any) {
      toast.error(t('evolution.start_failed', { error: error?.message || error }));
      setIsRunning(false);
      setIsOperating(false);
    }
  };

  const handleStopTest = async () => {
    try {
      await StopEvolutionTest();
      setIsRunning(false);
      setIsOperating(false);
      toast.info(t('evolution.stop_success'));
    } catch (error: any) {
      toast.error(t('evolution.stop_failed', { error: error?.message || error }));
    }
  };

  const handleApplyRule = async (rule: TempRule) => {
    setSelectedRule(rule);
    setShowRuleModal(true);
  };

  const confirmApplyRule = async () => {
    if (!selectedRule) return;
    try {
      await ApplyEvolutionRule(selectedRule.id);
      // 后端按 mode+域名 upsert 且保留临时规则；本地标记已应用，允许再次转换覆盖。
      setAppliedRuleIds(prev => new Set(prev).add(selectedRule.id));
      setTempRules(prev => prev.map(r => (r.id === selectedRule.id ? { ...r, is_applied: true } : r)));
      toast.success(t('evolution.convert_success', { name: selectedRule.name }));
      setShowRuleModal(false);
      setSelectedRule(null);
    } catch (error: any) {
      toast.error(t('evolution.convert_failed', { error: error?.message || error }));
    }
  };

  useEffect(() => {
    const fetchStatus = async () => {
      try {
        const status: any = await GetEvolutionTestStatus();
        if (status && status.status !== 'idle') {
          setIsRunning(status.status === 'running');
          setProgress({
            current: status.progress || 0,
            total: status.total || 0
          });
          if (status.results) {
            setResults(status.results);
          }
          if (status.temp_rules) {
            setTempRules(status.temp_rules);
          } else if (status.results) {
            const newRules = status.results
              .filter((r: any) => r.generated_rule)
              .map((r: any) => r.generated_rule);
            setTempRules(newRules);
          }
        }
      } catch (e) {
        console.error(t('evolution.status_failed'), e);
      }
    };

    fetchStatus();

    const handleProgress = (data: any) => {
      setProgress({
        current: data.progress,
        total: data.total
      });
      if (data.results) {
        setResults(data.results);
      }
      if (data.temp_rules) {
        setTempRules(data.temp_rules);
      }
    };

    const handleComplete = (data: any) => {
      setIsRunning(false);
      setIsOperating(false);
      if (data.results) {
        setResults(data.results);
        const newRules = data.results
          .filter((r: TestResult) => r.generated_rule)
          .map((r: TestResult) => r.generated_rule!);
        setTempRules(newRules);
      }
      // 手动停止（后端将任务状态置为 failed）时只同步结果，不跳转、不弹完成提示
      if (data.status === 'failed') {
        return;
      }
      toast.success(t('evolution.complete_success', { count: data.results?.length || 0 }));
      setActiveTab('results');
    };

    const unlisten1 = EventsOn('evolution:progress', handleProgress);
    const unlisten2 = EventsOn('evolution:complete', handleComplete);

    return () => {
      unlisten1?.();
      unlisten2?.();
    };
  }, []);

  const successCount = results.filter(r => r.reachable).length;
  const failCount = results.filter(r => !r.reachable).length;
  const progressPercent = progress.total > 0 ? (progress.current / progress.total) * 100 : 0;
  const domainCount = domains.split('\n').filter(d => d.trim().length > 0).length;
  const ipCount = candidateIPs.split('\n').filter(s => s.trim().length > 0).length;

  const tabs = [
    { id: 'test' as TabType, label: t('evolution.tab_test'), icon: <Play size={16} />, count: undefined },
    { id: 'rules' as TabType, label: t('evolution.tab_rules'), icon: <FileText size={16} />, count: tempRules.length },
    { id: 'results' as TabType, label: t('evolution.tab_results'), icon: <Activity size={16} />, count: results.length },
  ];

  const flowSteps = [t('evolution.steps.tcping'), t('evolution.steps.domain_fronting'), t('evolution.steps.tls_fragment'), t('evolution.steps.ech'), t('evolution.steps.quic'), t('evolution.steps.direct')];

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-hidden">
      <div className="mb-10 flex shrink-0 flex-wrap items-end justify-between gap-4 pt-8">
        <div className="flex items-center gap-3">
          <div className="flex rounded-xl border border-accent/10 bg-accent/10 p-2.5 text-accent">
            <Bolt size={20} />
          </div>
          <div>
            <p className="text-2xl font-bold tracking-tight">{t('evolution.title')}</p>
            <p className="mt-0.5 block text-xs text-muted">{t('evolution.subtitle')}</p>
          </div>
        </div>
        {results.length > 0 && (
          <div className="flex items-center gap-3">
            <div className="flex items-center gap-1.5 rounded-2xl border border-success/20 bg-success/10 px-3 py-1.5 text-success">
              <CheckCircle size={14} />
              <p className="text-xs font-black">{successCount}</p>
            </div>
            <div className="flex items-center gap-1.5 rounded-2xl border border-danger/20 bg-danger/10 px-3 py-1.5 text-danger">
              <Cancel size={14} />
              <p className="text-xs font-black">{failCount}</p>
            </div>
          </div>
        )}
      </div>

      <div className="mb-6 flex shrink-0 flex-wrap gap-2">
        {tabs.map((tab) => {
          const active = activeTab === tab.id;
          return (
            <Button
              key={tab.id}
              size="sm"
              variant="ghost"
              onPress={() => setActiveTab(tab.id)}
              className={`overflow-hidden text-ellipsis whitespace-nowrap rounded-[1.25rem] px-4 py-2 text-sm font-black transition-all duration-200 ${
                active
                  ? 'border border-accent/20 bg-accent/10 text-accent'
                  : 'border border-transparent text-muted hover:bg-surface-hover hover:text-foreground'
              }`}
            >
              {tab.icon}
              {tab.label}
              {tab.count !== undefined && tab.count > 0 && (
                <span className={`ml-1 min-w-[18px] rounded-full px-1.5 py-0.5 text-center text-[10px] font-black ${
                  active ? 'bg-accent/20 text-accent' : 'bg-surface-hover text-muted'
                }`}>
                  {tab.count}
                </span>
              )}
            </Button>
          );
        })}
      </div>

      <div className="min-h-0 w-full grow overflow-y-auto overflow-x-hidden pb-12">
      <div className="w-full p-6">
      <div style={{ display: activeTab === 'test' ? 'block' : 'none' }}>
            <div className="flex flex-col gap-5">
              <div className="rounded-2xl border border-separator bg-surface p-6 shadow-sm transition-shadow duration-300 hover:shadow-md">
                <div className="mb-4 flex items-center gap-2">
                  <span className="flex rounded-lg bg-accent/10 p-1.5 text-accent">
                    <Globe size={14} />
                  </span>
                  <p className="text-sm font-black uppercase tracking-[0.01em] text-muted">{t('evolution.domain_list')}</p>
                  <p className="ml-auto text-xs text-muted">
                    {t('evolution.domain_count', { count: domainCount })}
                  </p>
                </div>
                <TextField
                  aria-label={t('evolution.domain_list')}
                  value={domains}
                  onChange={setDomains}
                  isDisabled={isRunning}
                  className="w-full"
                >
                  <TextArea rows={6} placeholder={t('evolution.placeholder')} className="w-full resize-none p-2 text-sm leading-relaxed" />
                </TextField>

                <div className="mt-4 flex items-center justify-between">
                  <div
                    onClick={() => !isRunning && ipv6Available && setEnableIPv6(!enableIPv6)}
                    className={`flex items-center gap-2.5 ${ipv6Available ? 'cursor-pointer' : 'cursor-not-allowed opacity-50'}`}
                  >
                    <Switch aria-label={t('evolution.enable_ipv6')} isSelected={enableIPv6} isDisabled={isRunning}>
                      <Switch.Content>
                        <Switch.Control>
                          <Switch.Thumb />
                        </Switch.Control>
                      </Switch.Content>
                    </Switch>
                    <p className="text-sm text-muted">
                      {t('evolution.enable_ipv6')}
                      {!ipv6Available && <span className="ml-2 text-[10px] font-black text-warning">({t('network.ipv6_warn_suffix')})</span>}
                    </p>
                  </div>

                  <div className="flex items-center gap-2">
                    {isRunning ? (
                      <Button variant="danger-soft" size="sm" className="rounded-2xl font-black" onPress={handleStopTest}>
                        <Stop size={16} />
                        {t('evolution.stop_test')}
                      </Button>
                    ) : (
                      <Button variant="primary" size="sm" className="rounded-2xl font-black" onPress={handleStartTest} isDisabled={isOperating || domains.trim().length === 0}>
                        {isOperating ? <Spinner size="sm" /> : <Play size={16} />}
                        {t('evolution.start_test')}
                      </Button>
                    )}
                  </div>
                </div>

                {isRunning && (
                  <div className="mt-5 border-t border-separator pt-4">
                    <div className="mb-2.5 flex items-center justify-between">
                      <div className="flex items-center gap-1.5 text-muted">
                        <Spinner size="sm" />
                        <p className="text-xs font-black">{t('evolution.test_progress')}</p>
                      </div>
                      <p className="rounded-xl bg-accent/10 px-2 py-0.5 text-[11px] font-black text-accent">
                        {progress.current} / {progress.total}
                      </p>
                    </div>
                    <div className="h-2.5 overflow-hidden rounded-full border border-separator bg-surface-hover">
                      <div
                        className="h-full rounded-full bg-accent animate-[ss-shimmer_2s_linear_infinite]"
                        style={{
                          width: `${progressPercent}%`,
                          background: 'linear-gradient(90deg, var(--accent), color-mix(in srgb, var(--accent) 60%, white), var(--accent))',
                          backgroundSize: '200% 100%',
                        }}
                      />
                    </div>
                    {progress.current > 0 && (
                      <p className="mt-2.5 block text-center text-xs font-black text-muted">
                        {t('evolution.testing_domain', { current: progress.current })}
                      </p>
                    )}
                  </div>
                )}
              </div>

              <div className="rounded-2xl border border-separator bg-surface p-6 shadow-sm transition-shadow duration-300 hover:shadow-md">
                <div className="mb-4 flex flex-wrap items-center gap-2">
                  <span className="flex rounded-lg bg-accent/10 p-1.5 text-accent">
                    <Wifi size={14} />
                  </span>
                  <p className="text-sm font-black uppercase tracking-[0.01em] text-muted">{t('evolution.ip_list')}</p>
                  <p className="text-xs text-muted">
                    {t('evolution.ip_count', { count: ipCount })}
                  </p>
                  <div className="ml-auto flex items-center gap-2">
                    <Button variant="outline" size="sm" className="rounded-2xl font-black" onPress={handleQueryIPs} isDisabled={isResolving || isRunning || domainCount === 0}>
                      {isResolving ? <Spinner size="sm" /> : <Search size={14} />}
                      {t('evolution.query_ips')}
                    </Button>
                    <Button variant="outline" size="sm" className="rounded-2xl font-black" onPress={handleRandomIPs} isDisabled={isRunning || ipCount === 0}>
                      <RefreshCw size={14} />
                      {t('evolution.random_ips')}
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      className="rounded-2xl font-black"
                      isDisabled={ipCount === 0}
                      onPress={() => {
                        navigator.clipboard?.writeText(candidateIPs).then(
                          () => toast.success(t('evolution.ips_copied', { count: ipCount })),
                          () => toast.error(t('evolution.copy_failed'))
                        );
                      }}
                    >
                      <Copy size={14} />
                      {t('evolution.copy_ips')}
                    </Button>
                  </div>
                </div>
                <TextField
                  aria-label={t('evolution.ip_list')}
                  value={candidateIPs}
                  onChange={setCandidateIPs}
                  isDisabled={isRunning}
                  className="w-full"
                >
                  <TextArea rows={5} placeholder={t('evolution.ip_placeholder')} className="w-full resize-none p-2 text-sm leading-relaxed" />
                </TextField>
                <p className="mt-2 block text-xs text-muted">
                  {t('evolution.ip_hint')}
                </p>
              </div>

              <div className="rounded-2xl border border-separator bg-surface p-5 shadow-sm">
                <div className="mb-3 flex items-center gap-2">
                  <span className="flex rounded-lg bg-accent/10 p-1.5 text-accent">
                    <Shield size={14} />
                  </span>
                  <p className="text-sm font-black uppercase tracking-[0.01em] text-muted">{t('evolution.fronting_sni')}</p>
                </div>
                <TextField
                  aria-label={t('evolution.fronting_sni')}
                  value={frontingSNIs}
                  onChange={setFrontingSNIs}
                  isDisabled={isRunning}
                  className="w-full"
                >
                  <Input className="w-full text-sm" placeholder={t('evolution.fronting_sni_placeholder')} />
                </TextField>
                <p className="mt-2 block text-xs text-muted">
                  {t('evolution.fronting_sni_hint')}
                </p>
              </div>

              <div className="rounded-2xl border border-separator bg-surface p-5 shadow-sm">
                <div className="mb-3 flex items-center gap-2">
                  <span className="flex rounded-lg bg-accent/10 p-1.5 text-accent">
                    <Wifi size={14} />
                  </span>
                  <p className="text-sm font-black uppercase tracking-[0.01em] text-muted">{t('evolution.test_flow')}</p>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {flowSteps.map((step, i) => (
                    <React.Fragment key={step}>
                      <p className="rounded-lg border border-separator bg-surface-hover px-2.5 py-1 text-xs font-medium text-muted">
                        {step}
                      </p>
                      {i < 5 && (
                        <span className="inline-flex self-center text-muted opacity-40">
                          <ArrowForward size={12} />
                        </span>
                      )}
                    </React.Fragment>
                  ))}
                </div>
                <p className="mt-3 block text-xs text-muted">
                  {t('evolution.test_flow_desc')}
                </p>
              </div>
            </div>
          </div>

          <div style={{ display: activeTab === 'rules' ? 'block' : 'none' }}>
            <div className="flex flex-col gap-4">
              {tempRules.length === 0 ? (
                <div className="rounded-2xl border border-separator bg-surface p-6 shadow-sm">
                  <div className="py-14 text-center">
                    <div className="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-2xl border border-separator bg-surface-hover text-muted opacity-50">
                      <FileText size={28} />
                    </div>
                    <p className="text-sm font-medium text-muted">{t('evolution.empty_rules')}</p>
                    <p className="mt-1.5 text-xs text-muted opacity-60">{t('evolution.empty_rules_desc')}</p>
                  </div>
                </div>
              ) : (
                <>
                  <div className="flex items-center justify-between">
                    <div className="flex items-center gap-2">
                      <span className="flex text-accent">
                        <FileText size={16} />
                      </span>
                      <p className="text-sm font-black">{t('evolution.temp_rules')}</p>
                      <p className="rounded-lg bg-surface-hover px-2 py-0.5 text-xs text-muted">{tempRules.length}</p>
                    </div>
                    <p className="text-xs text-muted">
                      {t('evolution.applied_count', { applied: tempRules.filter(r => r.is_applied || appliedRuleIds.has(r.id)).length, total: tempRules.length })}
                    </p>
                  </div>
                  <div className="flex flex-col gap-2">
                    {tempRules.map((rule) => {
                      const ruleApplied = rule.is_applied || appliedRuleIds.has(rule.id);
                      return (
                        <div key={rule.id} className="rounded-2xl border border-separator bg-surface p-4 transition-all duration-200 hover:border-accent/30 hover:shadow-md">
                          <div className="flex items-center gap-4">
                            <span className={`flex rounded-lg border p-1 transition-transform duration-200 hover:scale-110 ${getMethodColors(rule.method)}`}>
                              {getMethodIcon(rule.method)}
                            </span>
                            <div className="min-w-0 grow">
                              <div className="flex items-center gap-2">
                                <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap text-sm font-black">{rule.name}</p>
                                <span className={`rounded-full border px-2 py-0.5 text-[10px] font-black ${getMethodColors(rule.method)}`}>
                                  {getMethodLabel(rule.method)}
                                </span>
                                {ruleApplied && (
                                  <span className="inline-flex items-center gap-1 rounded-full border border-success/20 bg-success/10 px-2 py-0.5 text-[10px] font-black text-success">
                                    <CheckSquare size={12} />
                                    {t('evolution.applied')}
                                  </span>
                                )}
                              </div>
                              <div className="mt-1 flex items-center gap-3">
                                <p className="text-xs text-muted">{rule.domain}</p>
                                {rule.sni_fake && (
                                  <>
                                    <p className="text-xs text-muted opacity-40">|</p>
                                    <p className="text-xs text-muted">{t('evolution.sni')}: {rule.sni_fake}</p>
                                  </>
                                )}
                              </div>
                            </div>
                            <Button
                              size="sm"
                              variant="ghost"
                              className="shrink-0 rounded-lg border border-accent/20 bg-accent/10 text-xs font-black text-accent hover:bg-accent/20"
                              onPress={() => handleApplyRule(rule)}
                            >
                              <ArrowForward size={12} />
                              {ruleApplied ? t('evolution.reapply_rule') : t('evolution.convert_to_rule')}
                            </Button>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </>
              )}
            </div>
          </div>

          <div style={{ display: activeTab === 'results' ? 'block' : 'none' }}>
            <div className="flex flex-col gap-4">
              {results.length === 0 ? (
                <div className="rounded-2xl border border-separator bg-surface p-6 shadow-sm">
                  <div className="py-14 text-center">
                    <div className="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-2xl border border-separator bg-surface-hover text-muted opacity-50">
                      <Activity size={28} />
                    </div>
                    <p className="text-sm font-medium text-muted">{t('evolution.empty_results')}</p>
                    <p className="mt-1.5 text-xs text-muted opacity-60">{t('evolution.empty_results_desc')}</p>
                  </div>
                </div>
              ) : (
                <>
                  <div className="flex items-center justify-between">
                    <div className="flex items-center gap-2">
                      <span className="flex text-accent">
                        <Activity size={16} />
                      </span>
                      <p className="text-sm font-black">{t('evolution.test_results')}</p>
                      <p className="rounded-lg bg-surface-hover px-2 py-0.5 text-xs text-muted">{results.length}</p>
                    </div>
                    <div className="flex items-center gap-3">
                      <div className="flex items-center gap-1 text-success">
                        <CheckCircle size={14} />
                        <p className="text-xs font-black">{t('evolution.success_count', { count: successCount })}</p>
                      </div>
                      <div className="flex items-center gap-1 text-danger">
                        <Cancel size={14} />
                        <p className="text-xs font-black">{t('evolution.fail_count', { count: failCount })}</p>
                      </div>
                    </div>
                  </div>
                  <div className="flex flex-col gap-2">
                    {results.map((result, index) => {
                      const mc = getMethodColors(result.method);
                      return (
                        <div
                          key={index}
                          className={`rounded-2xl border p-4 transition-all duration-200 ${
                            result.reachable
                              ? 'border-separator bg-surface hover:border-accent/30 hover:shadow-md'
                              : 'border-danger/20 bg-danger/5 hover:border-danger/40'
                          }`}
                        >
                          <div className="flex items-center gap-3">
                            <span className={`flex rounded-lg border p-1 transition-transform duration-200 hover:scale-110 ${result.reachable ? mc : 'border-danger/20 bg-danger/10 text-danger'}`}>
                              {getMethodIcon(result.method)}
                            </span>

                            <div className="min-w-0 grow">
                              <div className="flex min-w-0 flex-wrap items-center gap-2">
                                <p className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap text-sm font-black">{result.domain}</p>
                                {result.reachable ? (
                                  <>
                                    <span className={`rounded-full border px-2 py-0.5 text-[10px] font-black ${mc}`}>
                                      {getMethodLabel(result.method)}
                                    </span>
                                    {result.is_cloudflare && (
                                      <span className="rounded-full border border-warning/20 bg-warning/10 px-2 py-0.5 text-[10px] font-black text-warning">
                                        {t('evolution.cloudflare')}
                                      </span>
                                    )}
                                  </>
                                ) : (
                                  <span className="rounded-full border border-danger/20 bg-danger/10 px-2 py-0.5 text-[10px] font-black text-danger">
                                    {t('evolution.unreachable')}
                                  </span>
                                )}
                              </div>
                              <div className="mt-1 flex flex-wrap items-center gap-3">
                                {result.reachable ? (
                                  <>
                                    <div className="flex items-center gap-1 text-muted">
                                      <History size={12} />
                                      <p className="py-0.5 text-xs">{t('evolution.delay', { ms: Math.round(result.delay / 1000000) })}</p>
                                    </div>
                                    {result.best_ip && (
                                      <p
                                        onClick={() => copyText(result.best_ip!)}
                                        title={t('evolution.copy_ip')}
                                        className="cursor-pointer py-0.5 text-xs text-muted transition-colors hover:text-accent"
                                      >
                                        {result.best_ip}
                                      </p>
                                    )}
                                    {result.nat64_source_ip && (
                                      <p className="py-0.5 text-xs text-muted">
                                        NAT64
                                        <span
                                          onClick={() => copyText(result.nat64_source_ip!)}
                                          title={t('evolution.copy_ip')}
                                          className="ml-1 cursor-pointer transition-colors hover:text-accent"
                                        >
                                          ← {result.nat64_source_ip}
                                        </span>
                                      </p>
                                    )}
                                  </>
                                ) : (
                                  result.error && <p className="text-xs text-danger">{result.error}</p>
                                )}
                              </div>
                            </div>

                            <p className="shrink-0 text-xs text-muted opacity-60 transition-opacity duration-200 hover:opacity-100">
                              {new Date(result.timestamp).toLocaleTimeString()}
                            </p>
                          </div>

                          {result.success_ips && result.success_ips.length > 0 && (
                            <div className="mt-2 flex flex-wrap items-center gap-2">
                              <p className="mr-1 text-xs font-black text-muted">{t('evolution.success_ips')}</p>
                              {result.success_ips.map((ip) => (
                                <p
                                  key={ip}
                                  onClick={() => copyText(ip)}
                                  title={t('evolution.copy_ip')}
                                  className="cursor-pointer rounded-full border border-separator bg-surface-hover px-2 py-0.5 text-xs text-muted transition-all duration-150 hover:border-accent/40 hover:text-accent"
                                >
                                  {ip}
                                </p>
                              ))}
                            </div>
                          )}

                          {result.step_results && result.step_results.length > 0 && (
                            <div className="mt-3 border-t border-separator pt-3">
                              <div className="flex flex-wrap gap-3">
                                {result.step_results.map((step, i) => (
                                  <span key={i} className={`flex items-center gap-1 rounded-full border px-2 py-1 text-[10px] font-black ${step.success ? 'border-success/20 bg-success/10 text-success' : 'border-danger/20 bg-danger/10 text-danger'}`}>
                                    {step.success ? <CheckCircle size={12} /> : <Cancel size={12} />}
                                    {getStepLabel(step.step_name)}
                                  </span>
                                ))}
                              </div>
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>
                </>
              )}
            </div>
          </div>
        </div>
      </div>

      <Modal
        isOpen={showRuleModal}
        onClose={() => { setShowRuleModal(false); setSelectedRule(null); }}
        title={t('evolution.confirm_title')}
      >
        {selectedRule && (
          <div className="flex flex-col gap-4">
            <p className="text-sm text-muted">
              {t('evolution.confirm_desc')}
            </p>
            <div className="rounded-2xl border border-separator bg-surface-hover p-4">
              <div className="mb-2 flex items-center gap-2">
                <p className="text-sm font-black">{selectedRule.name}</p>
                <span className={`rounded-full border px-2 py-0.5 text-[10px] font-black ${getMethodColors(selectedRule.method)}`}>
                  {getMethodLabel(selectedRule.method)}
                </span>
              </div>
              <p className="text-xs text-muted">
                {t('evolution.domain')}: {selectedRule.domain}
                {selectedRule.sni_fake && <span> | {t('evolution.sni')}: {selectedRule.sni_fake}</span>}
              </p>
            </div>
            <div className="flex justify-end gap-3">
              <Button variant="outline" size="sm" className="rounded-2xl font-black" onPress={() => { setShowRuleModal(false); setSelectedRule(null); }}>
                {t('common.cancel')}
              </Button>
              <Button variant="primary" size="sm" className="rounded-2xl font-black" onPress={confirmApplyRule}>
                {t('evolution.confirm_convert')}
              </Button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
};

export default Evolution;
