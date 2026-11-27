import { For, Match, Show, Suspense, Switch, createEffect, createSignal, lazy, onCleanup, onMount } from "solid-js";
import { applyLang, installI18n } from "./lib/i18n";
import {
  Activity,
  ChevronRight,
  Cloud,
  Globe,
  HardDrive,
  Keyboard,
  LayoutDashboard,
  LogOut,
  MoreHorizontal,
  Network,
  Play,
  Power,
  Radio,
  Settings,
  Terminal,
  Thermometer,
  Upload,
  Usb,
  Wifi,
  Wrench,
} from "lucide-solid";
import { auth, ducky, status as fetchStatus, type Me, type Status } from "./lib/api";

type Icon = any;

const nav: { id: string; label: string; icon: Icon }[] = [
  { id: "dash", label: "总览", icon: LayoutDashboard },
  { id: "monitor", label: "监控", icon: Activity },
  { id: "usb", label: "USB", icon: Usb },
  { id: "ducky", label: "键鼠", icon: Keyboard },
  { id: "wifi", label: "Wi-Fi", icon: Wifi },
  { id: "cell", label: "4G", icon: Radio },
  { id: "proxy", label: "代理", icon: Globe },
  { id: "routing", label: "路由", icon: Network },
  { id: "terminal", label: "终端", icon: Terminal },
  { id: "remote", label: "远程", icon: Cloud },
  { id: "tools", label: "工具", icon: Wrench },
  { id: "system", label: "系统", icon: Settings },
];


const UsbPage = lazy(() => import("./pages/Usb"));
const MonitorPage = lazy(() => import("./pages/Monitor"));
const DuckyPage = lazy(() => import("./pages/Ducky"));
const WifiPage = lazy(() => import("./pages/Wifi"));
const CellPage = lazy(() => import("./pages/Cellular"));
const ProxyPage = lazy(() => import("./pages/Proxy"));
const RoutingPage = lazy(() => import("./pages/Routing"));
const TerminalPage = lazy(() => import("./pages/Terminal"));
const RemotePage = lazy(() => import("./pages/Remote"));
const ToolsPage = lazy(() => import("./pages/Tools"));
const SystemPage = lazy(() => import("./pages/System"));

export default function App() {
  const [me, setMe] = createSignal<Me | null>(null);
  const [st, setSt] = createSignal<Status | null>(null);

  const refreshMe = async () => {
    try {
      setMe(await auth.me());
    } catch {
      setMe({ setup: false, authenticated: false });
    }
  };
  const refreshStatus = async () => {
    try {
      setSt(await fetchStatus());
    } catch {
      /* 保留上次数据 */
    }
  };

  onMount(refreshMe);
  onMount(() => {
    const h = () => setMe((m) => (m ? { ...m, authenticated: false } : m));
    window.addEventListener("ufiweb-unauth", h);
    onCleanup(() => window.removeEventListener("ufiweb-unauth", h));
  });
  createEffect(() => {
    if (!me()?.authenticated) return;
    refreshStatus();
    const t = setInterval(refreshStatus, 3000);
    onCleanup(() => clearInterval(t));
  });

  return (
    <Show when={me()} fallback={<Boot />}>
      {(m) => (
        <Show when={m().setup} fallback={<Setup onDone={refreshMe} />}>
          <Show
            when={m().authenticated}
            fallback={<Login onDone={refreshMe} totp={m().totp} />}
          >
            <Shell
              status={st()}
              onLogout={async () => {
                try {
                  await auth.logout();
                } finally {
                  setMe({ ...m(), authenticated: false });
                }
              }}
            />
          </Show>
        </Show>
      )}
    </Show>
  );
}

function Boot() {
  return (
    <div class="grid min-h-screen place-items-center bg-[#09090b]">
      <div class="grid h-10 w-10 place-items-center rounded-xl bg-emerald-400/10 ring-1 ring-emerald-400/30">
        <span class="text-sm font-bold text-emerald-400">U</span>
      </div>
    </div>
  );
}

