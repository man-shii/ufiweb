# UFIWeb UI 规范（SolidJS + Tailwind CSS 4）

> 方向：**仪表盘式暗色界面**。信息密度高、层级靠间距和字重、不用大段文字。
> 参考气质：Linear / Vercel Dashboard / Tailscale 管理台。
> 硬规则：**能用一个数字、一个色点、一个图标说清的，就不写句子。**

---

## 1. 视觉基调

| 维度 | 选择 |
| --- | --- |
| 主题 | 暗色优先（`color-scheme: dark`），不提供浅色 |
| 背景 | `#09090b`（近黑），卡片 `white 2%`，悬浮 `white 4%` |
| 边框 | `white 6%`，1px；不用阴影分层（仅弹层用） |
| 强调色 | 只用一个：`emerald-400 #34d399` |
| 语义色 | 绿=正常、琥珀=注意、玫红=错误、灰=停用、天蓝=信息（少量） |
| 圆角 | 卡片 16px，控件 10–12px，Pill 6px |
| 图标 | lucide，线性，1.5px 描边，16/18/20 三档 |
| 字体 | 系统栈（不引外部字体，离线可用）；数字 `tabular-nums` |
| 动效 | 120–180ms `ease-out`；只做透明/位移，不弹跳 |

**禁止**：渐变背景、玻璃拟态、彩色阴影、多个强调色、插画、大段介绍文字。

---

## 2. Design Tokens

```css
@import "tailwindcss";

@theme {
  --color-ink-950: #09090b;   /* 页面底 */
  --color-ink-900: #101013;   /* 弹层/输入框 */
  --color-ink-800: #18181b;   /* 悬浮 */
  --color-line: oklch(1 0 0 / 6%);
  --color-accent: #34d399;
  --radius-card: 1rem;
  --font-sans: ui-sans-serif, system-ui, -apple-system, "Segoe UI",
    "PingFang SC", "Microsoft YaHei", sans-serif;
}
```

| Token | 值 | 用途 |
| --- | --- | --- |
| 页面底 | `#09090b` | `bg-[#09090b]` |
| 卡片底 | `bg-white/[0.02]` | `Card` |
| 悬浮底 | `bg-white/[0.06]` | hover / active |
| 主文字 | `text-zinc-100` | 标题/数值 |
| 次文字 | `text-zinc-400` | 标签 |
| 弱文字 | `text-zinc-600` | 单位/时间 |
| 强调 | `text-emerald-400` | 在线/成功/主按钮反白 |
| 警告 | `text-amber-400` | 需注意 |
| 错误 | `text-rose-400` | 失败 |

字号：数值 24/600，标题 14/500，正文 13/400，标签 11/500，单位 11/400。

间距：4 的倍数；卡片内 16，卡片间 16，页面边距 16（移动）/24（桌面）。

---

## 3. 布局

### 3.1 桌面（≥768px）

```
┌──────┬────────────────────────────────────────────────┐
│  U   │ 总览                    ●P0  ●4G  ●Wi-Fi   ⏻  │
│      ├────────────────────────────────────────────────┤
│ ▣ 总览│ ┌───────┐ ┌───────┐ ┌───────┐ ┌───────┐      │
│ ▢ USB │ │4G  B3 │ │Wi-Fi  │ │U盘    │ │48°    │      │
│ ⌨ 键鼠│ │-92dBm │ │未连接 │ │512M   │ │正常   │      │
│ ◔ 网络│ └───────┘ └───────┘ └───────┘ └───────┘      │
│ ◍ 代理│ ┌─────────────────────────────┐ ┌──────────┐ │
│ >_ 终端│ │ USB 模式   [P0][P4][P8] 应用 │ │ 快捷操作 │ │
│ ⚙ 系统│ │ ADB 已开  U盘 usb.img  键鼠  │ │ ▣ ▣ ▣ ▣  │ │
│      │ ├─────────────────────────────┤ ├──────────┤ │
│      │ │ 流量 24h    1.2G / 240M     │ │ 最近脚本 │ │
│      │ │ ▁▂▃▅▇▅▃▂▁▂▄▆▇▅▃▁            │ │ · · ·    │ │
│      │ └─────────────────────────────┘ └──────────┘ │
└──────┴────────────────────────────────────────────────┘
```

- 侧栏：`md` 72px（仅图标），`xl` 224px（图标+文字）。
- 顶栏：56px，左侧页面名，右侧全局状态 Pill + 电源。
- 内容：12 列网格，卡片可跨 3/6/9/12 列；`gap-4`。
- 最大宽度 1440px 居中。

### 3.2 移动（<768px）

