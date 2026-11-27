import { For, Show, createSignal, onCleanup, onMount } from "solid-js";
import { Card, Empty } from "../components/ui";
import { clients, monitor, monitorHistory } from "../lib/api";

export default function MonitorPage() {
  const [m, setM] = createSignal<any>(null);
  const [hist, setHist] = createSignal<any[]>([]);
  const [rangeH, setRangeH] = createSignal(6);
  const [blocked, setBlocked] = createSignal<string[]>([]);
  const [qos, setQos] = createSignal<Record<string, { down_kbps: number; up_kbps: number }>>({});
  const [quotas, setQuotas] = createSignal<Record<string, { limit_gb: number }>>({});
  const load = async () => {
    try {
      setM(await monitor());
      setHist((await monitorHistory(rangeH())).items || []);
      setBlocked((await clients.get()).blocked || []);
      setQos((await clients.get()).qos || {});
      setQuotas((await clients.quotas()).quota || {});
    } catch {
      /* transient */
    }
  };
  onMount(() => {
    load();
    let es: EventSource | undefined;
    try {
      es = new EventSource("/api/monitor/stream");
      es.onmessage = (ev) => {
        try {
          setM(JSON.parse(ev.data));
        } catch {
          /* ignore */
        }
      };
    } catch {
      /* fall back to polling */
    }
    const t = setInterval(() => {
      if (!es || es.readyState === EventSource.CLOSED) load();
    }, 3000);
    onCleanup(() => {
      clearInterval(t);
      es?.close();
    });
  });

  const up = () => m()?.uplink?.iface || "未连接";
  const wifi = () => m()?.wifi || {};
  const modem = () => m()?.modem || {};

  return (
    <div class="space-y-4">
      <Show when={(m()?.alerts || []).length}>
        <div class="rounded-xl border border-amber-400/20 bg-amber-400/[0.06] px-3 py-2 text-[11px] text-amber-300/90">
          <For each={m()?.alerts}>{(a: string) => <span class="mr-3">⚠ {a}</span>}</For>
        </div>
      </Show>
      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card title="上行">
          <div class="text-sm text-zinc-200">{up()}</div>
          <div class="mt-1 text-[10px] text-zinc-600">
            网关 {m()?.uplink?.gateway || "—"}
          </div>
        </Card>
        <Card title="Wi‑Fi">
          <div class="truncate text-sm text-zinc-200">{wifi().ssid || "—"}</div>
          <div class="mt-1 text-[10px] text-zinc-600">{wifi().state || "未连接"}</div>
        </Card>
        <Card title="4G">
          <div class="text-sm text-zinc-200">{modem().operator || (modem().sim ? "已识别" : "无 SIM")}</div>
          <div class="mt-1 text-[10px] text-zinc-600">
            {modem().signal ? modem().signal + "%" : "—"}
          </div>
        </Card>
        <Card title="连接数">
          <div class="num text-lg text-zinc-100">{m()?.conntrack?.count ?? 0}</div>
          <div class="mt-1 text-[10px] text-zinc-600">
            {m()?.conntrack?.available ? "conntrack" : "conntrack 不可用"}
          </div>
        </Card>
        <Card title="4G 套餐">
          <div class="num text-sm text-zinc-200">
            {Number(m()?.quota?.used_gb || 0).toFixed(2)} / {m()?.quota?.limit_gb || 0} GB
          </div>
          <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-white/[0.06]">
            <div
              class="h-full rounded-full bg-emerald-400"
              style={{ width: `${Math.min(100, Number(m()?.quota?.percent || 0))}%` }}
            />
          </div>
        </Card>
      </div>

      <Card title="接口">
        <div class="divide-y divide-white/[0.04]">
          <For each={m()?.interfaces || []}>
            {(i: any) => (
              <div class="flex items-center gap-3 py-2 text-xs">
                <span class="w-16 font-mono text-zinc-400">{i.name}</span>
                <span class={`h-1.5 w-1.5 rounded-full ${i.up ? "bg-emerald-400" : "bg-zinc-600"}`} />
                <span class="w-28 text-zinc-500">{i.ip || "—"}</span>
                <span class="num ml-auto text-zinc-500">↓ {fmt(i.rx_bps)}/s</span>
                <span class="num w-24 text-right text-zinc-500">↑ {fmt(i.tx_bps)}/s</span>
                <span class="num hidden w-24 text-right text-zinc-700 sm:block">{fmt(i.rx)}</span>
              </div>
            )}
          </For>
        </div>
      </Card>

      <Card title="吞吐趋势">
        <Show when={hist().length > 1} fallback={<Empty text="采样中，每 60 秒一条" />}>
          <svg viewBox="0 0 600 120" class="h-32 w-full">
            <polyline
              fill="none"
              stroke="#34d399"
              stroke-width="2"
              points={hist()
                .map((s: any, i: number) => {
                  const vals = hist().map((x: any) => (x.ifaces?.wlan0?.rx || 0) + (x.ifaces?.wlan0?.tx || 0));
                  const max = Math.max(...vals, 1);
                  const v = (s.ifaces?.wlan0?.rx || 0) + (s.ifaces?.wlan0?.tx || 0);
                  return `${(i / Math.max(1, hist().length - 1)) * 600},${120 - (v / max) * 110}`;
                })
                .join(" ")}
            />
          </svg>
          <div class="mt-1 text-[10px] text-zinc-600">wlan0 累计流量（相对趋势）</div>
        </Show>
      </Card>

      <Card title="流量历史（最近采样）">
        <select
          class="mb-2 h-7 rounded-lg border border-white/10 bg-black/20 px-2 text-[10px] text-zinc-400"
          value={String(rangeH())}
          onChange={(e) => {
            setRangeH(Number(e.currentTarget.value) || 6);
            load();
          }}
        >
          <option value="6">6 小时</option>
          <option value="24">24 小时</option>
          <option value="72">3 天</option>
          <option value="168">7 天</option>
        </select>
        <Show when={hist().length} fallback={<Empty text="采样中，每 60 秒一条" />}>
          <div class="max-h-40 overflow-auto divide-y divide-white/[0.04]">
            <For each={hist().slice(-10).reverse()}>
              {(s: any) => (
                <div class="flex items-center gap-3 py-1 text-[10px] text-zinc-500">
                  <span class="num">{new Date(s.t * 1000).toLocaleTimeString()}</span>
                  <span class="num">wlan0 ↓{fmt(s.ifaces?.wlan0?.rx)} ↑{fmt(s.ifaces?.wlan0?.tx)}</span>
                  <span class="num ml-auto">usb0 ↓{fmt(s.ifaces?.usb0?.rx)} ↑{fmt(s.ifaces?.usb0?.tx)}</span>
                </div>
              )}
            </For>
          </div>
        </Show>
      </Card>

      <div class="grid gap-4 lg:grid-cols-2">
        <Card title={`客户端 ${(m()?.clients || []).length}`}>
          <Show when={(m()?.clients || []).length} fallback={<Empty text="暂无客户端" />}>
            <div class="max-h-80 overflow-auto">
              <table class="w-full text-left text-[11px]">
                <thead class="text-zinc-600">
                  <tr>
                    <th class="py-1">IP</th>
                    <th>MAC</th>
                    <th>主机</th>
                    <th>接口</th>
                    <th class="text-right">上行</th>
                    <th class="text-right">下行</th>
                    <th class="text-right">操作</th>
                  </tr>
                </thead>
                <tbody>
                  <For each={m()?.clients}>
                    {(c: any) => (
                      <tr class="border-t border-white/[0.04] text-zinc-400">
                        <td class="py-1 font-mono">{c.ip}</td>
                        <td class="font-mono">{c.mac}</td>
                        <td>{c.host || "—"}</td>
                        <td>{c.iface || "—"}</td>
                        <td class="num text-right">{fmt(c.up)}</td>
                        <td class="num text-right">{fmt(c.down)}</td>
                        <td class="text-right">
                          <button
                            class={blocked().includes(c.mac) ? "text-emerald-400" : "text-rose-400/80"}
                            onClick={async () => {
                              const next = !blocked().includes(c.mac);
                              const r = await clients.block(c.mac, next);
                              setBlocked(r.blocked || []);
                            }}
                          >
                            {blocked().includes(c.mac) ? "解封" : "封禁"}
                          </button>
                          <button
                            class="ml-2 text-amber-400/80"
                            onClick={async () => {
                              const cur = qos()[c.mac];
                              const d = window.prompt("下行限速 kbps（0=不限）", String(cur?.down_kbps || 0));
                              if (d === null) return;
                              const u = window.prompt("上行限速 kbps（0=不限）", String(cur?.up_kbps || 0));
                              if (u === null) return;
                              const r = await clients.qos(c.mac, Number(d) || 0, Number(u) || 0);
                              setQos(r.qos || {});
                            }}
                          >
                            限速
                          </button>
                          <button
                            class="ml-2 text-sky-400/80"
                            onClick={async () => {
                              const cur = quotas()[c.mac]?.limit_gb || 0;
                              const v = window.prompt("每月配额 GB（0=不限，reset 重置）", String(cur));
                              if (v === null) return;
                              const reset = v.trim().toLowerCase() === "reset";
                              const r = await clients.quota(c.mac, Number(v) || 0, reset);
                              setQuotas(r.quota || {});
                            }}
                          >
                            配额
                          </button>
                        </td>
                      </tr>
                    )}
                  </For>
                </tbody>
              </table>
            </div>
          </Show>
        </Card>

        <Card title="流量 Top">
          <Show when={(m()?.connections || []).length} fallback={<Empty text="暂无连接" />}>
            <div class="divide-y divide-white/[0.04]">
              <For each={m()?.connections}>
                {(c: any) => (
                  <div class="flex items-center gap-2 py-1.5 text-[11px]">
                    <span class="w-12 text-zinc-600">{c.proto}</span>
                    <span class="truncate text-zinc-400">{c.src}</span>
                    <span class="text-zinc-600">→</span>
                    <span class="truncate text-zinc-300">{c.dst}</span>
                    <span class="num ml-auto text-zinc-500">{fmt(c.bytes)}</span>
                  </div>
                )}
              </For>
            </div>
          </Show>
        </Card>
      </div>
    </div>
  );
}

function fmt(n?: number) {
  if (!n) return "0";
  if (n > 1 << 30) return (n / (1 << 30)).toFixed(1) + "G";
  if (n > 1 << 20) return (n / (1 << 20)).toFixed(1) + "M";
  if (n > 1 << 10) return (n / (1 << 10)).toFixed(0) + "K";
  return String(n);
}