function AuthCard(props: {
  title: string;
  hint?: string;
  action: string;
  totp?: boolean;
  onSubmit: (password: string, code: string) => Promise<void>;
}) {
  const [pw, setPw] = createSignal("");
  const [code, setCode] = createSignal("");
  const [err, setErr] = createSignal("");
  const [busy, setBusy] = createSignal(false);

  const submit = async (e: Event) => {
    e.preventDefault();
    setBusy(true);
    setErr("");
    try {
      await props.onSubmit(pw(), code());
    } catch (e2) {
      setErr((e2 as Error).message || "失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div class="grid min-h-screen place-items-center bg-[#09090b] px-5">
      <form onSubmit={submit} class="w-full max-w-[320px]">
        <div class="mb-8 flex items-center gap-3">
          <div class="grid h-10 w-10 place-items-center rounded-xl bg-emerald-400/10 ring-1 ring-emerald-400/30">
            <span class="text-sm font-bold text-emerald-400">U</span>
          </div>
          <div>
            <div class="text-sm font-semibold tracking-tight">UFIWeb</div>
            <Show when={props.hint}>
              <div class="text-[11px] text-zinc-600">{props.hint}</div>
            </Show>
          </div>
        </div>

        <label class="mb-2 block text-[11px] text-zinc-500">{props.title}</label>
        <input
          type="password"
          autocomplete={props.title === "密码" ? "current-password" : "new-password"}
          value={pw()}
          onInput={(e) => setPw(e.currentTarget.value)}
          class="h-10 w-full rounded-xl border border-white/10 bg-black/30 px-3 text-sm text-zinc-100 outline-none placeholder:text-zinc-600 focus:border-emerald-400/40"
          placeholder="••••••••"
          aria-label={props.title}
        />
        <Show when={props.totp}>
          <input
            value={code()}
            onInput={(e) => setCode(e.currentTarget.value)}
            class="mt-2 h-10 w-full rounded-xl border border-white/10 bg-black/30 px-3 text-sm text-zinc-100 outline-none placeholder:text-zinc-600 focus:border-emerald-400/40"
            placeholder="TOTP 动态码"
            inputmode="numeric"
          />
        </Show>
        <Show when={err()}>
          <p class="mt-2 text-[11px] text-rose-400">{err()}</p>
        </Show>
        <button
          type="submit"
          disabled={busy() || pw().length < 8}
          class="mt-4 h-10 w-full rounded-xl bg-white text-sm font-medium text-zinc-950 transition hover:bg-zinc-200 disabled:opacity-40"
        >
          {busy() ? "…" : props.action}
        </button>
      </form>
    </div>
  );
}

function Login(props: { onDone: () => void; totp?: boolean }) {
  return (
    <AuthCard
      title="密码"
      action="进入"
      totp={props.totp}
      onSubmit={async (pw, code) => {
        await auth.login(pw, code);
        props.onDone();
      }}
    />
  );
}

function Setup(props: { onDone: () => void }) {
  return (
    <AuthCard
      title="设置密码"
      hint="≥8 位"
      action="初始化"
      onSubmit={async (pw) => {
        await auth.setup(pw);
        props.onDone();
      }}
    />
  );
}

function Shell(props: { status: Status | null; onLogout: () => void }) {
  const [tab, setTab] = createSignal("dash");
  const [theme, setTheme] = createSignal(localStorage.getItem("ufi-theme") || "dark");
  const [lang, setLang] = createSignal(localStorage.getItem("ufi-lang") || "zh");
  const en: Record<string, string> = {
    dash: "Overview",
    monitor: "Monitor",
    usb: "USB",
    ducky: "HID",
    wifi: "Wi-Fi",
    cell: "4G",
    proxy: "Proxy",
    routing: "Routing",
    terminal: "Terminal",
    remote: "Remote",
    tools: "Tools",
    system: "System",
  };
  const navLabel = (id: string) => {
    const n = nav.find((x) => x.id === id);
    return lang() === "en" ? en[id] || n?.label || id : n?.label || id;
  };
  const title = () => navLabel(tab());
  createEffect(() => {
    tab();
    lang();
    setTimeout(() => applyLang(lang() as "zh" | "en"), 0);
  });
  createEffect(() => {
    document.documentElement.classList.toggle("light", theme() === "light");
    localStorage.setItem("ufi-theme", theme());
  });
  createEffect(() => {
    localStorage.setItem("ufi-lang", lang());
    installI18n(lang() as "zh" | "en");
  });
  const online = () => !!props.status;

  return (
    <div class="min-h-screen bg-[#09090b] text-zinc-100">
      <div class="mx-auto flex min-h-screen max-w-[1440px]">
        <aside class="sticky top-0 hidden h-screen w-20 shrink-0 flex-col border-r border-white/[0.06] px-3 py-4 md:flex xl:w-56">
          <div class="mb-6 flex items-center gap-3 px-2">
            <div class="grid h-9 w-9 place-items-center rounded-xl bg-emerald-400/10 ring-1 ring-emerald-400/30">
              <span class="text-sm font-bold text-emerald-400">U</span>
            </div>
            <div class="hidden xl:block">
              <div class="text-sm font-semibold tracking-tight">UFIWeb</div>
              <div class="text-[11px] text-zinc-600">MSM8916</div>
            </div>
          </div>

          <nav class="flex flex-1 flex-col gap-1">
            <For each={nav}>
              {(item) => (
                <button
                  onClick={() => setTab(item.id)}
                  class={`group flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-sm transition ${
                    tab() === item.id
                      ? "bg-white/[0.06] text-white"
                      : "text-zinc-500 hover:bg-white/[0.03] hover:text-zinc-200"
                  }`}
                  aria-label={navLabel(item.id)}
                >
                  <item.icon size={18} />
                  <span class="hidden xl:inline">{navLabel(item.id)}</span>
                  <Show when={tab() === item.id}>
                    <span class="ml-auto hidden h-1.5 w-1.5 rounded-full bg-emerald-400 xl:block" />
                  </Show>
                </button>
              )}
            </For>
          </nav>

          <div class="mt-3 flex items-center gap-2 rounded-xl border border-white/[0.06] px-3 py-2 text-[11px] text-zinc-500">
            <span class={`h-1.5 w-1.5 rounded-full ${online() ? "bg-emerald-400" : "bg-rose-400"}`} />
            <span class="hidden xl:inline">{online() ? "在线" : "离线"}</span>
            <span class="num ml-auto hidden xl:inline">
              {props.status ? `${Math.round(props.status.host.temp_c)}°` : "—"}
            </span>
            <button
              onClick={() => setTheme(theme() === "light" ? "dark" : "light")}
              class="text-zinc-600 hover:text-zinc-300"
              aria-label="切换主题"
            >
              {theme() === "light" ? "🌙" : "☀"}
            </button>
            <button
              onClick={() => setLang(lang() === "zh" ? "en" : "zh")}
              class="text-[10px] text-zinc-600 hover:text-zinc-300"
              aria-label="切换语言"
            >
              {lang() === "zh" ? "EN" : "中"}
            </button>
            <button onClick={props.onLogout} class="text-zinc-600 hover:text-zinc-300" aria-label="退出">
              <LogOut size={14} />
            </button>
          </div>
        </aside>

        <div class="flex min-w-0 flex-1 flex-col">
          <header class="sticky top-0 z-20 flex h-14 items-center gap-3 border-b border-white/[0.06] bg-[#09090b]/85 px-4 backdrop-blur md:px-6">
            <div class="text-sm font-medium">{title()}</div>
            <div class="ml-auto flex items-center gap-2">
              <Pill tone="ok">{props.status?.gadget.preset?.toUpperCase() || "P0"}</Pill>
              <Pill tone={props.status?.modem.state === "registered" ? "ok" : "muted"}>
                {props.status?.modem.signal ? `${props.status.modem.signal}%` : "4G"}
              </Pill>
              <Pill tone={props.status?.wifi.state === "connected" ? "ok" : "warn"}>
                {props.status?.wifi.state === "connected" ? props.status.wifi.ssid : "Wi-Fi"}
              </Pill>
              <button class="grid h-8 w-8 place-items-center rounded-lg text-zinc-500 hover:bg-white/[0.05] hover:text-zinc-200" aria-label="电源">
                <Power size={16} />
              </button>
            </div>
          </header>

          <main class="flex-1 px-4 pb-24 pt-4 md:px-6 md:pb-8">
            <Switch fallback={<Placeholder icon={nav.find((n) => n.id === tab())?.icon ?? LayoutDashboard} label={title()} />}>
              <Match when={tab() === "dash"}>
                <Dashboard status={props.status} onTab={setTab} />
              </Match>
              <Match when={tab() === "monitor"}>
                <Suspense fallback={<Pane />}>
                  <MonitorPage />
                </Suspense>
              </Match>
              <Match when={tab() === "monitor"}>
                <Suspense fallback={<Pane />}>
                  <MonitorPage />
                </Suspense>
              </Match>
              <Match when={tab() === "usb"}>
                <Suspense fallback={<Pane />}>
                  <UsbPage />
                </Suspense>
              </Match>
              <Match when={tab() === "ducky"}>
                <Suspense fallback={<Pane />}>
                  <DuckyPage />
                </Suspense>
              </Match>
              <Match when={tab() === "wifi"}>
                <Suspense fallback={<Pane />}>
                  <WifiPage />
                </Suspense>
              </Match>
              <Match when={tab() === "cell"}>
                <Suspense fallback={<Pane />}>
                  <CellPage />
                </Suspense>
              </Match>
              <Match when={tab() === "proxy"}>
                <Suspense fallback={<Pane />}>
                  <ProxyPage />
                </Suspense>
              </Match>
              <Match when={tab() === "routing"}>
                <Suspense fallback={<Pane />}>
                  <RoutingPage />
                </Suspense>
              </Match>
              <Match when={tab() === "terminal"}>
                <Suspense fallback={<Pane />}>
                  <TerminalPage />
                </Suspense>
              </Match>
              <Match when={tab() === "remote"}>
                <Suspense fallback={<Pane />}>
                  <RemotePage />
                </Suspense>
              </Match>
              <Match when={tab() === "tools"}>
                <Suspense fallback={<Pane />}>
                  <ToolsPage />
                </Suspense>
              </Match>
              <Match when={tab() === "system"}>
                <Suspense fallback={<Pane />}>
                  <SystemPage />
                </Suspense>
              </Match>
            </Switch>
          </main>

          <nav class="fixed inset-x-0 bottom-0 z-30 border-t border-white/[0.06] bg-[#09090b]/95 pb-[env(safe-area-inset-bottom)] backdrop-blur md:hidden">
            <div class="flex overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
              <For each={nav}>
                {(item) => (
                  <button
                    onClick={() => setTab(item.id)}
                    class={`flex min-w-[64px] flex-1 flex-col items-center gap-1 py-2.5 text-[10px] ${
                      tab() === item.id ? "text-emerald-400" : "text-zinc-600"
                    }`}
                  >
                    <item.icon size={20} />
                    {navLabel(item.id)}
                  </button>
                )}
              </For>
            </div>
          </nav>
        </div>
      </div>
    </div>
  );
}

function Dashboard(props: { status: Status | null; onTab: (t: string) => void }) {
  const st = () => props.status;
  const has = (s: string) => (st()?.gadget.functions ?? []).some((f) => f.includes(s));
  const [scripts, setScripts] = createSignal<{ name: string; size: number }[]>([]);

  onMount(async () => {
    try {
      const r = await ducky.list();
      setScripts(r.items ?? []);
    } catch {
      setScripts([]);
    }
  });

  const preset = () => (st()?.gadget.preset || "p0").toUpperCase();
  const ifaces = () =>
    (st()?.interfaces ?? []).filter((i) => /^(usb|wlan|wwan)/.test(i.name)).slice(0, 6);

  return (
    <div class="space-y-4">
      <section class="grid grid-cols-2 gap-3 xl:grid-cols-4">
        <Stat
          icon={Radio}
          label="4G"
          value={st()?.modem.signal ? `${st()!.modem.signal}%` : "—"}
          hint={st()?.modem.state ?? "未知"}
        />
        <Stat
          icon={Wifi}
          label="Wi-Fi"
          value={st()?.wifi.state === "connected" ? st()!.wifi.ssid : "未连接"}
          hint={st()?.wifi.state ?? "未知"}
        />
        <Stat icon={HardDrive} label="U 盘" value={has("mass_storage") ? "已导出" : "—"} hint={has("mass_storage") ? "LUN" : "未挂载"} />
        <Stat
          icon={Thermometer}
          label="温度"
          value={st() ? `${Math.round(st()!.host.temp_c)}°` : "—"}
          hint={st() ? `${(st()!.host.mem_avail_kb / 1024).toFixed(0)}M 可用` : "—"}
        />
      </section>

      <div class="grid gap-4 lg:grid-cols-3">
        <div class="space-y-4 lg:col-span-2">
          <section class="rounded-2xl border border-white/[0.06] bg-white/[0.02] p-4">
            <div class="flex items-center gap-3">
              <h2 class="text-sm font-medium">USB 模式</h2>
              <span class="rounded-md bg-emerald-400/10 px-1.5 py-0.5 text-[10px] font-medium text-emerald-400">{preset()}</span>
              <button
                onClick={() => props.onTab("usb")}
                class="ml-auto inline-flex items-center gap-1 rounded-lg bg-white px-3 py-1.5 text-xs font-medium text-zinc-950 hover:bg-zinc-200"
              >
                管理
              </button>
            </div>
            <div class="mt-4 grid grid-cols-2 gap-3 text-[11px] text-zinc-500 sm:grid-cols-4">
              <div>
                <div class="text-zinc-600">ADB</div>
                <div class="mt-0.5 text-zinc-300">{has("ffs") ? "已开启" : "关闭"}</div>
              </div>
              <div>
                <div class="text-zinc-600">U 盘</div>
                <div class="mt-0.5 text-zinc-300">{has("mass_storage") ? "已导出" : "—"}</div>
              </div>
              <div>
                <div class="text-zinc-600">键鼠</div>
                <div class="mt-0.5 text-zinc-300">{has("hid") ? "HID" : "—"}</div>
              </div>
              <div>
                <div class="text-zinc-600">UDC</div>
                <div class="mt-0.5 truncate text-zinc-300">{st()?.gadget.state || "—"}</div>
              </div>
            </div>
          </section>

          <section class="rounded-2xl border border-white/[0.06] bg-white/[0.02] p-4">
            <div class="flex items-center">
              <h2 class="text-sm font-medium">网络接口</h2>
              <button onClick={() => props.onTab("routing")} class="ml-auto text-[11px] text-zinc-600 hover:text-zinc-300">
                路由
              </button>
            </div>
            <Show when={ifaces().length} fallback={<div class="py-4 text-center text-[11px] text-zinc-600">无接口</div>}>
              <div class="mt-2 divide-y divide-white/[0.04]">
                <For each={ifaces()}>
                  {(i) => (
                    <div class="flex items-center gap-2 py-2 text-xs">
                      <span class="w-14 shrink-0 text-zinc-300">{i.name}</span>
                      <span class="num truncate text-zinc-500">{i.ip || "—"}</span>
                      <span class={`ml-auto text-[10px] ${i.state === "up" ? "text-emerald-400" : "text-zinc-600"}`}>{i.state}</span>
                    </div>
                  )}
                </For>
              </div>
            </Show>
          </section>
        </div>

        <div class="space-y-4">
          <section class="rounded-2xl border border-white/[0.06] bg-white/[0.02] p-4">
            <h2 class="text-sm font-medium">快捷操作</h2>
            <div class="mt-3 grid grid-cols-2 gap-2">
              <Action icon={Upload} label="U 盘" onClick={() => props.onTab("usb")} />
              <Action icon={Play} label="键鼠脚本" onClick={() => props.onTab("ducky")} />
              <Action icon={Wifi} label="Wi-Fi / 热点" onClick={() => props.onTab("wifi")} />
              <Action icon={Terminal} label="终端" onClick={() => props.onTab("terminal")} />
            </div>
          </section>

          <section class="rounded-2xl border border-white/[0.06] bg-white/[0.02] p-4">
            <div class="flex items-center">
              <h2 class="text-sm font-medium">脚本</h2>
              <button onClick={() => props.onTab("ducky")} class="ml-auto text-zinc-600 hover:text-zinc-300" aria-label="打开键鼠">
                <ChevronRight size={16} />
              </button>
            </div>
            <Show when={scripts().length} fallback={<div class="py-4 text-center text-[11px] text-zinc-600">无脚本</div>}>
              <ul class="mt-2 divide-y divide-white/[0.04]">
                <For each={scripts()}>
                  {(s) => (
                    <li>
                      <button
                        onClick={() => props.onTab("ducky")}
                        class="flex w-full items-center gap-2 py-2 text-left text-xs hover:text-white"
                      >
                        <span class="h-1.5 w-1.5 rounded-full bg-zinc-600" />
                        <span class="truncate text-zinc-300">{s.name}</span>
                        <span class="num ml-auto text-zinc-600">{Math.max(1, Math.round(s.size / 1024))}K</span>
                      </button>
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          </section>
        </div>
      </div>
    </div>
  );
}

function Stat(props: { icon: Icon; label: string; value: string; hint: string }) {
  return (
    <div class="rounded-2xl border border-white/[0.06] bg-white/[0.02] p-4">
      <div class="flex items-center justify-between text-zinc-500">
        <span class="text-xs">{props.label}</span>
        <props.icon size={15} />
      </div>
      <div class="mt-3 flex items-baseline gap-2">
        <span class="num truncate text-2xl font-semibold tracking-tight">{props.value}</span>
        <span class="truncate text-[11px] text-zinc-600">{props.hint}</span>
      </div>
    </div>
  );
}

function Pill(props: { tone: "ok" | "warn" | "muted"; children: string }) {
  const style = () =>
    props.tone === "ok"
      ? "bg-emerald-400/10 text-emerald-400"
      : props.tone === "warn"
        ? "bg-amber-400/10 text-amber-400"
        : "bg-white/[0.06] text-zinc-400";
  return <span class={`max-w-[120px] truncate rounded-md px-1.5 py-0.5 text-[10px] font-medium ${style()}`}>{props.children}</span>;
}

function Action(props: { icon: Icon; label: string; onClick?: () => void }) {
  return (
    <button
      onClick={props.onClick}
      class="flex flex-col items-start gap-2 rounded-xl border border-white/[0.05] bg-black/20 p-3 text-left transition hover:border-white/[0.1] hover:bg-white/[0.03]"
    >
      <props.icon size={17} class="text-zinc-400" />
      <span class="text-[11px] text-zinc-400">{props.label}</span>
    </button>
  );
}

function TrafficChart() {
  return (
    <div class="mt-3 h-36 w-full">
      <svg viewBox="0 0 480 140" preserveAspectRatio="none" class="h-full w-full">
        <defs>
          <linearGradient id="area" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="#34d399" stop-opacity="0.22" />
            <stop offset="100%" stop-color="#34d399" stop-opacity="0" />
          </linearGradient>
        </defs>
        <path
          d="M0,100 C40,96 70,70 110,74 C150,78 170,110 210,102 C250,94 270,52 310,56 C350,60 370,88 410,80 C440,74 460,60 480,64 L480,140 L0,140 Z"
          fill="url(#area)"
        />
        <path
          d="M0,100 C40,96 70,70 110,74 C150,78 170,110 210,102 C250,94 270,52 310,56 C350,60 370,88 410,80 C440,74 460,60 480,64"
          fill="none"
          stroke="#34d399"
          stroke-width="2"
          stroke-linecap="round"
        />
        <path
          d="M0,118 C50,116 90,108 130,110 C170,112 210,120 250,116 C290,112 330,104 370,106 C410,108 450,112 480,110"
          fill="none"
          stroke="#52525b"
          stroke-width="1.5"
          stroke-dasharray="4 4"
        />
      </svg>
    </div>
  );
}

function Pane() {
  return <div class="h-40 animate-pulse rounded-2xl border border-white/[0.04] bg-white/[0.02]" />;
}

function Placeholder(props: { icon: Icon; label: string }) {
  return (
    <div class="grid h-[60vh] place-items-center">
      <div class="flex flex-col items-center gap-3 text-zinc-600">
        <props.icon size={28} />
        <span class="text-xs">{props.label} · 未接入</span>
      </div>
    </div>
  );
}