```
┌──────────────────────────┐
│ 总览            ●  ⏻     │
├──────────────────────────┤
│ ┌─────────┐ ┌─────────┐  │
│ │4G  B3   │ │Wi-Fi    │  │
│ └─────────┘ └─────────┘  │
│ ┌──────────────────────┐ │
│ │ USB 模式             │ │
│ │ [P0][P4][P8]    应用 │ │
│ └──────────────────────┘ │
│ ┌──────────────────────┐ │
│ │ 流量                 │ │
│ └──────────────────────┘ │
├──────────────────────────┤
│ ▣    ▢    ⌨    ◔    ⋯   │
│ 总览 USB 键鼠 网络 更多  │
└──────────────────────────┘
```

- 底部 5 个 tab，`pb-[env(safe-area-inset-bottom)]`。
- 单列，卡片 `rounded-2xl`，触控目标 ≥40px。
- 表格改卡片列表；编辑器/终端全屏。

---

## 4. 组件

### 4.1 按钮

| 类型 | 类 |
| --- | --- |
| 主 | `h-8 rounded-lg bg-white px-3 text-xs font-medium text-zinc-950 hover:bg-zinc-200` |
| 次 | `h-8 rounded-lg border border-white/10 bg-white/[0.03] px-3 text-xs text-zinc-300 hover:bg-white/[0.06]` |
| 幽灵 | `h-8 rounded-lg px-2 text-zinc-400 hover:bg-white/[0.05] hover:text-zinc-200` |
| 危险 | `h-8 rounded-lg bg-rose-500/10 px-3 text-xs text-rose-400 ring-1 ring-rose-500/20 hover:bg-rose-500/15` |
| 图标 | `grid h-8 w-8 place-items-center rounded-lg text-zinc-500 hover:bg-white/[0.05]` |

加载态只换图标为 14px spinner，不加“加载中”文字。

### 4.2 卡片 / 统计

```tsx
<div class="rounded-2xl border border-white/[0.06] bg-white/[0.02] p-4">
  <div class="flex items-center justify-between text-zinc-500">
    <span class="text-[11px]">4G</span>
    <Radio size={15} />
  </div>
  <div class="mt-3 flex items-baseline gap-2">
    <span class="num text-2xl font-semibold tracking-tight">B3</span>
    <span class="num text-[11px] text-zinc-600">-92 dBm</span>
  </div>
</div>
```

### 4.3 Pill / 状态

`rounded-md px-1.5 py-0.5 text-[10px] font-medium` + 语义底色；**同屏最多 3 个全局 Pill**。

### 4.4 分段控件

```tsx
<div class="inline-flex rounded-xl bg-black/30 p-1">
  <button class="rounded-lg bg-white/[0.08] px-3 py-1.5 text-xs text-white">P0</button>
  <button class="rounded-lg px-3 py-1.5 text-xs text-zinc-500 hover:text-zinc-300">P4</button>
</div>
```

### 4.5 表格

`text-xs`；表头 `text-zinc-500`；行高 40；数字右对齐 `.num`；操作列只放图标按钮。移动端转卡片。

### 4.6 表单

标签 11px；输入 `h-9 rounded-lg border border-white/10 bg-black/20 px-3 text-sm focus:border-emerald-400/40 focus:outline-none`；错误只在字段下方一行红字，不弹窗。

### 4.7 弹层

- 桌面居中 `w-[420px] rounded-2xl border border-white/10 bg-[#101013] p-4`；
- 移动底部抽屉 `rounded-t-2xl`；
- 标题一行 + 一句确认 + 两个按钮；危险操作按钮右置。

### 4.8 Toast

右上角，3s 自动消失；图标 + 一行结果（`已导出`）；错误可带「重试」。

### 4.9 空 / 骨架

- 空：图标 28 + 一行 11px + 一个主按钮。
- 骨架：`animate-pulse rounded-lg bg-white/[0.04]`，只占位，不放文字。

### 4.10 编辑器（DuckyScript）

- CodeMirror 6，暗色，行号，错误行左侧 2px 红条 + 行尾红点。
- 顶栏：文件名、`校验`、`运行`、`停止`；右侧耗时/键数。
- 右侧可折叠「按键预览」，默认收起。
- 不写语法说明面板；按 `?` 打开抽屉。

### 4.11 终端

- xterm.js 全屏，顶部 tab：`Shell` / `日志` / `串口`。
- 移动端键盘条：`Esc Tab Ctrl Alt ← ↑ ↓ → | - / ~`。
- 断线只显示居中「重连」按钮，不写原因长文（原因进 tooltip）。

### 4.12 图表

- uPlot 或内联 SVG；线 2px，面积 20%→0 渐变；网格线 4% 白；无图例文字，用色点 + 数值。
- Y 轴不显示刻度，只在 hover 显示数值。

---

## 5. 页面蓝图（只列要点）

