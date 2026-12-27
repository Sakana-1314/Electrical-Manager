import type { GlobalThemeOverrides } from 'naive-ui'

/**
 * Naive UI 全局主题覆盖（明 / 暗两套）。
 *
 * 维护约定：
 * - 两套覆盖是同一个结构的两个调色板（`createThemeOverrides(palette)`），改动一处即明暗同步生效，
 *   不允许只在浅色里加属性——否则切到深色时该处会掉回 Naive UI 内置值。
 * - 调色板按 Apple HIG 的语义色体系组织（label / separator / systemBackground / 系统强调色），
 *   与 styles.css 的 `--color-*` 一一对应；同一语义色在深色档是提亮或压暗后的版本，不是新语义。
 * - 主色拆成 `primarySolid`（承载白色文字的实底）与 `primaryText`（浅底上的文字 / 图标）：
 *   深色档里同一个蓝无法同时满足两者的 4.5:1，混用会掉到 3.5:1 左右。
 * - 界面外观档位（自动 / 浅色 / 深色）由 `stores/theme.ts` 决定，这里只按传入档位返回覆盖值。
 */
export interface ThemePalette {
  /** 实底主色：按钮、勾选块、选中项等承载白色文字的表面（白字 ≥ 4.5:1）。 */
  primarySolid: string
  primarySolidHover: string
  primarySolidPressed: string
  /** 主色文字 / 图标：浅色底上作为链接、激活态、焦点描边的强调色（≥ 4.5:1）。 */
  primaryText: string
  primaryTextHover: string
  /** 主色弱底与描边（选中行、激活菜单项、次级强调块）。 */
  primarySoft: string
  primarySoftHover: string
  primaryBorder: string
  /**
   * 表单控件（输入 / 下拉 / 日期 / 数字输入）的统一填充：落到 common.inputColor，
   * 与 styles.css 的 `--color-field-surface` 同值（theme.spec.ts 校验两者一致）。
   */
  fieldSurface: string
  fieldSurfaceDisabled: string
  /** 语义色：文字 / 图标用；`*Fill` 是承载白色文字的实底色。 */
  successColor: string
  successColorHover: string
  successColorPressed: string
  warningColor: string
  warningColorHover: string
  warningColorPressed: string
  errorColor: string
  errorColorHover: string
  errorColorPressed: string
  textColorBase: string
  textColor1: string
  textColor2: string
  textColor3: string
  placeholderColor: string
  dividerColor: string
  borderColor: string
  bodyColor: string
  cardColor: string
  cardBorderColor: string
  tableHeaderColor: string
  tableHeaderTextColor: string
  hoverColor: string
  tableColorHover: string
  boxShadow1: string
  boxShadow2: string
  menuItemColorHover: string
  menuItemColorActive: string
  menuItemColorActiveHover: string
  menuTextColorActive: string
  /** 菜单（下拉 / 右键）材质：半透明底、描边、悬停底、选中实底与分隔线。 */
  menuSurface: string
  menuBorder: string
  menuHover: string
  menuSelected: string
  menuSelectedHover: string
  menuSelectedText: string
  menuSeparator: string
  menuShadow: string
}

const light: ThemePalette = {
  primarySolid: '#0062ce',
  primarySolidHover: '#0055b4',
  primarySolidPressed: '#004a9e',
  primaryText: '#0062ce',
  primaryTextHover: '#0071ec',
  primarySoft: '#e8f1fe',
  primarySoftHover: '#dbeafe',
  primaryBorder: '#b9d6fb',
  fieldSurface: 'rgba(255, 255, 255, 0.92)',
  fieldSurfaceDisabled: 'rgba(242, 242, 247, 0.92)',
  successColor: '#1d7c34',
  successColorHover: '#196a2c',
  successColorPressed: '#155724',
  warningColor: '#b25000',
  warningColorHover: '#984400',
  warningColorPressed: '#7d3800',
  errorColor: '#d70015',
  errorColorHover: '#b80012',
  errorColorPressed: '#99000f',
  textColorBase: '#1c1c1e',
  textColor1: '#1c1c1e',
  textColor2: '#3c3c43',
  textColor3: '#6e6e73',
  placeholderColor: '#6e6e73',
  dividerColor: '#e5e5ea',
  borderColor: '#d1d1d6',
  bodyColor: '#f2f2f7',
  cardColor: '#ffffff',
  cardBorderColor: '#e5e5ea',
  tableHeaderColor: '#f4f4f7',
  tableHeaderTextColor: '#3c3c43',
  hoverColor: '#f2f2f7',
  tableColorHover: '#f5f5f8',
  boxShadow1: '0 1px 2px rgba(0, 0, 0, 0.04), 0 8px 24px rgba(0, 0, 0, 0.06)',
  boxShadow2: '0 2px 4px rgba(0, 0, 0, 0.06), 0 12px 30px rgba(0, 0, 0, 0.10)',
  menuItemColorHover: '#f0f0f3',
  menuItemColorActive: '#e8f1fe',
  menuItemColorActiveHover: '#dbeafe',
  menuTextColorActive: '#0062ce',
  menuSurface: 'rgba(255, 255, 255, 0.84)',
  menuBorder: 'rgba(0, 0, 0, 0.10)',
  menuHover: 'rgba(0, 0, 0, 0.06)',
  menuSelected: 'rgba(0, 113, 236, 0.10)',
  menuSelectedHover: 'rgba(0, 113, 236, 0.16)',
  menuSelectedText: '#0062ce',
  menuSeparator: 'rgba(60, 60, 67, 0.15)',
  menuShadow: '0 1px 2px rgba(0, 0, 0, 0.10), 0 12px 28px rgba(0, 0, 0, 0.16)',
}

