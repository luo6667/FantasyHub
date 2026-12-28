# Fantasy Hub UI 重构与微交互实施规范（GPT 执行版）

> **设计方向**：**方案 C（温润建筑石感杂志风 · Light Mode）** + **方案 B（曜石工作室暗夜风 · Dark Mode）** + **全局日夜切换开关** + **DawnUI 启发的高质感微交互体系**。
>
> **执行原则**：
> 1. **只重构 UI 视觉、主题系统与微交互**，不破坏现有 5 大模块（收藏 / 知识库 / 热点周报 / PR监控 / 复习）的核心布局骨架、路由、API 与状态管理逻辑。
> 2. **禁止新增无关重型依赖**（继续沿用项目已有的 Vue 3 + Tailwind v4 + Element Plus + ECharts + Lucide Vue）。
> 3. **禁止“AI 味”视觉**：禁用紫蓝渐变、重阴影、霓虹发光、满屏圆角 `rounded-2xl`、无意义的装饰圆点/虚线。
> 4. **严格尊重 `prefers-reduced-motion`**，所有非必要动画必须可降级。

---

## 一、目标视觉语言

### 1.1 浅色模式：温润建筑石感杂志风（Light · 方案 C）
- **气质**：中性石色纸感（**去掉原项目的偏黄羊皮纸底色**）、高对比度深炭墨文字、极细 `1px` 边框、克制的赤陶暖橙强调色。
- **对比锚点**：在浅色页面中，用少量高对比度深炭黑卡片（`--color-spotlight: #171615`）承载「编辑导读 / 今日精选摘要」等焦点内容，制造杂志级层次。
- **字体秩序**：仅在页面主标题 `<h1>`、榜单大序号、关键 KPI 大数字保留衬线体（`--font-editorial`）；按钮、正文、表单、标签、表格全部统一为现代无衬线（`--font-ui`）；计数、时间、编号统一启用 `font-variant-numeric: tabular-nums`（必要时配 `--font-mono`）。

### 1.2 深色模式：曜石工作室暗夜风（Dark · 方案 B）
- **气质**：哑光曜石黑画布（`#0A0A0B`）+ 深炭灰面板（`#141416`）+ 抬升内层卡片（`#1C1C1F`）+ 极细 `#27272A` 分割线，暖橙 `#FF642D` 仅用于激活态、引用角标、评估仪表盘与微折线。
- **视觉参照**：Linear Dark / Raycast / DawnUI 深色组件舞台。

### 1.3 参考效果图（位于会话产物目录，供对照审美）
- 浅色方案 C（热点周报）：`fantasy_hub_weekly_reports_1798451413222.jpg`
- 深色方案 B（知识库三栏工作台）：`fantasy_hub_obsidian_dark_ui_v2_1798451472862.jpg`
- 极简顶栏与等高线参考（方案 A / DawnUI）：`fantasy_hub_bookmarks_dawnui_v2_1798451481169.jpg`

---

## 二、Design Tokens 完整规范

