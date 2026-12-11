import React, { useState } from 'react';
import { Box, Tabs, Tab } from '@mui/material';
import { useTranslation } from '../i18n/I18nContext';
import Subscription from './Subscription';
import Profiles from './Profiles';

// 订阅 + 配置文件合并页：顶部 Tab 在两个原有页面之间切换。
// 两个页面常驻挂载、仅用 display 隐藏非活动页，切换 Tab 不丢失
// 节点测试结果 / 搜索词 / 对话框状态等本地状态。
const SubscriptionProfiles: React.FC = () => {
  const { t } = useTranslation();
  const [tab, setTab] = useState(0);

  return (
    <Box sx={{ flexGrow: 1, minHeight: 0, width: '100%', display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
      <Tabs
        value={tab}
        onChange={(_: React.SyntheticEvent, value: number) => setTab(value)}
        variant="fullWidth"
        aria-label={t('sidebar.subscriptions')}
        sx={{ flexShrink: 0, borderBottom: 1, borderColor: 'divider' }}
      >
        <Tab label={t('sidebar.subscriptions')} />
        <Tab label={t('sidebar.profiles')} />
      </Tabs>
      <Box sx={{ flexGrow: 1, minHeight: 0, display: tab === 0 ? 'flex' : 'none' }}>
        <Subscription />
      </Box>
      <Box sx={{ flexGrow: 1, minHeight: 0, display: tab === 1 ? 'flex' : 'none' }}>
        <Profiles />
      </Box>
    </Box>
  );
};

export default SubscriptionProfiles;