| 页面 | 结构 |
| --- | --- |
| 总览 | 4 个统计卡 → USB 模式卡 + 流量卡 → 快捷操作 + 最近脚本 |
| USB | 顶部组合切换（P0/P4/P8 + 应用）→ 镜像表（名称/大小/状态/操作）→ 底部「新建/上传」 |
| 键鼠 | 左文件列表（窄）+ 右编辑器；顶栏 Run/Stop；底部状态行（键数/耗时） |
| 网络 | 两个 tab：`Wi-Fi` / `4G`；Wi-Fi = 当前连接卡 + 扫描列表；4G = 信号卡 + APN 表 |
| 代理 | 状态卡（模式/流量）+ 订阅表 + 节点列表（延迟色点） |
| 路由 | 出口选择 + NAT 开关 + 端口转发表 + 诊断按钮 |
| 终端 | 全屏 xterm + tab；无侧栏（专注模式） |
| 系统 | 信息表（固件/内核/内存/磁盘）+ 操作列表（重启/恢复出厂/升级） |

---

## 6. 文案规范（强约束）

| 场景 | 写法 | 反例 |
| --- | --- | --- |
| 标题 | `总览`、`USB`、`Wi-Fi` | `欢迎使用 UFIWeb 管理控制台` |
| 状态 | `在线`、`未连接`、`已导出` | `当前设备处于在线状态，可以正常使用` |
| 数值 | `512M`、`-92 dBm`、`48°` | `约 512 MB 可用空间` |
| 操作 | `应用`、`导出`、`断开`、`重连` | `点击此处应用当前配置` |
| 确认 | `切换到 P4？` | `您确定要切换 USB 工作模式吗？此操作可能会导致…` |
| 错误 | `密码错误` + `重试` | `Error: authentication failed (code 401)` |
| 空状态 | `无镜像` + `新建` | `暂无数据，快去创建一个吧～` |

其他：不用感叹号、不用 emoji、不用「请」「您」；单位与数值间不空格（`512M`、`48°`）。

---

## 7. SolidJS 结构

```
web/src/
├── index.tsx
├── App.tsx                 # 布局壳 + 路由状态
├── styles.css              # @import "tailwindcss" + tokens
├── shell/
│   ├── Sidebar.tsx
│   ├── Topbar.tsx
│   └── MobileNav.tsx
├── pages/
│   ├── Dashboard.tsx
│   ├── Usb.tsx
│   ├── Ducky.tsx
│   ├── Wifi.tsx
│   ├── Cellular.tsx
│   ├── Proxy.tsx
│   ├── Routing.tsx
│   ├── Terminal.tsx
│   └── System.tsx
├── components/
│   ├── Button.tsx  Card.tsx  Stat.tsx  Pill.tsx
│   ├── Segmented.tsx  Table.tsx  Dialog.tsx  Toast.tsx
│   └── Empty.tsx  Skeleton.tsx
└── lib/
    ├── api.ts              # fetch + CSRF
    ├── ws.ts               # /api/ws 自动重连
    └── format.ts           # 字节/时长/信号格式化
```

- 状态：`createSignal`（UI）+ `createStore`（设备状态）+ `createResource`（列表）。
- 路由：`@solidjs/router` 或 3KB 手写 hash 路由；页面用 `lazy()` 分包。
- 编辑器/终端异步加载：`const Ducky = lazy(() => import("./pages/Ducky"))`。
- 不用 UI 组件库的预设皮肤；Kobalte 只提供行为与可访问性。

---

## 8. 响应式与可访问性

| 断点 | 行为 |
| --- | --- |
| `<640` | 单列、底部 tab、表格转卡片、编辑器/终端全屏 |
| `640–1024` | 双列统计卡、侧栏仅图标 |
| `≥1280` | 侧栏展开、12 列网格、图表并排 |

- 焦点环 `focus-visible:ring-2 ring-emerald-400/50`。
- 对比度 ≥4.5:1；状态不只靠颜色（同时有文字/图标）。
- `prefers-reduced-motion: reduce` 关闭过渡。
- 所有图标按钮有 `aria-label`；表单有 `<label>`。

---

## 9. 交付与验收

| 项 | 标准 |
| --- | --- |
| 首屏 | ≤120KB gzip JS；总览 1s 内可交互（局域网） |
| 文案 | 页面内无说明段；所有标签 ≤4 字（专有名词除外） |
| 一致性 | 只用一套按钮/卡片/Pill；颜色只表意 |
| 移动端 | 320px 宽不横向滚动；底部 tab 不遮挡内容 |
| 深色 | 无纯黑纯白大面积；对比达标 |

> 现有 `web/` 是可构建的 Solid + Tailwind 骨架（`npm i && npm run build`），Dashboard 即按本规范实现，可直接作为后续页面的模板。