const dark: ThemePalette = {
  primarySolid: '#0b6fd8',
  primarySolidHover: '#0a63c0',
  primarySolidPressed: '#0957a8',
  primaryText: '#409cff',
  primaryTextHover: '#64b0ff',
  primarySoft: '#0f2a44',
  primarySoftHover: '#143354',
  primaryBorder: '#1e4d7f',
  fieldSurface: 'rgba(255, 255, 255, 0.08)',
  fieldSurfaceDisabled: 'rgba(255, 255, 255, 0.04)',
  successColor: '#30d158',
  successColorHover: '#4adc6d',
  successColorPressed: '#25b84a',
  warningColor: '#ff9f0a',
  warningColorHover: '#ffb340',
  warningColorPressed: '#e08b00',
  errorColor: '#ff6961',
  errorColorHover: '#ff817a',
  errorColorPressed: '#e5524a',
  textColorBase: '#ffffff',
  textColor1: '#ffffff',
  textColor2: '#c7c7cc',
  textColor3: '#a1a1a8',
  placeholderColor: '#8e8e93',
  dividerColor: '#2c2c2e',
  borderColor: '#3a3a3c',
  bodyColor: '#000000',
  cardColor: '#1c1c1e',
  cardBorderColor: '#2c2c2e',
  tableHeaderColor: '#242426',
  tableHeaderTextColor: '#d1d1d6',
  hoverColor: '#2a2a2d',
  tableColorHover: '#2a2a2d',
  boxShadow1: '0 1px 2px rgba(0, 0, 0, 0.45), 0 8px 24px rgba(0, 0, 0, 0.45)',
  boxShadow2: '0 2px 4px rgba(0, 0, 0, 0.50), 0 12px 30px rgba(0, 0, 0, 0.55)',
  menuItemColorHover: '#2a2a2d',
  menuItemColorActive: '#0f2a44',
  menuItemColorActiveHover: '#143354',
  menuTextColorActive: '#409cff',
  menuSurface: 'rgba(44, 44, 46, 0.82)',
  menuBorder: 'rgba(255, 255, 255, 0.12)',
  menuHover: 'rgba(255, 255, 255, 0.09)',
  menuSelected: 'rgba(64, 156, 255, 0.24)',
  menuSelectedHover: 'rgba(64, 156, 255, 0.32)',
  menuSelectedText: '#ffffff',
  menuSeparator: 'rgba(84, 84, 88, 0.55)',
  menuShadow: '0 1px 2px rgba(0, 0, 0, 0.55), 0 14px 34px rgba(0, 0, 0, 0.65)',
}

/** 解析后的外观档位（与 stores/theme.ts 的解析结果一致：auto 已展开为系统实际外观）。 */
export type ResolvedThemeMode = 'light' | 'dark'

