/**
 * 颜色工具：透明度混合（alpha 的本地实现）。
 * 支持 #rgb / #rrggbb 输入，输出 rgba() 字符串。
 */
const hexToRgb = (hex: string): [number, number, number] => {
  let h = hex.replace('#', '').trim();
  if (h.length === 3) {
    h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
  }
  const n = parseInt(h, 16);
  if (!Number.isFinite(n) || h.length !== 6) {
    // 无法解析时返回黑色，避免 NaN 串入样式
    return [0, 0, 0];
  }
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
};

export const alpha = (hex: string, ratio: number): string => {
  const [r, g, b] = hexToRgb(hex);
  const a = Math.min(1, Math.max(0, ratio));
  return `rgba(${r}, ${g}, ${b}, ${a})`;
};

export { hexToRgb };
