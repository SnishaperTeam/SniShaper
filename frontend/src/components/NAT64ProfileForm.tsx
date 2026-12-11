import React, { useState, useEffect } from 'react';
import { Activity, Save } from '../lib/icons';
import { AddNAT64Profile, UpdateNAT64Profile } from '../api/bindings';
import { useTranslation } from '../i18n/I18nContext';
import {
  Button, Input, TextField, Label,
} from '@heroui/react';

interface NAT64ProfileFormProps {
  initialData?: any;
  onSuccess: () => void;
  onCancel: () => void;
}

const NAT64ProfileForm: React.FC<NAT64ProfileFormProps> = ({ initialData, onSuccess, onCancel }) => {
  const { t } = useTranslation();
  const [formData, setFormData] = useState<any>({
    id: '',
    name: '',
    prefix: ''
  });
  const [isSubmitting, setIsSubmitting] = useState(false);

  useEffect(() => {
    if (initialData) {
      setFormData({
        id: initialData.id || '',
        name: initialData.name || '',
        prefix: initialData.prefix || ''
      });
    }
  }, [initialData]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!formData.name.trim() || !formData.prefix.trim()) return;

    setIsSubmitting(true);
    try {
      if (formData.id) {
        await UpdateNAT64Profile(formData);
      } else {
        await AddNAT64Profile(formData);
      }
      onSuccess();
    } catch (err) {
      console.error(err);
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <form onSubmit={handleSubmit}>
      <div className="flex flex-col items-stretch gap-6 text-foreground">
        <div className="rounded-2xl border border-accent/20 bg-accent/5 p-3">
          <div className="flex items-center gap-3">
            <Activity size={24} className="text-accent" />
            <div className="flex flex-col gap-0.5">
              <p className="text-sm font-bold uppercase tracking-[0.05em] text-accent">
                {formData.id ? t('proxies.edit_nat64') : t('proxies.add_nat64')}
              </p>
              <p className="text-xs font-medium text-accent opacity-70">
                {t('proxies.nat64_form_subtitle')}
              </p>
            </div>
          </div>
        </div>

        <div className="flex flex-col items-stretch gap-4">
          <TextField
            aria-label={t('proxies.nat64_form_name')}
            value={formData.name}
            onChange={(v) => setFormData({ ...formData, name: v })}
            isRequired
          >
            <Label>{t('proxies.nat64_form_name')}</Label>
            <Input placeholder={t('proxies.nat64_placeholder_name')} />
          </TextField>

          <TextField
            aria-label={t('proxies.nat64_form_prefix')}
            value={formData.prefix}
            onChange={(v) => setFormData({ ...formData, prefix: v })}
            isRequired
          >
            <Label>{t('proxies.nat64_form_prefix')}</Label>
            <Input placeholder={t('proxies.nat64_placeholder_prefix')} />
          </TextField>
        </div>

        <div className="flex justify-end gap-3 border-t border-separator pt-4">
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
            isDisabled={isSubmitting}
          >
            <Save size={14} />
            {isSubmitting ? t('common.saving') : t('common.save')}
          </Button>
        </div>
      </div>
    </form>
  );
};

export default NAT64ProfileForm;
