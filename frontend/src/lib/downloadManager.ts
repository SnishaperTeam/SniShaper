// 全局下载任务 store：右下角 DownloadDock 的数据源。模块级单例 + 订阅，
// 不引第三方状态库。所有带进度事件的下载管线都应通过 start() 进来，进度
// 由各平台已有的 update:download_progress 事件按 asset_name 归档到任务。
import { useEffect, useReducer } from 'react';

export interface DownloadTask {
  id: string; // 资产文件名，与进度事件的 asset_name 一致
  name: string;
  url: string; // 请求地址
  sourceKey: string; // 来源 i18n key（如 downloads.origin_update）
  received: number;
  total: number;
  speed: number; // bytes/s，来自事件；未知为 0
  status: 'active' | 'done' | 'cancelled' | 'failed';
  startedAt: number;
  hideAt?: number; // 结束态开始播隐藏动画的时间戳（动画结束即移除任务）
}

type Listener = () => void;

const tasks = new Map<string, DownloadTask>();
const listeners = new Set<Listener>();
const emit = () => listeners.forEach((l) => l());

const HIDE_DELAY_MS = 1600; // 完成/取消/失败后停留多久再播隐藏动画
const HIDE_ANIM_MS = 320;

export const downloadStore = {
  subscribe(l: Listener) {
    listeners.add(l);
    return () => listeners.delete(l);
  },
  snapshot(): DownloadTask[] {
    return [...tasks.values()];
  },
  start(init: { id: string; name: string; url: string; sourceKey: string }) {
    tasks.set(init.id, {
      ...init,
      received: 0,
      total: 0,
      speed: 0,
      status: 'active',
      startedAt: Date.now(),
    });
    emit();
  },
  /** 归档进度事件：asset_name 即任务 id；未知任务忽略（历史事件）。 */
  onProgress(name: string, received: number, total: number, speed: number) {
    const t = tasks.get(name);
    if (!t || t.status !== 'active') return;
    t.received = received;
    t.total = total;
    t.speed = speed;
    emit();
  },
  finish(id: string) {
    const t = tasks.get(id);
    if (!t || t.status !== 'active') return; // 已取消的任务不被覆盖
    t.status = 'done';
    t.speed = 0;
    scheduleHide(t);
    emit();
  },
  fail(id: string) {
    const t = tasks.get(id);
    if (!t || t.status !== 'active') return;
    t.status = 'failed';
    scheduleHide(t);
    emit();
  },
  /** 任务是否已被用户取消（管线拒绝被吞掉的依据）。 */
  cancelled(id: string): boolean {
    return tasks.get(id)?.status === 'cancelled';
  },
  /** 取消：立即置状态（管线拒绝被吞掉），并返回取消动作是否需要调用。 */
  cancel(id: string): boolean {
    const t = tasks.get(id);
    if (!t || t.status !== 'active') return false;
    t.status = 'cancelled';
    scheduleHide(t);
    emit();
    return true;
  },
  remove(id: string) {
    tasks.delete(id);
    emit();
  },
};

function scheduleHide(t: DownloadTask) {
  const id = t.id;
  setTimeout(() => {
    const cur = tasks.get(id);
    if (!cur || cur.status === 'active') return;
    cur.hideAt = Date.now();
    emit();
    setTimeout(() => {
      const gone = tasks.get(id);
      if (gone && gone.hideAt) downloadStore.remove(id);
    }, HIDE_ANIM_MS);
  }, HIDE_DELAY_MS);
}

/** 订阅 store 的 hook：任何变更触发重渲染。 */
export function useDownloads(): DownloadTask[] {
  const [, force] = useReducer((x: number) => x + 1, 0);
  useEffect(() => {
    const off = downloadStore.subscribe(() => force());
    return () => { off(); };
  }, []);
  return downloadStore.snapshot();
}
