import React, { useState, useEffect } from 'react';
import {
  Shield, Search, Save
} from '../lib/icons';
import { UpsertECHProfile, FetchECHConfig, GetDNSNodes } from '../api/bindings';
import { useTranslation } from '../i18n/I18nContext';
import {
  Button, Input, TextArea, TextField, Label, Alert, Spinner, Switch,
} from '@heroui/react';

interface ECHProfileFormProps {
  initialData?: any;
  onSuccess: () => void;
  onCancel: () => void;
}

const ECHProfileForm: React.FC<ECHProfileFormProps> = ({ initialData, onSuccess, onCancel }) => {
  const { t } = useTranslation();
  const [formData, setFormData] = useState<any>({
    id: '',
    name: '',
    discovery_domain: '',
    doh_upstream: '',
    config: '',
    auto_update: true
  });
  const [isFetching, setIsFetching] = useState(false);
  const [fetchError, setFetchError] = useState('');
  const [fetchSuccess, setFetchSuccess] = useState(false);

  useEffect(() => {
    const init = async () => {
      let currentData = initialData || {};

      if (!currentData.id && !currentData.doh_upstream) {
        try {
          const dnsNodes = await GetDNSNodes();
          if (dnsNodes && dnsNodes.length > 0) {
            const firstNode = dnsNodes.find((n: any) => n.enabled) || dnsNodes[0];
            if (firstNode && firstNode.url) {
              currentData.doh_upstream = firstNode.url;
            }
          }
        } catch (e) {
          console.error("Failed to fetch DNS nodes for ECH default", e);
        }

        if (!currentData.doh_upstream) {
          currentData.doh_upstream = 'https://cloudflare-dns.com/dns-query';
        }
      }

      setFormData((prev: any) => ({ ...prev, ...currentData }));
    };

    init();
  }, [initialData]);

  const handleFetch = async () => {
    if (!formData.discovery_domain) {
      setFetchError(t('ech_form.domain_placeholder'));
      return;
    }
    setIsFetching(true);
    setFetchError('');
    setFetchSuccess(false);

    try {
      const result = await FetchECHConfig(formData.discovery_domain, formData.doh_upstream);
      if (result && result.length > 10) {
        setFormData((prev: any) => ({ ...prev, config: result }));
        setFetchSuccess(true);
      } else {
        setFetchError(t('ech_form.probe_failed'));
      }
    } catch (e: any) {
      setFetchError(`${t('common.error')}: ${e.message || e}`);
    } finally {
      setIsFetching(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    await UpsertECHProfile(formData);
    onSuccess();
  };

  return (
    <form onSubmit={handleSubmit}>
      <div className="flex flex-col items-stretch gap-6 text-foreground">
        <div className="rounded-2xl border border-accent/20 bg-accent/5 p-3">
          <div className="mb-3 flex items-center gap-3">
            <Shield size={24} className="text-accent" />
            <div className="flex flex-col gap-0.5">
              <p className="text-sm font-bold uppercase tracking-[0.05em] text-accent">
                {t('ech_form.title')}
              </p>
              <p className="text-xs font-medium text-accent opacity-70">
                {t('ech_form.subtitle')}
              </p>
            </div>
          </div>

          <div className="flex items-center gap-3">
            <TextField
              aria-label={t('ech_form.domain_placeholder')}
              className="flex-1"
              value={formData.discovery_domain}
              onChange={(v) => setFormData({ ...formData, discovery_domain: v })}
            >
              <Input placeholder={t('ech_form.domain_placeholder')} />
            </TextField>
            <Button
              variant="primary"
              size="sm"
              onPress={handleFetch}
              isDisabled={isFetching}
            >
              {isFetching ? <Spinner color="current" size="sm" /> : <Search size={14} />}
              {isFetching ? t('ech_form.probing') : t('ech_form.probe_and_resolve')}
            </Button>
          </div>

          {fetchError && (
            <Alert className="mt-2" status="danger">
              <Alert.Indicator />
              <Alert.Content>{fetchError}</Alert.Content>
            </Alert>
          )}
          {fetchSuccess && (
            <Alert className="mt-2" status="success">
              <Alert.Indicator />
              <Alert.Content>{t('ech_form.probe_success')}</Alert.Content>
            </Alert>
          )}
        </div>

        <div className="grid grid-cols-1 gap-6 pt-1 md:grid-cols-2">
          <TextField
            aria-label={t('ech_form.config_name')}
            value={formData.name}
            onChange={(v) => setFormData({ ...formData, name: v })}
            isRequired
          >
            <Label>{t('ech_form.config_name')}</Label>
            <Input placeholder={t('ech_form.name_placeholder')} />
          </TextField>
          <TextField
            aria-label={t('ech_form.doh_source')}
            value={formData.doh_upstream}
            onChange={(v) => setFormData({ ...formData, doh_upstream: v })}
          >
            <Label>{t('ech_form.doh_source')}</Label>
            <Input />
          </TextField>
        </div>

        <div className="flex flex-col gap-2 pt-1">
          <p className="text-sm font-bold text-foreground">
            {t('ech_form.raw_content')}
            <span className="text-danger">*</span>
          </p>
          <TextField
            aria-label={t('ech_form.raw_content')}
            value={formData.config}
            onChange={(v) => setFormData({ ...formData, config: v })}
            isRequired
          >
            <TextArea rows={4} placeholder={t('ech_form.raw_placeholder')} className="text-[0.9rem] leading-normal" />
          </TextField>
        </div>

        <div className="flex items-center gap-3 pt-1">
          <Switch
            aria-label={t('ech_form.auto_sync')}
            isSelected={Boolean(formData.auto_update)}
            onChange={(isSelected) => setFormData({ ...formData, auto_update: isSelected })}
          >
            <Switch.Content>
              <Switch.Control>
                <Switch.Thumb />
              </Switch.Control>
            </Switch.Content>
          </Switch>
          <span className="text-sm">{t('ech_form.auto_sync')}</span>
          <p className="text-xs text-muted">
            {t('ech_form.auto_sync_hint')}
          </p>
        </div>

        <div className="flex justify-end gap-3 border-t border-separator pt-3">
          <Button
            variant="outline"
            size="sm"
            onPress={onCancel}
          >
            {t('common.cancel')}
          </Button>
          <Button
            type="submit"
            variant="primary"
            size="sm"
          >
            <Save size={14} />
            {t('common.save')}
          </Button>
        </div>
      </div>
    </form>
  );
};

export default ECHProfileForm;