将 [web/src/styles/tokens.css](file:///Users/a123456/Developer/zsk/web/src/styles/tokens.css) 重构为双主题语义变量体系。**禁止在视图 CSS 中继续散落硬编码暖黄 hex 色值。**

```css
/* web/src/styles/tokens.css */
:root,
:root[data-theme="light"] {
  color-scheme: light;

  /* Surfaces */
  --color-canvas: #f7f6f3;          /* 温润建筑石色主画布 */
  --color-paper: #ffffff;           /* 主卡片与面板底色 */
  --color-wash: #f0eee9;            /* 次级填充、Hover 态、胶囊轨底色 */
  --color-surface-subtle: #faf9f7;  /* 轻微分层底色 */
  --color-spotlight: #171615;       /* 深黑高对比焦点卡（摘要/编辑导读） */
  --color-spotlight-ink: #f5f4f0;
  --color-spotlight-muted: #a6a29a;
  --color-spotlight-line: #2d2b28;

  /* Text */
  --color-ink: #181614;
  --color-ink-soft: #3a3733;
  --color-muted: #74706a;
  --color-brown: #181614;           /* 兼容旧引用：统一映射到主墨黑 */

  /* Brand & Accent */
  --color-accent: #d95d2b;          /* 克制的赤陶暖橙 */
  --color-accent-hover: #c24e20;
  --color-accent-soft: #f9ebe4;
  --color-accent-line: #ecc3b0;
  --color-gold: #c98a3f;

  /* Borders */
  --color-line: #e6e3dc;
  --color-line-strong: #d4d0c7;

  /* Semantic */
  --color-success: #1f6b45;
  --color-success-surface: #ebf4ee;
  --color-success-line: #b4d4c0;
  --color-warning: #9a5b13;
  --color-warning-surface: #fbf2e4;
  --color-danger: #b43c2c;
  --color-danger-surface: #f9eae7;
  --color-info: #2d5f8f;
  --color-info-surface: #ebf2f8;

  /* Shadows（保持极克制） */
  --shadow-xs: 0 1px 2px rgba(24, 22, 20, 0.04);
  --shadow-sm: 0 2px 6px rgba(24, 22, 20, 0.06);
  --shadow-popover: 0 12px 32px rgba(24, 22, 20, 0.12), 0 2px 6px rgba(24, 22, 20, 0.05);

  /* Typography */
  --font-ui: Inter, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif;
  --font-editorial: "Iowan Old Style", Georgia, "Songti SC", "Noto Serif CJK SC", serif;
  --font-mono: "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;

  /* Radii（统一收敛，避免圆角混乱） */
  --radius-sm: 0.375rem;      /* 6px: kbd、小徽章 */
  --radius-control: 0.5rem;   /* 8px: 按钮、输入框 */
  --radius-panel: 0.75rem;    /* 12px: 卡片、面板 */
  --radius-pill: 999px;

  /* Layout */
  --page-gutter: clamp(1rem, 1.8vw, 2.25rem);
  --header-height: 3.75rem;
  --header-gap: clamp(0.5rem, 0.9vw, 1rem);

  /* Motion */
  --ease-out-quart: cubic-bezier(0.22, 1, 0.36, 1);
  --ease-spring: cubic-bezier(0.34, 1.36, 0.64, 1);
  --duration-fast: 140ms;
  --duration-base: 220ms;
  --duration-slow: 340ms;

  /* Chart tokens（供 ECharts 动态读取） */
  --chart-grid: #e6e3dc;
  --chart-axis: #d4d0c7;
  --chart-label: #74706a;
  --chart-pie-border: #ffffff;
  --chart-accent: #d95d2b;
  --chart-accent-soft: rgba(217, 93, 43, 0.22);
  --chart-success: #2f7d52;
  --chart-success-soft: rgba(47, 125, 82, 0.22);

  /* Element Plus Mapping */
  --el-color-primary: var(--color-ink);
  --el-font-family: var(--font-ui);
  --el-text-color-primary: var(--color-ink);
  --el-text-color-regular: var(--color-muted);
  --el-text-color-secondary: var(--color-muted);
  --el-text-color-placeholder: var(--color-muted);
  --el-border-color: var(--color-line-strong);
  --el-border-color-light: var(--color-line);
  --el-border-color-lighter: var(--color-line);
  --el-bg-color: var(--color-paper);
  --el-bg-color-overlay: var(--color-paper);
  --el-fill-color-blank: var(--color-paper);
  --el-fill-color-light: var(--color-wash);
  --el-fill-color: var(--color-wash);
  --el-border-radius-base: var(--radius-control);
}

:root[data-theme="dark"] {
  color-scheme: dark;

  /* Surfaces（方案 B：曜石工作室暗夜） */
  --color-canvas: #0a0a0b;
  --color-paper: #141416;
  --color-wash: #1c1c1f;
  --color-surface-subtle: #101012;
  --color-spotlight: #1c1c1f;
  --color-spotlight-ink: #f4f4f5;
  --color-spotlight-muted: #9a9aa2;
  --color-spotlight-line: #2e2e33;

  /* Text */
  --color-ink: #f4f4f5;
  --color-ink-soft: #d4d4d8;
  --color-muted: #8e8e93;
  --color-brown: #f4f4f5;

  /* Brand & Accent */
  --color-accent: #ff642d;
  --color-accent-hover: #ff7a4a;
  --color-accent-soft: rgba(255, 100, 45, 0.14);
  --color-accent-line: rgba(255, 100, 45, 0.35);
  --color-gold: #f5a64b;

  /* Borders */
  --color-line: #27272a;
  --color-line-strong: #36363b;

  /* Semantic */
  --color-success: #4ade80;
  --color-success-surface: rgba(74, 222, 128, 0.12);
  --color-success-line: rgba(74, 222, 128, 0.28);
  --color-warning: #fbbf24;
  --color-warning-surface: rgba(251, 191, 36, 0.12);
  --color-danger: #f87171;
  --color-danger-surface: rgba(248, 113, 113, 0.12);
  --color-info: #60a5fa;
  --color-info-surface: rgba(96, 165, 250, 0.12);

  /* Shadows */
  --shadow-xs: 0 1px 2px rgba(0, 0, 0, 0.35);
  --shadow-sm: 0 2px 10px rgba(0, 0, 0, 0.45);
  --shadow-popover: 0 16px 40px rgba(0, 0, 0, 0.65), 0 0 0 1px rgba(255, 255, 255, 0.05);

  /* Chart tokens */
  --chart-grid: #27272a;
  --chart-axis: #36363b;
  --chart-label: #8e8e93;
  --chart-pie-border: #141416;
  --chart-accent: #ff642d;
  --chart-accent-soft: rgba(255, 100, 45, 0.22);
  --chart-success: #4ade80;
  --chart-success-soft: rgba(74, 222, 128, 0.18);

  /* Element Plus Mapping */
  --el-color-primary: var(--color-ink);
  --el-mask-color: rgba(0, 0, 0, 0.65);
}
```

### 2.1 `web/src/styles/main.css` 补充规则
1. 增加全局平滑背景过渡（仅对 `background-color` / `border-color` / `color` 生效，避免 `* { transition: all }` 造成卡顿）。
2. 增加 `.tabular-nums` / `.mono-meta` 工具类，统一管理数字与元信息字体。
3. 统一 `:focus-visible` 为 `2px solid var(--color-accent)` + `outline-offset: 2px`。
4. 在 `@media (prefers-reduced-motion: reduce)` 下全局将动画/过渡时长收敛为 `0.01ms`。
5. 统一自定义滚动条样式（`scrollbar-width: thin` + `scrollbar-color: var(--color-line-strong) transparent`）。

---

## 三、日夜切换开关架构（Light / Dark Toggle）

### 3.1 防闪烁初始化（[web/index.html](file:///Users/a123456/Developer/zsk/web/index.html)）
在 `<head>` 中加入极短的内联脚本，在首帧渲染前读取 `localStorage.getItem('fantasy-theme')`（未设置时回退到 `window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'`），立即写入：
- `document.documentElement.dataset.theme = theme`
- `document.documentElement.classList.toggle('dark', theme === 'dark')`（兼容 Element Plus / Tailwind `dark:` 变体）
- 同步更新 `<meta name="theme-color">`（浅色 `#f7f6f3` / 深色 `#0a0a0b`）

### 3.2 新增 Composable：`web/src/composables/useTheme.ts`
导出响应式状态 `theme: Ref<'light' | 'dark'>`、`isDark: ComputedRef<boolean>`、`toggleTheme(event?: MouseEvent)`、`setTheme(mode)`：
- 持久化至 `localStorage`（键名 `fantasy-theme`）。
- 若未手动锁定，监听 `prefers-color-scheme` 系统变化。
- **DawnUI 同款高级切换动画（Progressive Enhancement）**：如果浏览器支持 `document.startViewTransition` 且用户未开启 `prefers-reduced-motion`，在点击切换开关时，以点击坐标 `(event.clientX, event.clientY)` 为圆心做圆形 `clip-path` 扩散过渡（`duration: 420ms`，`easing: cubic-bezier(0.22, 1, 0.36, 1)`）；不支持时平滑降级为瞬时切换。

---

## 四、全局壳层与顶栏重构

涉及文件：[AppHeader.vue](file:///Users/a123456/Developer/zsk/web/src/components/AppHeader.vue)、[AppLayout.vue](file:///Users/a123456/Developer/zsk/web/src/layouts/AppLayout.vue)、[workbench.css](file:///Users/a123456/Developer/zsk/web/src/styles/workbench.css)

1. **左区（品牌）**：
   - 保留 `brand-mark`（尺寸收敛为 `28px–32px`）+ `Fantasy Hub` 字标。
   - **移除副标题** `个人知识工作台`（减少视觉噪声，让顶栏像 DawnUI / Linear 一样利落）。
2. **中区（居中胶囊式分段导航）**：
   - 采用浅灰轨道（`background: var(--color-wash)`，`border: 1px solid var(--color-line)`，`border-radius: var(--radius-pill)`）包裹 5 个一级导航。
   - **去掉原先的深棕激活块与底部橙线**；激活项改为**纯白（暗夜为 `#141416`）浮起胶囊 + 极细边框 + `--shadow-xs` + 暖橙图标**。
   - **子页面始终保留完整 5 个导航项**（避免 DawnUI 在子页丢失顶栏链接的问题）。
3. **右区（极简工具组）**：
   - **同步状态**：收拢为紧凑圆点 + 简短状态（默认悬停 `title` / Tooltip 显示 `last_synced_human` 与详细同步进度；同步中圆点脉冲/图标旋转；异常时显式橙红标签）。
   - **全局搜索**：改为紧凑 `⌘K` 触发胶囊（桌面端显示搜索图标 + `搜索…` + `⌘K`，窄屏仅图标）。
   - **日夜切换开关**：仿 DawnUI 触感日/夜拨动开关（Sun / Moon 图标随状态平滑位移与旋转，带 `aria-label` 与 `aria-pressed`）。
   - **通知铃铛 & 头像**：去掉头像旁的用户名文案（悬停可提示 `林小帆`），进一步给顶栏腾出呼吸空间。
4. **顶栏材质**：
   - `backdrop-filter: blur(12px)` + 半透明表面色（Light：`rgba(247, 246, 243, 0.85)`；Dark：`rgba(10, 10, 11, 0.82)`），滚动时下方 `1px` `border-bottom` 平滑显现。

---

## 五、五大模块逐页 UI 改造清单

### 5.1 收藏页（[bookmarks.css](file:///Users/a123456/Developer/zsk/web/src/views/bookmarks/bookmarks.css)）
- 移除局部变量 `--bookmark-rule`、`--bookmark-paper`，全部改用 `--color-*`。
- **去掉 `h1::after` 手绘下划线**；标题改用双色排版（主词 `--color-ink`，辅助词 `--color-muted`）。
- **「今日精选摘要（Daily Digest）」升级为深黑 Spotlight 卡片**（`background: var(--color-spotlight)`，`color: var(--color-spotlight-ink)`），去掉点阵背景纹理与虚线分隔。
- 3 列分组卡片改为纯净 `--color-paper` + `1px solid var(--color-line)`，去掉渐变背景；语言标签、Star 数使用柔和中性底色 + `tabular-nums`。
- 4 项 KPI 统计保留极细竖线分隔，大数字使用衬线体 + 紧凑行高。

### 5.2 知识库三栏工作台（[knowledge.css](file:///Users/a123456/Developer/zsk/web/src/views/knowledge/knowledge.css)）
- 移除 `--kb-rule`、`--kb-light`、`--kb-wash`、`--kb-highlight`、`--kb-olive`、`--kb-pass`。
- 去除中心区 `radial-gradient` 暖黄背景，统一为 `--color-canvas` / `--color-surface-subtle`。
- 三栏严格用 `1px solid var(--color-line)` 分割，保持全视口高度 `calc(100dvh - var(--header-height))`。
- 左侧选中文档改为 **`2px` 左侧暖橙竖条** + `--color-accent-soft` 轻底色（替换原先粗重棕底）。
- 中间 AI 回答卡与底部引用来源卡统一为纯净 `--color-paper`；内联引用 `[1]` 使用暖橙高亮并可交互联动。
- 右侧质量评估圆环与星级使用 `--color-accent`；「会话趋势」与「关联文档」卡片在暗夜模式下使用清晰的 `#141416` 层级。

### 5.3 热点周报（[reports.css](file:///Users/a123456/Developer/zsk/web/src/views/reports/reports.css)）
- 移除 `--report-paper`、`--report-border`、`--report-rule`、`--report-gold`、`--report-green`、`--report-soft`。
- **去掉 `h1::after` 手绘下划线与 `.report-intro::after` 点阵装饰波浪**；改为极简 `ISSUE 042 · 2026 W52` 等宽眉标 + 优雅衬线大标题。
- 中间的「编辑导读」升级为 **深黑 Spotlight 焦点卡**（`--color-spotlight`），链接用暖橙 `--color-accent`。
- 右侧 4 项 KPI 合并进同一张纯净卡片，内部分割用 `1px` 细线；榜单序号 `01 / 02 / 03` 使用大号衬线 + 赤陶暖橙。
- 「趋势项目榜」语言筛选改成统一胶囊分段条；推荐区卡片去除虚线分隔，改用 `1px` 实细线。

### 5.4 PR 监控（[prs.css](file:///Users/a123456/Developer/zsk/web/src/views/prs/prs.css)）
- 移除 `--pr-paper`、`--pr-line`、`--pr-rule`、`--pr-wash`、`--pr-green`、`--pr-orange`。
- KPI 卡片去除偏黄渐变，使用统一 `--color-paper` + 极简圆形状态图标。
- CI 状态芯片统一映射语义 Token（`passed` / `failed` / `pending` / `unknown`），确保暗夜模式下对比度 ≥ 4.5:1。
- 列表行 hover 轻微高亮 `--color-wash`；搜索命中态改为左侧 `2px` `--color-accent` 竖条。

### 5.5 复习闪卡（[reviews.css](file:///Users/a123456/Developer/zsk/web/src/views/reviews/reviews.css)）
- 移除 `--rv-border`、`--rv-rule`、`--rv-paper`、`--rv-brown`、`--rv-wash`、`--rv-highlight`、`--rv-accent`。
- 闪卡本体去掉点阵底纹，改为干净的大留白卡片；问题文字保留衬线体突出记忆焦点。
- 三档评分按钮（忘记 / 模糊 / 记住）：
  - 记住：实心主墨色 `--color-ink` + 反色文字
  - 模糊：柔和琥珀 `--color-warning-surface`
  - 忘记：干净线框 `--color-paper` + `--color-danger` 提示色
  - 键盘快捷键角标 `1` / `2` / `3` 改为精致等宽微徽章。

---

## 六、ECharts 图表双主题联动改造

当前项目中有 4 处图表文件硬编码了暖黄色 hex，**必须改为随当前主题动态读取 CSS 变量或传入 `isDark` 参数**，否则切换暗夜模式时图表会刺眼或看不清文字：

| 文件 | 硬编码旧色值示例 | 改造方案 |
| --- | --- | --- |
| [WorkbenchChart.vue](file:///Users/a123456/Developer/zsk/web/src/components/WorkbenchChart.vue) | 无主题监听 | 保持轻量，接收 `option` 变化自动 `setOption(..., { notMerge: true })`；在调用处用 `computed(() => optionFn(data, isDark.value))` 触发重绘。 |
| [reports/chartOptions.ts](file:///Users/a123456/Developer/zsk/web/src/views/reports/chartOptions.ts) | `#bc7328`, `#5b4731`, `#352518`, `#bb5c1b` | 使用 `--chart-accent`、`--chart-label`、`--color-ink`，并给 tooltip 配置深/浅自适应背景与边框。 |
| [prs/chartOptions.ts](file:///Users/a123456/Developer/zsk/web/src/views/prs/chartOptions.ts) | `#fcf4e8`, `#e0caae`, `#6c5847`, `#d77d2e`, `#62884e` | 饼图描边改用 `--chart-pie-border`；坐标轴与标签改用 `--chart-axis`、`--chart-label`；趋势线改用 `--chart-accent` 与 `--chart-success`。 |
| [reviews/chartOptions.ts](file:///Users/a123456/Developer/zsk/web/src/views/reviews/chartOptions.ts) | `#dec9ac`, `#6e5741`, `#eadbc6`, `#9f602d`, `#fff7e8` | 虚线网格改用 `--chart-grid`；遗忘曲线改用 `--chart-accent`；环形描边改用 `--chart-pie-border`。 |

> **小技巧**：创建一个 `web/src/utils/chartTheme.ts`，集中读取 `isDark` 对应的图表色板对象（不要只在 `onMounted` 读取一次 `getComputedStyle`，确保切换主题时立即响应式刷新）。

---

## 七、DawnUI 启发的高质感微交互清单（建议尽可能落地）

以下交互按模块拆解，均追求**“小巧、诚实、有物理阻尼感、不喧宾夺主”**：

### A. 主题与全局壳层
1. **圆形扩散日夜切换（Circular View Transition）**：点击顶栏日/夜开关时，使用 `document.startViewTransition` 从按钮坐标向外扩散圆形蒙版完成 Light/Dark 切换；开关内部 Sun/Moon 图标带 `180°` 轻微旋转与缩放弹性。
2. **滑动胶囊导航指示器（Sliding Pill Indicator）**：顶栏居中导航的激活白块/暗块不是生硬切换，而是通过测量当前 active 链接的 `offsetLeft` / `offsetWidth`，使用 `transform: translateX(...)` + `width` 丝滑滑移到目标项（`var(--duration-base) var(--ease-out-quart)`）。
3. **顶栏滚动毛玻璃过渡**：页面 `scrollY > 8px` 时，顶栏背景从透明/微透平滑过渡到毛玻璃 + `1px` 底边框显现。
4. **同步状态呼吸点与 Hover 浮窗**：同步中状态圆点带轻柔呼吸脉冲（`opacity 0.5 → 1`）；悬停时展示简洁 Popover（上次同步时间、待处理数量、一键手动刷新），避免常驻文案挤占顶栏。
5. **全局 `⌘K` 命令面板升级**：打开时带 `scale(0.97) → scale(1)` + 淡入阻尼过渡；支持方向键高亮移动、**回车直达页面/文档/收藏**、额外加入快捷动作：「切换深浅色主题」「新建收藏」「导入知识库文档」「跳转到各模块」。
6. **Toast 提示条轻量滑入**：统一 `ElMessage` 视觉到当前主题变量（极细边框 + 语义圆点 + `--shadow-popover`），避免默认 Element Plus 白底蓝绿感突兀。

### B. 筛选、列表与卡片微交互
7. **横向筛选条渐隐遮罩（Scroll Fade Mask）**：窄屏下横向滚动的分类/用途胶囊条，左右边缘自动根据 `scrollLeft` 显示渐变透明遮罩与轻巧左右滚动按钮（**直接解决 DawnUI `/components/` 胶囊被生硬裁切的问题**）。
8. **筛选切换分段滑块**：收藏页用途筛选（`全部 / 即用 / 参考 / ...`）、热点周报语言筛选、PR 状态筛选全部复用轻量滑动胶囊背景组件。
9. **列表项平滑 Hover 与左侧指示条**：文档行、收藏行、PR 行 hover 时轻微提亮底色；搜索高亮/当前选中项从左侧滑出 `2px` 暖橙竖条。
10. **Spotlight 焦点卡微光边缘（Cursor-Aware Subtle Glow）**：在深黑的「今日精选摘要」「编辑导读」卡片上，鼠标移动时极低透明度的径向暖光（`rgba(255, 100, 45, 0.08)`）轻微跟随光标，制造高级材质感（暗夜模式下尤为惊艳）。
11. **按钮触感按压回弹（Tactile Press）**：主按钮与图标按钮在 `:active` 时做 `transform: scale(0.97)`（`90ms`），松开回弹，手感干脆。
12. **图片 Blur-up 骨架屏**：收藏图标、周报封面、新闻缩略图加载前显示平滑 Shimmer 骨架占位，加载完成后 `opacity 0 → 1` 淡入，杜绝白闪/黑块。
13. **复制动作 Morph 反馈**：复制链接、复制回答 Markdown、复制代码片段时，复制图标平滑切换为绿色对勾 `Check` + 按钮文案临时变为 `已复制`，`1.6s` 后复原。

### C. 知识库工作台专属
14. **内联引用 `[1]` 与底部引用卡双向联动高亮**：鼠标悬停或聚焦正文里的 `[1]` 时，底部对应的第 1 张引用卡片边框亮起暖橙色并轻浮 `translateY(-2px)`；反之悬停底部引用卡时，正文里对应的 `[1]` 角标高亮。
15. **流式生成光标与智能滚动锚定**：AI 回答流式输出时末尾显示克制的暖橙竖线呼吸光标；当用户主动上滚查看历史时自动暂停强制吸底，并出现悬浮「↓ 回到底部」小胶囊按钮。
16. **质量评估圆环与数字滚动**：新回答完成评估后，右侧评分环从 `0` 缓动填充至目标分（如 `94`），中心数字同步递增（`~500ms ease-out`）。
17. **拖拽上传高亮态**：将 PDF / Markdown 文件拖入左侧「资料来源」栏时，出现清晰的虚线暖橙投递区覆盖层与提示文案。
18. **键盘快捷操作提示**：输入框支持 `Enter` 发送 / `Shift+Enter` 换行；未输入时展示极淡的建议提问芯片，点击直接填入并带轻柔微缩放反馈。

### D. 复习闪卡与热点周报专属
19. **闪卡 3D 翻面动画（Flip Transition）**：点击卡片或按 `Space` 键查看答案时，卡片执行优雅的 `rotateY` 翻面或柔和纵向展开 + 淡入过渡（降级时纯淡入），背面清晰展示答案与来源跳转。
20. **评分按钮快捷键联动回弹**：按键盘 `1 / 2 / 3` 评分时，对应的「忘记 / 模糊 / 记住」按钮同步触发按压高亮状态，并在切换下一张卡片时执行轻巧的左滑退场 / 右滑入场（`translateX(12px)`）。
21. **Sparkline 与图表平滑交互**：热点周报 KPI 微折线与 PR 趋势图 Hover 时开启细线十字准星与紧凑主题化浮窗，显示具体日期与增量。
22. **可折叠说明 / FAQ / 详情平滑高度动画**：使用 CSS `grid-template-rows: 0fr → 1fr` 实现折叠区域无抖动展开收起，同时 `+` 号图标旋转 `45°` 变为 `×`。
23. **顶栏与页面级过渡（Route Transition）**：切换 5 个模块时内容区域执行极克制的 `opacity 0 → 1` + `translateY(6px → 0)`（`180ms`），既丝滑又不拖慢效率。

### E. 工程级细节（顺手避开参考站的坑）
24. **无障碍与键盘导航**：所有交互元素支持 `Tab` 聚焦与清晰暖橙焦点环；对话框关闭后焦点回到触发按钮。
25. **长文本与截断安全**：卡片标题、仓库名、文件名使用 `min-width: 0` + `text-overflow: ellipsis` / `-webkit-line-clamp: 2`，并附带 `title` 便于悬停查看全文。
26. **悬浮元素安全区**：如果后续增加任何右下角悬浮助手或回到顶部按钮，必须预留安全边距或在窄屏自动收起，严禁遮挡卡片操作区。
27. **统一空状态 / 加载态 / 错误态**：所有列表和图表容器提供风格一致的骨架屏（`animate-pulse` 中性石色/暗灰）与可操作的空状态提示。

---

## 八、推荐实施顺序与验收标准

### 实施顺序（建议分 4 个独立小步提交）
1. **底座与主题**：更新 `web/index.html`（防闪烁脚本）、重写 `web/src/styles/tokens.css` 与 `web/src/styles/main.css`、新增 `web/src/composables/useTheme.ts` 与 `web/src/utils/chartTheme.ts`。
2. **顶栏与全局壳层**：重构 `AppHeader.vue`（居中滑动胶囊导航、精简右区、日夜切换开关、毛玻璃滚动态）与 `workbench.css`（`⌘K` 弹窗主题化 + 快捷动作）。
3. **5 个核心视图换肤与图表适配**：依次改造 `bookmarks` → `knowledge` → `reports` → `prs` → `reviews`，同步清理各模块旧的局部变量与硬编码色值，适配 `chartOptions.ts`。
4. **微交互打磨**：补充横向筛选遮罩、Spotlight 微光、引用双向联动、闪卡翻面、复制对勾 morph、图片骨架屏与路由过渡。

### 验收清单
- [ ] `cd web && pnpm typecheck && pnpm build` 零错误通过；`pnpm test` 通过。
- [ ] **浅色模式（方案 C）**与**深色模式（方案 B）**下，5 个页面均无残留黄底、刺眼白块或低对比度文字。
- [ ] 刷新页面不出现明显主题闪烁（FOUC），切换主题后 **ECharts 图表、Element Plus 弹窗/下拉/消息提示** 全部即时同步配色。
- [ ] 在 `1440px`、`1024px`、`768px`、`390px` 四个视口下无横向溢出、顶栏不换行错位、子页导航完整一致。
- [ ] `Space` / `1-3`（复习）、`⌘K` / `Esc`（全局搜索）、`Tab`（全站键盘遍历）均工作正常，且开启系统「减少动态效果」时动画自动降级。
