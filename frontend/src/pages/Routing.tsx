import React, { useState, useEffect } from 'react';
import {
  RefreshCcw,
  Shield,
  Activity,
  Share,
  Power,
  Bolt
} from '../lib/icons';
import {
  GetAutoRoutingConfig,
  UpdateAutoRoutingConfig,
  GetAutoRoutingStatus,
  EventsOn
} from '../api/bindings';
import { toast } from '../lib/toast';
import { useTranslation } from '../i18n/I18nContext';
import { Button } from '@heroui/react';

interface FlowEntry {
  id: string;
  domain: string;
  mode: string;
  modeClass: string;
  modeDisplay: string;
}

const Routing: React.FC = () => {
  const { t } = useTranslation();
  const [flows, setFlows] = useState<FlowEntry[]>([]);
  const [config, setConfig] = useState<any>({ mode: '' });
  const [status, setStatus] = useState<any>({ enabled: false, domain_count: 0 });
  useEffect(() => {
    const loadData = async () => {
      const cfg = await GetAutoRoutingConfig();
      const s = await GetAutoRoutingStatus();
      setConfig(cfg);
      setStatus(s);
    };
    loadData();

    const unoff = EventsOn("app:route", (data: any) => {
        if (!data) return;
        const { domain, mode } = data;
        if (!domain || !mode) return;

        let modeClass = 'bg-success';
        let modeDisplay = mode.toUpperCase();
        const lowerMode = mode.toLowerCase();

        if (lowerMode.includes('direct') || lowerMode.includes('tcp')) {
            modeClass = 'bg-[rgba(107,114,128,0.9)]'; modeDisplay = 'DIRECT';
        }
        else if (lowerMode.includes('transparent')) modeClass = 'bg-danger';
        else if (lowerMode.includes('mitm') || lowerMode.includes('proxy')) modeClass = 'bg-warning';

        setFlows(prev => {
            const newFlow: FlowEntry = {
                id: crypto.randomUUID(),
                domain,
                mode,
                modeClass,
                modeDisplay
            };
            return [newFlow, ...prev].slice(0, 40);
        });
    });

    return () => unoff();
  }, []);

  const handleSave = async () => {
    await UpdateAutoRoutingConfig(config);
    toast.success(t('routing.notifications.saved'), t('routing.notifications.saved_desc'));
  };

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-hidden">
      <div className="mb-8 flex shrink-0 flex-wrap items-end justify-between gap-4 pt-8">
        <div className="flex items-center gap-3">
          <div className="flex rounded-xl border border-accent/10 bg-accent/10 p-2.5 text-accent">
            <Activity size={20} />
          </div>
          <p className="text-2xl font-bold tracking-tight">{t('routing.title')}</p>
        </div>
      </div>

      <div className="flex min-h-0 w-full grow flex-col gap-8 overflow-y-auto overflow-x-hidden pb-12">
      <div className="flex h-[340px] flex-col overflow-hidden rounded-2xl border border-separator bg-surface">
        <div className="flex shrink-0 items-center justify-between border-b border-separator px-6 py-4">
            <p className="flex items-center gap-2 text-xs font-bold uppercase tracking-[0.1em] text-muted">
                <span className="inline-flex animate-pulse text-success"><Activity size={14} /></span>
                {t('routing.traffic_flow')}
            </p>
        </div>
        <div className="relative flex grow flex-wrap content-start gap-3 overflow-y-auto p-4">
            {flows.length === 0 && (
                <div className="absolute inset-0 flex flex-col items-center justify-center text-muted opacity-40">
                    <Share size={40} strokeWidth={1} />
                    <p className="mt-3 text-xs font-bold uppercase tracking-[0.1em]">{t('routing.waiting_traffic')}</p>
                </div>
            )}
            {flows.map((flow) => (
                <div
                    key={flow.id}
                    className="flex min-w-0 max-w-full grow basis-[200px] items-center gap-2 rounded-full border border-separator bg-surface-hover px-3 py-1.5 shadow-sm"
                >
                    <p className="max-w-[240px] truncate py-0.5 text-xs font-bold" title={flow.domain}>
                        {flow.domain}
                    </p>
                    <p className="text-[0.625rem] text-muted">➔</p>
                    <p className={`rounded-full px-2 py-0.5 text-[0.5625rem] font-black uppercase text-white shadow-sm ${flow.modeClass}`}>
                        {flow.modeDisplay}
                    </p>
                </div>
            ))}
        </div>
      </div>

      <div className="grid grid-cols-1 gap-8 md:grid-cols-2 xl:grid-cols-3">
        <div className="flex flex-col gap-4">
             <div className="flex items-center gap-2 px-1">
                <span className="inline-flex text-accent"><RefreshCcw size={18} /></span>
                <p className="text-sm font-bold uppercase tracking-[0.05em] text-muted">{t('routing.strategy')}</p>
             </div>
             <div className="flex flex-col gap-6 rounded-2xl border border-separator bg-surface p-4">
                <div className="flex flex-col gap-3">
                    <p className="px-1 text-[0.625rem] font-black uppercase tracking-[0.2em] text-muted">{t('routing.mode_switch')}</p>
                    <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                        {[
                            { id: '', label: t('routing.modes.off'), icon: Power, color: 'text-muted' },
                            { id: 'default', label: t('routing.modes.smart'), icon: Bolt, color: 'text-success' }
                        ].map((opt) => {
                            const active = config.mode === opt.id;
                            return (
                                <Button
                                    key={opt.id}
                                    onPress={() => setConfig({ ...config, mode: opt.id })}
                                    variant="outline"
                                    className={`flex flex-col items-center gap-2 rounded-2xl p-3 ${
                                      active ? 'border-accent bg-accent/5 text-accent shadow-sm' : `border-separator bg-surface hover:border-accent/30 ${opt.color}`
                                    }`}
                                >
                                    <span className={`flex size-7 items-center justify-center rounded-lg bg-surface-hover ${active ? 'text-accent' : opt.color}`}>
                                        <opt.icon size={16} />
                                    </span>
                                    <span className="text-[0.625rem] font-black uppercase tracking-[0.1em]">{opt.label}</span>
                                </Button>
                            );
                        })}
                    </div>
                </div>

                <div className="flex items-center justify-between border-t border-separator pt-4">
                    <div className="min-w-0">
                        <p className="truncate text-sm font-bold">{t('routing.gfwlist_check')}</p>
                        <p className="mt-0.5 truncate text-[0.6875rem] text-muted">
                            {status.enabled ? t('routing.preloaded', { count: status.domain_count }) : t('routing.inactive')}
                        </p>
                    </div>
                </div>
                <Button
                    onPress={handleSave}
                    variant="primary"
                    className="w-full rounded-2xl py-3 font-black shadow-lg transition-transform duration-150 hover:scale-[1.01] active:scale-[0.99]"
                >
                    {t('routing.save_apply')}
                </Button>
             </div>
        </div>

        <div className="flex flex-col gap-4">
             <div className="flex items-center gap-2 px-1">
                <span className="inline-flex text-success"><Shield size={18} /></span>
                <p className="text-sm font-bold uppercase tracking-[0.05em] text-muted">{t('routing.features')}</p>
             </div>
             <div className="flex flex-col gap-4">
                {[
                    { icon: Bolt, title: t('routing.feature_smart'), color: 'text-success', bg: 'bg-success/10', desc: t('routing.feature_smart_desc') },
                    { icon: RefreshCcw, title: t('routing.feature_priority'), color: 'text-accent', bg: 'bg-accent/10', desc: t('routing.feature_priority_desc') }
                ].map((item, i) => (
                    <div key={i} className="flex gap-4 rounded-2xl border border-separator bg-surface p-4 transition-colors duration-150 hover:border-accent/40">
                        <span className={`flex size-10 shrink-0 items-center justify-center rounded-2xl bg-surface-hover ${item.color}`}>
                            <item.icon size={20} />
                        </span>
                        <div>
                            <p className="text-sm font-bold">{item.title}</p>
                            <p className="mt-1 block text-[0.6875rem] font-medium leading-[1.6] text-muted">{item.desc}</p>
                        </div>
                    </div>
                ))}
             </div>
        </div>
      </div>
      </div>
    </div>
  );
};

export default Routing;