function createThemeOverrides(palette: ThemePalette): GlobalThemeOverrides {
  return {
    common: {
      primaryColor: palette.primarySolid,
      primaryColorHover: palette.primarySolidHover,
      primaryColorPressed: palette.primarySolidPressed,
      primaryColorSuppl: palette.primarySolid,
      // 信息态在本项目里只出现在 tag / alert（没有实底 info 按钮），所以取强调色：
      // 浅色底上的 11–13px 文字需要 ≥ 4.5:1，实底色做不到。
      infoColor: palette.primaryText,
      infoColorHover: palette.primaryTextHover,
      infoColorPressed: palette.primaryText,
      infoColorSuppl: palette.primaryText,
      successColor: palette.successColor,
      successColorHover: palette.successColorHover,
      successColorPressed: palette.successColorPressed,
      successColorSuppl: palette.successColor,
      warningColor: palette.warningColor,
      warningColorHover: palette.warningColorHover,
      warningColorPressed: palette.warningColorPressed,
      warningColorSuppl: palette.warningColor,
      errorColor: palette.errorColor,
      errorColorHover: palette.errorColorHover,
      errorColorPressed: palette.errorColorPressed,
      errorColorSuppl: palette.errorColor,
      textColorBase: palette.textColorBase,
      textColor1: palette.textColor1,
      textColor2: palette.textColor2,
      textColor3: palette.textColor3,
      placeholderColor: palette.placeholderColor,
      dividerColor: palette.dividerColor,
      borderColor: palette.borderColor,
      bodyColor: palette.bodyColor,
      cardColor: palette.cardColor,
      popoverColor: palette.menuSurface,
      // 输入框、下拉、日期、数字输入共用这一个填充：控件之间只要有一种沿用 Naive 内置值，
      // 同一个筛选区里就会出现两种底色（浅色档内置值是透明、深色档是白色 10%）。
      inputColor: palette.fieldSurface,
      inputColorDisabled: palette.fieldSurfaceDisabled,
      tableHeaderColor: palette.tableHeaderColor,
      hoverColor: palette.hoverColor,
      tableColorHover: palette.tableColorHover,
      borderRadius: '10px',
      borderRadiusSmall: '8px',
      boxShadow1: palette.boxShadow1,
      boxShadow2: palette.boxShadow2,
      // 控件与表单文字小一档（Naive 默认 14px → 13px）：输入框 / 下拉 / 日期 / 数字输入的
      // 文字与占位文字、按钮、分页都跟这一档走；数据展示类（表格、描述列表）在各组件覆盖里
      // 显式写回 14px，见下方 DataTable / Descriptions。标签自身按小一档映射渲染，无需覆盖。
      fontSizeMedium: '13px',
    },
    Card: {
      borderRadius: '14px',
      borderColor: palette.cardBorderColor,
      paddingMedium: '20px 22px',
      titleTextColor: palette.textColorBase,
      titleFontWeight: '600',
      boxShadow: palette.boxShadow1,
    },
    Button: {
      borderRadiusMedium: '9px',
      borderRadiusSmall: '8px',
      fontWeight: '500',
      // 实底主色按钮承载白色文字：浅色 / 深色两档都保证 ≥ 4.5:1
      textColorPrimary: '#ffffff',
      textColorHoverPrimary: '#ffffff',
      textColorPressedPrimary: '#ffffff',
      textColorFocusPrimary: '#ffffff',
      // 文字 / 幽灵按钮没有实底，颜色要回到「强调色」而不是实底色：
      // 深色档的实底蓝（#0b6fd8）直接当 13px 文字只有 3.5:1。info 与主色同义，一并跟随。
      textColorTextPrimary: palette.primaryText,
      textColorTextHoverPrimary: palette.primaryTextHover,
      textColorTextPressedPrimary: palette.primaryText,
      textColorTextFocusPrimary: palette.primaryTextHover,
      textColorGhostPrimary: palette.primaryText,
      textColorGhostHoverPrimary: palette.primaryTextHover,
      textColorTextInfo: palette.primaryText,
      textColorTextHoverInfo: palette.primaryTextHover,
      textColorTextPressedInfo: palette.primaryText,
      textColorTextFocusInfo: palette.primaryTextHover,
      textColorGhostInfo: palette.primaryText,
    },
    Form: {
      // 表单标签跟控件同档（Naive 把标签字号写死在 Form 主题里，不跟随 fontSizeMedium）
      labelFontSizeTopMedium: '13px',
      labelFontSizeLeftMedium: '13px',
    },
    Pagination: {
      // 分页属于控件：Naive 给分页的档位映射与按钮不同，默认量出来仍是 14px，这里显式压到同档
      itemFontSizeMedium: '13px',
      jumperFontSizeMedium: '13px',
      // 当前页是「浅底上的文字 + 描边」，同样要用强调色而不是实底色
      itemTextColorActive: palette.primaryText,
      itemTextColorActiveHover: palette.primaryTextHover,
      itemBorderActive: `1px solid ${palette.primaryText}`,
    },
    Tabs: {
      // 标签页激活态是文字 + 指示条，不是实底
      tabTextColorActiveLine: palette.primaryText,
      tabTextColorActiveBar: palette.primaryText,
      tabTextColorActiveCard: palette.primaryText,
      barColor: palette.primaryText,
    },
    Input: {
      borderRadius: '9px',
    },
    Select: {
      peers: {
        InternalSelection: {
          borderRadius: '9px',
        },
      },
    },
    DataTable: {
      borderRadius: '10px',
      borderColor: palette.dividerColor,
      thColor: palette.tableHeaderColor,
      thColorHover: palette.hoverColor,
      thTextColor: palette.tableHeaderTextColor,
      thFontWeight: '600',
      tdColorHover: palette.tableColorHover,
      // 表格是数据展示：字号保持正文 14px，不跟控件档位一起缩小
      fontSizeMedium: '14px',
    },
    Descriptions: {
      // 描述列表承载数据值，同样保持 14px
      fontSizeMedium: '14px',
    },
    Dialog: {
      // 确认弹窗（useDialog）与 preset="card" 弹窗共用同一套排版：
      // 标题 16 / 正文 13、内边距 22、操作区间距与弹窗页脚一致（8px）。
      borderRadius: '14px',
      fontSize: '13px',
      titleFontSize: '16px',
      titleFontWeight: '600',
      padding: '16px 22px 18px',
      contentMargin: '8px 0 16px 0',
      actionSpace: '8px',
    },
    Menu: {
      borderRadius: '10px',
      // 左侧导航（侧栏 + 移动端抽屉）比正文小 1px，让导航更紧凑；图标尺寸由菜单 iconSize 决定，不随字号变
      fontSize: '13px',
      itemColorHover: palette.menuItemColorHover,
      itemColorActive: palette.menuItemColorActive,
      itemColorActiveHover: palette.menuItemColorActiveHover,
      itemColorActiveCollapsed: palette.menuItemColorActive,
      itemTextColorActive: palette.menuTextColorActive,
      itemTextColorActiveHover: palette.primaryTextHover,
      itemTextColorChildActive: palette.menuTextColorActive,
      itemTextColorChildActiveHover: palette.primaryTextHover,
      arrowColorActive: palette.menuTextColorActive,
      arrowColorChildActive: palette.menuTextColorActive,
    },
    Layout: {
      color: palette.bodyColor,
      siderColor: palette.cardColor,
    },
    // 下拉菜单与右键菜单共用同一套 Apple 菜单外观：12px 圆角、30px 行高、
    // 悬停项为主色实底 + 白字、当前生效项用主色弱底 + 主色文字（不靠颜色抢注意力）。
    Dropdown: {
      borderRadius: '12px',
      padding: '5px',
      fontSizeMedium: '13px',
      optionHeightMedium: '30px',
      optionIconSizeMedium: '15px',
      color: palette.menuSurface,
      dividerColor: palette.menuSeparator,
      optionTextColor: palette.textColor1,
      // 悬停只垫浅灰底、文字保持原色；选中 / 当前生效项才是浅蓝底 + 主色文字
      optionTextColorHover: palette.textColor1,
      optionTextColorActive: palette.menuSelectedText,
      optionTextColorChildActive: palette.textColor1,
      optionColorHover: palette.menuHover,
      optionColorActive: palette.menuSelected,
      prefixColor: palette.textColor2,
      suffixColor: palette.textColor2,
      groupHeaderTextColor: palette.textColor3,
      peers: {
        Popover: {
          color: palette.menuSurface,
          borderRadius: '12px',
          boxShadow: palette.menuShadow,
        },
      },
    },
    Popover: {
      // 普通浮层（tooltip / 表单说明）保持不透明底：它们常常出现在表格与卡片上，
      // 半透明 + 无模糊会让小字发灰。菜单类浮层（下拉 / 选择器 / 日期）由 styles.css
      // 统一换成菜单材质并补上 backdrop-filter。
      color: palette.cardColor,
      borderRadius: '12px',
      boxShadow: palette.menuShadow,
      textColor: palette.textColor1,
      dividerColor: palette.menuSeparator,
    },
  }
}

const overrides: Record<ResolvedThemeMode, GlobalThemeOverrides> = {
  light: createThemeOverrides(light),
  dark: createThemeOverrides(dark),
}

/** 取对应外观的 Naive UI 主题覆盖；明暗各构建一次，切换时不重复构建对象。 */
export function themeOverrides(mode: ResolvedThemeMode): GlobalThemeOverrides {
  return overrides[mode]
}
