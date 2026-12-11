import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Spinner } from '@heroui/react';
import { ChevronDown, X } from '../../lib/icons';
import { useClickOutside } from '../../lib/useClickOutside';
import { useTranslation } from '../../i18n/I18nContext';

/**
 * Autocomplete 输入组件
 *
 * 交互基准:MUI (Material-UI) Autocomplete。
 * 核心行为(修复"输入框在用户未主动操作时自动退出输入模式"的问题):
 *
 * 1. 输入框保持聚焦与输入状态,下拉列表随输入实时过滤;
 * 2. 仅当用户点击组件外部区域时才退出输入模式:
 *    - 收起下拉列表(onClose('blur'))
 *    - 输入框取消聚焦(onBlur 回调,便于父组件同步状态)
 * 3. 点击输入框自身、下拉选项、清除/展开按钮等组件内部元素不会退出;
 * 4. 通过 onMouseDown 阻止默认焦点转移,保证点击内部元素时输入框不失焦
 *    (移动端合成 mousedown 同样会进入 React 合成事件,preventDefault 依然生效);
 * 5. 桌面鼠标(mousedown)与移动触摸(touchstart)行为一致,
 *    外部点击检测由 useClickOutside 统一处理。
 */

export interface AutocompleteOption {
  label: string;
  value: string;
  [key: string]: unknown;
}

/** 与 MUI Autocomplete 对齐的关闭原因 */
export type AutocompleteCloseReason =
  | 'blur' // 点击组件外部区域
  | 'escape' // 按 Escape 键
  | 'selectOption' // 选中某个选项
  | 'clear' // 点击清除按钮
  | 'toggleInput'; // 点击展开/收起箭头

export interface AutocompleteProps<
  T extends AutocompleteOption = AutocompleteOption,
> {
  options: T[];
  value: T | null;
  onChange: (option: T | null) => void;
  onInputChange?: (input: string) => void;
  onOpen?: () => void;
  onClose?: (reason: AutocompleteCloseReason) => void;
  onBlur?: () => void;
  getOptionLabel?: (option: T) => string;
  filterOptions?: (options: T[], input: string) => T[];
  placeholder?: string;
  label?: string;
  helperText?: string;
  disabled?: boolean;
  loading?: boolean;
  clearable?: boolean;
  size?: 'small' | 'medium';
  noOptionsText?: string;
  className?: string;
  style?: React.CSSProperties;
}

const defaultFilter = <T extends AutocompleteOption>(
  options: T[],
  input: string,
): T[] => {
  const keyword = input.trim().toLowerCase();
  if (!keyword) return options;
  return options.filter((option) =>
    option.label.toLowerCase().includes(keyword),
  );
};

const defaultGetLabel = (option: AutocompleteOption) => option.label;

