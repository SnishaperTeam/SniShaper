import React, { useState } from 'react';
import { Button } from '@heroui/react';
import { useTranslation } from '../i18n/I18nContext';
import Subscription from './Subscription';
import Profiles from './Profiles';

// 订阅 + 配置文件合并页：顶部分段控件在两个原有页面之间切换。
// 两个页面常驻挂载、仅用 display 隐藏非活动页，切换时不丢失
// 节点测试结果 / 搜索词 / 对话框状态等本地状态。
const SubscriptionProfiles: React.FC = () => {
  const { t } = useTranslation();
  const [tab, setTab] = useState(0);

  return (
    <div className="flex min-h-0 w-full grow flex-col overflow-hidden">
      <div
        className="flex shrink-0 border-b border-separator"
        role="tablist"
        aria-label={t('sidebar.subscriptions')}
      >
        <span role="tab" aria-selected={tab === 0} className="flex grow">
          <Button
            onPress={() => setTab(0)}
            variant="ghost"
            className={`w-full rounded-none text-sm font-bold ${
              tab === 0 ? 'text-accent' : 'text-muted hover:bg-surface-hover'
            }`}
          >
            {t('sidebar.subscriptions')}
          </Button>
        </span>
        <span role="tab" aria-selected={tab === 1} className="flex grow">
          <Button
            onPress={() => setTab(1)}
            variant="ghost"
            className={`w-full rounded-none text-sm font-bold ${
              tab === 1 ? 'text-accent' : 'text-muted hover:bg-surface-hover'
            }`}
          >
            {t('sidebar.profiles')}
          </Button>
        </span>
      </div>
      <div className="flex min-h-0 grow" style={{ display: tab === 0 ? 'flex' : 'none' }}>
        <Subscription />
      </div>
      <div className="flex min-h-0 grow" style={{ display: tab === 1 ? 'flex' : 'none' }}>
        <Profiles />
      </div>
    </div>
  );
};

export default SubscriptionProfiles;
