import React, { useState, useEffect, useRef } from 'react';
import { Box, IconButton, LinearProgress, Tooltip, Typography } from '@mui/material';
import { alpha } from '@mui/material/styles';
import { keyframes } from '@emotion/react';
import { useTranslation } from '../i18n/I18nContext';
import { useDownloads, downloadStore, DownloadTask } from '../lib/downloadManager';
import { CancelUpdateDownload, EventsOn } from '../api/bindings';
import { formatSpeed } from '../lib/utils';
import { CheckCircle, X, Cancel, AlertCircle, Download as DownloadIcon, ChevronDown } from '../lib/icons';

const slideIn = keyframes`from { opacity: 0; transform: translateY(12px) scale(0.92); } to { opacity: 1; transform: translateY(0) scale(1); }`;
const slideOut = keyframes`from { opacity: 1; transform: translateY(0); } to { opacity: 0; transform: translateY(12px); }`;

const fmtEta = (seconds: number): string => {
  if (!Number.isFinite(seconds) || seconds < 0) return '--:--';
  const m = Math.floor(seconds / 60);
  const s = Math.floor(seconds % 60);
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
};

const TaskCard: React.FC<{ task: DownloadTask }> = ({ task }) => {
  const { t } = useTranslation();
  const percent = task.total > 0 ? Math.min(100, (task.received / task.total) * 100) : 0;
  const eta = task.speed > 0 && task.total > task.received ? (task.total - task.received) / task.speed : NaN;
  const hiding = Boolean(task.hideAt);
  return (
    <Box
      sx={{
        px: 1.5, py: 1.25, borderRadius: 1.5, bgcolor: 'background.paper', border: 1, borderColor: 'divider',
        display: 'flex', flexDirection: 'column', gap: 0.75, minWidth: 264,
        animation: `${hiding ? slideOut : slideIn} 0.3s ease`,
      }}
    >
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
        <Box sx={{
          width: 26, height: 26, borderRadius: 1, display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0,
          bgcolor: task.status === 'active' ? 'action.selected' : 'transparent',
          color: task.status === 'done' ? 'success.main' : task.status === 'failed' ? 'error.main' : task.status === 'cancelled' ? 'text.disabled' : 'primary.main',
        }}>
          {task.status === 'done' ? <CheckCircle size={16} />
            : task.status === 'failed' ? <AlertCircle size={16} />
              : task.status === 'cancelled' ? <Cancel size={16} />
                : <DownloadIcon size={16} />}
        </Box>
        <Typography variant="caption" sx={{ fontWeight: 600, flex: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
          {task.name}
        </Typography>
        {task.status === 'active' && (
          <Tooltip title={t('downloads.cancel')}>
            <IconButton size="small" aria-label={t('downloads.cancel')} onClick={() => {
              if (downloadStore.cancel(task.id)) CancelUpdateDownload(task.id).catch(() => { /* already gone */ });
            }} sx={{ color: 'text.secondary' }}>
              <X size={15} />
            </IconButton>
          </Tooltip>
        )}
      </Box>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
        <Box sx={{ flex: 1 }}>
          <LinearProgress
            variant={task.total > 0 ? 'determinate' : 'indeterminate'}
            value={percent}
            color={task.status === 'done' ? 'success' : task.status === 'failed' ? 'error' : 'primary'}
            sx={{ height: 5, borderRadius: 3 }}
          />
        </Box>
        <Typography variant="caption" color="text.secondary" sx={{ fontVariantNumeric: 'tabular-nums', minWidth: 38, textAlign: 'right' }}>
          {task.total > 0 ? `${Math.round(percent)}%` : '--'}
        </Typography>
      </Box>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
        <Typography variant="caption" color="text.secondary">
          {t(task.sourceKey)}
        </Typography>
        <Typography variant="caption" color="text.secondary" sx={{ fontVariantNumeric: 'tabular-nums' }}>
          {task.status === 'active' && task.speed > 0 ? formatSpeed(task.speed) : ''}
        </Typography>
        {task.status === 'active' && task.speed > 0 && task.total > task.received && (
          <Typography variant="caption" color="text.secondary" sx={{ fontVariantNumeric: 'tabular-nums' }}>
            {t('downloads.remaining', { time: fmtEta(eta) })}
          </Typography>
        )}
        {task.status !== 'active' && (
          <Typography variant="caption" color={task.status === 'done' ? 'success.main' : task.status === 'failed' ? 'error.main' : 'text.disabled'}>
            {t(`downloads.${task.status}`)}
          </Typography>
        )}
      </Box>
      <Tooltip title={task.url}>
        <Typography variant="caption" color="text.disabled" sx={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: 264 }}>
          {task.url}
        </Typography>
      </Tooltip>
    </Box>
  );
};

/** 右下角下载管理器：仅存在任务时显示，点击展开任务卡片（速度/进度/
 * 剩余时间/请求地址/来源，可取消），任务全部结束后动画收起。 */
const DownloadDock: React.FC = () => {
  const { t } = useTranslation();
  const tasks = useDownloads();
  const [expanded, setExpanded] = useState(false);
  const [dockVisible, setDockVisible] = useState(false);
  const [dockLeaving, setDockLeaving] = useState(false);
  const hideTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  // 进度事件归档：asset_name 即任务 id。
  useEffect(() => EventsOn('update:download_progress', (data: any) => {
    if (data && data.asset_name) {
      downloadStore.onProgress(String(data.asset_name), Number(data.received) || 0, Number(data.total) || 0, Number(data.speed) || 0);
    }
  }), []);

  const activeCount = tasks.filter((x) => x.status === 'active').length;

  // 没有任务时：先播离场动画再彻底隐藏；来任务时立即显示。
  useEffect(() => {
    if (tasks.length > 0) {
      if (hideTimer.current) { clearTimeout(hideTimer.current); hideTimer.current = null; }
      setDockLeaving(false);
      setDockVisible(true);
      return;
    }
    if (!dockVisible) return;
    setDockLeaving(true);
    hideTimer.current = setTimeout(() => {
      setDockVisible(false);
      setDockLeaving(false);
      setExpanded(false);
    }, 300);
    return () => { if (hideTimer.current) { clearTimeout(hideTimer.current); hideTimer.current = null; } };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tasks.length]);

  if (!dockVisible) return null;
  return (
    <Box sx={{ position: 'fixed', right: 20, bottom: 20, zIndex: (theme) => theme.zIndex.appBar + 10, display: 'flex', flexDirection: 'column', alignItems: 'flex-end', gap: 1 }}>
      {expanded && (
        <Box sx={{
          display: 'flex', flexDirection: 'column', gap: 1, maxHeight: '52vh', overflowY: 'auto', p: 1,
          borderRadius: 2, bgcolor: (theme) => alpha(theme.palette.background.default, 0.92), backdropFilter: 'blur(12px)',
          border: 1, borderColor: 'divider', boxShadow: (theme) => theme.shadows[8],
          animation: `${slideIn} 0.25s ease`,
        }}>
          <Typography variant="caption" sx={{ fontWeight: 700, px: 0.5, color: 'text.secondary' }}>
            {t('downloads.title')}
          </Typography>
          {tasks.map((task) => <TaskCard key={task.id} task={task} />)}
        </Box>
      )}
      <IconButton
        aria-label={t('downloads.title')}
        onClick={() => setExpanded((v) => !v)}
        sx={{
          width: 44, height: 44, borderRadius: '50%', boxShadow: (theme) => theme.shadows[6],
          bgcolor: 'primary.main', color: 'primary.contrastText', position: 'relative',
          '&:hover': { bgcolor: 'primary.dark' },
          animation: `${dockLeaving ? slideOut : slideIn} 0.3s ease`,
        }}
      >
        <Badge count={activeCount} />
        <ChevronDown size={20} sx={{ transform: expanded ? 'rotate(180deg)' : 'none', transition: 'transform 0.2s' }} />
      </IconButton>
    </Box>
  );
};

/** FAB 角标：活动任务数。 */
const Badge: React.FC<{ count: number }> = ({ count }) => {
  if (count <= 0) return null;
  return (
    <Box sx={{
      position: 'absolute', top: -2, right: -2, minWidth: 18, height: 18, px: 0.5, borderRadius: 5,
      bgcolor: 'error.main', color: 'error.contrastText', fontSize: 11, fontWeight: 700,
      display: 'flex', alignItems: 'center', justifyContent: 'center', fontVariantNumeric: 'tabular-nums',
    }}>
      {count}
    </Box>
  );
};

export default DownloadDock;
