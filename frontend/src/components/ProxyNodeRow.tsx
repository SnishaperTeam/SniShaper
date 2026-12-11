import React from 'react';
import { ProgressCircle } from '@heroui/react';
import { CheckCircle } from '../lib/icons';
import { useTranslation } from '../i18n/I18nContext';
import { latencyColor } from '../lib/utils';

export interface ProxyNode {
  name: string;
  type: string;
  server: string;
  port: number;
  server_name?: string;
  udp: boolean;
  supported?: boolean;
  udp_supported?: boolean;
}

export interface ProxyGroup {
  name: string;
  type: string;
  members: string[];
  selected?: string;
}

export type TestStatus = 'success' | 'timeout' | 'error';

// One node's latest probe outcome. Results live in a per-node map on the page
// so testing one node never clears another node's result.
export interface NodeTestResult {
  latency: number | null;
  status: TestStatus;
  timestamp: number;
  error?: string;
}

interface Props {
  node: ProxyNode;
  selected: boolean;
  result?: NodeTestResult;
  testing: boolean;
  onSelect: () => void;
  onTest: () => void;
}

const TypeBox: React.FC<{ children: React.ReactNode }> = ({ children }) => (
  <span className="mx-0.5 inline-block select-none rounded border border-muted/40 px-0.5 text-[10px] uppercase leading-relaxed text-muted/80">
    {children}
  </span>
);

// ProxyNodeRow mirrors the Clash Verge proxy item: fixed 40px rows, a 3px
// left accent for the active node, type capsules and a delay/check affordance
// that swaps on hover (group-hover/row drives the swap).
const ProxyNodeRow: React.FC<Props> = ({ node, selected, result, testing, onSelect, onTest }) => {
  const { t } = useTranslation();
  const hasResult = result?.status === 'success' && typeof result.latency === 'number' && result.latency !== null;
  const statusText =
    result?.status === 'timeout'
      ? t('common.timeout')
      : result?.status === 'error'
        ? t('common.failed')
        : '';
  // Nodes whose protocol cannot be dialled stay visible but inert, so the user
  // can see what the provider offers without being able to pick a dead node.
  const usable = node.supported !== false;

  const stopAndTest = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    onTest();
  };

  return (
    <li className="mb-1">
      <div
        role="button"
        tabIndex={usable ? 0 : -1}
        aria-disabled={!usable}
        onClick={usable ? onSelect : undefined}
        onKeyDown={
          usable
            ? (e: React.KeyboardEvent) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  onSelect();
                }
              }
            : undefined
        }
        className={[
          'group/row flex h-10 items-center rounded-lg border bg-surface',
          selected
            ? 'ml-[-3px] w-[calc(100%+3px)] border-l-[3px] border-l-accent bg-accent/15 dark:bg-accent/35'
            : 'border-separator hover:bg-surface-hover',
          usable ? '' : 'pointer-events-none opacity-50',
        ].join(' ')}
      >
        <div className="flex min-w-0 grow flex-wrap items-center gap-0.5">
          <span
            title={result?.error || undefined}
            className="max-w-full overflow-hidden text-ellipsis whitespace-nowrap text-sm text-foreground"
          >
            {node.name}
          </span>
          <TypeBox>{node.type}</TypeBox>
          {/* Only advertise UDP when the relay is actually implemented for it,
              not merely because the subscription claims udp: true. */}
          {node.udp_supported && <TypeBox>UDP</TypeBox>}
          {!usable && <TypeBox>{t('subscriptions.unsupported')}</TypeBox>}
        </div>

        <div className="ml-2 flex shrink-0 items-center justify-end">
          {!usable ? null : (
          <>
          <span
            onClick={stopAndTest}
            className={[
              'cursor-pointer rounded-md px-1.5 py-0.5 text-xs font-bold text-accent hover:bg-accent/15',
              testing ? 'hidden' : hasResult ? 'hidden group-hover/row:block' : '',
            ].join(' ')}
          >
            {t('subscriptions.check')}
          </span>

          {testing && (
            <span className="flex items-center gap-1 px-1.5 py-0.5 text-xs font-bold text-muted group-hover/row:hidden">
              <ProgressCircle isIndeterminate aria-label={t('subscriptions.testing')} className="size-[11px]" />
              {t('subscriptions.testing')}
            </span>
          )}

          {!testing && hasResult && (
            <span
              onClick={stopAndTest}
              className="cursor-pointer rounded-md px-1.5 py-0.5 text-xs font-bold group-hover/row:hidden"
              style={{ color: latencyColor(result?.latency ?? null) }}
            >
              {result?.latency} ms
            </span>
          )}

          {!testing && !hasResult && statusText && (
            <span
              onClick={stopAndTest}
              className="cursor-pointer rounded-md bg-danger/10 px-1.5 py-0.5 text-xs font-bold text-danger hover:bg-danger/20 group-hover/row:hidden"
            >
              {statusText}
            </span>
          )}

          {selected && !hasResult && !testing && !statusText && (
            <CheckCircle size={16} aria-hidden style={{ color: 'var(--accent)' }} />
          )}
          </>
          )}
        </div>
      </div>
    </li>
  );
};

export default ProxyNodeRow;