function Autocomplete<T extends AutocompleteOption>(props: AutocompleteProps<T>) {
  const {
    options,
    value,
    onChange,
    onInputChange,
    onOpen,
    onClose,
    onBlur,
    getOptionLabel = defaultGetLabel,
    filterOptions = defaultFilter,
    placeholder,
    label,
    helperText,
    disabled = false,
    loading = false,
    clearable = true,
    size = 'small',
    noOptionsText,
    className,
    style,
  } = props;

  const { t } = useTranslation();
  const resolvedNoOptionsText = noOptionsText ?? t('common.no_matches');

  const rootRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  const [open, setOpen] = useState(false);
  const [inputValue, setInputValue] = useState(() =>
    value ? getOptionLabel(value) : '',
  );
  const [highlightedIndex, setHighlightedIndex] = useState(-1);

  // 用 ref 持有回调与状态镜像,避免事件处理器读取到过期闭包
  const openRef = useRef(open);
  openRef.current = open;
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;
  const onOpenRef = useRef(onOpen);
  onOpenRef.current = onOpen;
  const onBlurRef = useRef(onBlur);
  onBlurRef.current = onBlur;
  const onInputChangeRef = useRef(onInputChange);
  onInputChangeRef.current = onInputChange;

  const filtered = useMemo(
    () => filterOptions(options, inputValue),
    [options, inputValue, filterOptions],
  );

  const listboxId = React.useId();

  // 下拉关闭时把内部输入同步回选中值(对应 MUI 的受控回填行为)
  useEffect(() => {
    if (!open) {
      setInputValue(value ? getOptionLabel(value) : '');
    }
  }, [open, value, getOptionLabel]);

  const openPopup = () => {
    if (openRef.current || disabled) return;
    setOpen(true);
    onOpenRef.current?.();
  };

  // 统一的关闭入口:仅当下拉处于打开状态时执行,保证 onClose 不重复触发
  const close = (reason: AutocompleteCloseReason) => {
    if (!openRef.current) return;
    setOpen(false);
    setHighlightedIndex(-1);
    onCloseRef.current?.(reason);
  };

  // 阻止 mousedown 的默认行为(焦点转移),保证点击内部元素时输入框保持聚焦
  const preventBlur = (event: React.MouseEvent<HTMLElement>) => {
    event.preventDefault();
  };

  const select = (option: T) => {
    onChange(option);
    setInputValue(getOptionLabel(option));
    close('selectOption');
    // 选中后输入框保持聚焦(MUI 行为)
    inputRef.current?.focus();
  };

  const handleClear = () => {
    onChange(null);
    setInputValue('');
    onInputChangeRef.current?.('');
    setHighlightedIndex(-1);
    openPopup(); // 清空后保持输入模式,不触发 onClose
    inputRef.current?.focus();
  };

  const handleInputChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const text = event.target.value;
    setInputValue(text);
    onInputChangeRef.current?.(text);
    openPopup();
    setHighlightedIndex(-1);
  };

  const handleFocus = () => {
    openPopup();
  };

  const handleInputBlur = () => {
    onBlurRef.current?.();
  };

  const handleKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (disabled) return;
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        if (!openRef.current) openPopup();
        setHighlightedIndex((prev) =>
          filtered.length === 0 ? -1 : (prev + 1) % filtered.length,
        );
        break;
      case 'ArrowUp':
        event.preventDefault();
        if (!openRef.current) openPopup();
        setHighlightedIndex((prev) =>
          filtered.length === 0
            ? -1
            : (prev - 1 + filtered.length) % filtered.length,
        );
        break;
      case 'Enter':
        if (openRef.current && highlightedIndex >= 0 && filtered[highlightedIndex]) {
          event.preventDefault();
          select(filtered[highlightedIndex]);
        }
        break;
      case 'Escape':
        if (openRef.current) {
          event.preventDefault();
          close('escape'); // Escape 只收起下拉,输入框保持聚焦
        }
        break;
    }
  };

  const handleToggle = () => {
    if (openRef.current) {
      close('toggleInput');
    } else {
      openPopup();
    }
    inputRef.current?.focus();
  };

  // 核心:点击外部检测。
  // 仅当点击落在 rootRef 之内区域之外时:收起下拉 + 取消聚焦 + 触发回调。
  // 捕获阶段原生事件保证:外部元素即使 stopPropagation,也不影响本次判断;
  // blur 尚未发生,此时关闭不会与 React 合成事件的时序互相干扰。
  useClickOutside(
    [rootRef],
    () => {
      if (openRef.current) close('blur');
      if (document.activeElement === inputRef.current) {
        inputRef.current?.blur();
      }
    },
    !disabled,
  );

  const inputPadding = size === 'small' ? 'py-1.5' : 'py-2';

  return (
    <div
      ref={rootRef}
      className={`relative w-full ${className ?? ''}`}
      style={style}
    >
      {label && (
        <label className="mb-1 block text-xs font-medium text-muted">{label}</label>
      )}
      <div className="relative flex items-center">
        <input
          ref={inputRef}
          role="combobox"
          aria-expanded={open}
          aria-haspopup="listbox"
          aria-controls={open ? listboxId : undefined}
          aria-autocomplete="list"
          aria-label={label}
          disabled={disabled}
          className={`w-full rounded-lg border border-separator bg-surface px-3 ${inputPadding} pr-16 text-sm text-foreground outline-none transition-colors placeholder:text-muted focus:border-accent disabled:opacity-50`}
          placeholder={placeholder}
          value={inputValue}
          onChange={handleInputChange}
          onFocus={handleFocus}
          onBlur={handleInputBlur}
          onKeyDown={handleKeyDown}
        />
        <div className="absolute right-2 flex items-center gap-1">
          {loading && <Spinner color="current" size="sm" />}
          {clearable && value && (
            <button
              type="button"
              tabIndex={-1}
              aria-label={t('common.clear')}
              onMouseDown={preventBlur}
              onClick={handleClear}
              className="flex rounded p-1 text-muted hover:text-foreground"
            >
              <X size={14} />
            </button>
          )}
          <button
            type="button"
            tabIndex={-1}
            aria-label={t('common.expand_options')}
            onMouseDown={preventBlur}
            onClick={handleToggle}
            className={`flex rounded p-1 text-muted transition-transform duration-200 hover:text-foreground ${open ? 'rotate-180' : ''}`}
          >
            <ChevronDown size={16} />
          </button>
        </div>
      </div>
      {/* shortcut: 下拉为绝对定位(非 portal),放在有 overflow:hidden 的祖先内可能被裁剪;消费者出现裁剪时再改为 createPortal+fixed 定位 */}
      {open && (
        <div
          id={listboxId}
          role="listbox"
          className="absolute left-0 right-0 z-40 mt-1 max-h-[280px] overflow-y-auto rounded-xl border border-separator bg-surface shadow-lg"
        >
          {loading ? (
            <div className="flex justify-center p-4">
              <Spinner size="sm" />
            </div>
          ) : filtered.length === 0 ? (
            <p className="block p-3 text-xs text-muted">
              {resolvedNoOptionsText}
            </p>
          ) : (
            filtered.map((option, index) => {
              const selected = value?.value === option.value;
              const highlighted = index === highlightedIndex;
              return (
                <div
                  key={option.value}
                  role="option"
                  aria-selected={selected}
                  onMouseDown={preventBlur}
                  onClick={() => select(option)}
                  className={`cursor-pointer px-3 py-2 text-sm transition-colors ${
                    highlighted ? 'bg-accent/10 text-foreground' : 'text-foreground'
                  } ${!highlighted ? 'hover:bg-accent/5' : ''} ${
                    selected ? 'font-bold text-accent' : ''
                  }`}
                >
                  {getOptionLabel(option)}
                </div>
              );
            })
          )}
        </div>
      )}
      {helperText && (
        <p className="mt-1 text-xs text-muted">{helperText}</p>
      )}
    </div>
  );
}

export default Autocomplete;
