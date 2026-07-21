import { useStore } from '../store'

/* Recharts 图表主题色 —— 根据明暗模式自适应 */
export function useChartTheme() {
  const darkMode = useStore(s => s.darkMode)

  return {
    isDark: darkMode,
    // 网格线
    gridStroke:  darkMode ? '#3e4654' : '#e9ecf1',
    gridDash:   darkMode ? '#2a303a' : '#f4f6f8',
    // 坐标轴文字
    axisTick:   darkMode ? '#8693a4' : '#6c788c',
    // 主色（brand）
    primary:    darkMode ? '#6e8fff' : '#3a45e8',
    primaryFill: darkMode ? 'rgba(110, 143, 255, 0.12)' : 'rgba(58, 69, 232, 0.08)',
    // Tooltip
    tooltipBg:     darkMode ? '#1e2330' : '#ffffff',
    tooltipBorder: darkMode ? '#3e4654' : '#e9ecf1',
    tooltipText:   darkMode ? '#e9ecf1' : '#2a303a',
    // 辅助色
    accent:  darkMode ? '#3fd282' : '#1ab565',
    warning: darkMode ? '#fbbf24' : '#f59e0b',
    danger:  darkMode ? '#f87171' : '#ef4444',
    info:    darkMode ? '#60a5fa' : '#3b82f6',
  }
}
