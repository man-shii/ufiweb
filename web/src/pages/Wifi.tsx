import { For, Show, createSignal, onMount } from "solid-js";
import { Card, Btn, Input, Label, Note, Empty } from "../components/ui";
import { isolation, wifi, uplink as uplinkApi, type AP, type WifiState, type UplinkConfig } from "../lib/api";

export default function Wifi() {
  const [st, setSt] = createSignal<WifiState | null>(null);
  const [saved, setSaved] = createSignal<string[]>([]);
  const [aps, setAps] = createSignal<AP[]>([]);
  const [sel, setSel] = createSignal("");
  const [pw, setPw] = createSignal("");
  const [msg, setMsg] = createSignal("");
  const [err, setErr] = createSignal(false);
  const [uplink, setUplink] = createSignal(true);
  const [guard, setGuard] = createSignal<UplinkConfig>({ ap_fallback: true, timeout_sec: 90, health_check: true });
  const [isolated, setIsolated] = createSignal(false);
  const [apInfo, setApInfo] = createSignal<{ ssid: string; password: string; addr: string } | null>(null);

  const load = async () => {
    const r = await wifi.status();
    setSt(r.status);
    setIsolated((await isolation.get()).enabled);
    setSaved((r.saved || []).filter((s) => s !== "ufiweb-ap"));
    try {
      setGuard(await uplinkApi.get());
    } catch {
      /* ignore */
    }
    try {
      setApInfo(await wifi.apInfo());
    } catch {
      /* AP info requires admin */
    }
  };
  onMount(load);

  const apMode = () => st()?.ssid === "ufiweb-ap";
  const nearby = () => aps().filter((a) => !a.active && a.ssid && a.ssid !== "ufiweb-ap");

  const scan = async () => {
    setErr(false);
    setMsg("扫描中…");
    try {
      const r = await wifi.scan();
      setAps(r.items || []);
      setMsg(nearby().length ? "" : "未发现周边网络");
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  const act = async (p: Promise<unknown>, ok: string) => {
    setErr(false);
    try {
      await p;
      setMsg(ok);
      setTimeout(load, 1000);
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  const connect = async () => {
    setErr(false);
    setMsg(uplink() ? "正在关闭热点并连接上游…" : "连接中…");
    try {
      await wifi.connect(sel(), pw(), uplink());
      setMsg(uplink() ? "已连接上游（热点已关闭）" : "已连接");
      load();
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  const saveGuard = async () => {
    try {
      await uplinkApi.save(guard());
      setMsg("上行守护已保存");
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  return (
    <div class="grid gap-4 lg:grid-cols-2">
      <Card
        title="Wi-Fi"
        right={
          <div class="flex gap-2">
            <Btn onClick={scan}>扫描</Btn>
            <Btn kind="danger" onClick={() => act(wifi.disconnect(), "已断开")}>
              断开
            </Btn>
          </div>
        }
      >
        <div class="flex items-baseline gap-2">
          <span class="text-lg font-semibold">{st()?.state === "connected" ? st()!.ssid : "未连接"}</span>
          <span class="text-[11px] text-zinc-600">{st()?.state ?? "—"}</span>
        </div>
        <div class="mt-3 flex gap-2">
          <Input value={sel()} onInput={setSel} placeholder="SSID" />
          <Input value={pw()} onInput={setPw} placeholder="密码" type="password" />
          <Btn kind="primary" onClick={connect} disabled={!sel()}>
            连接
          </Btn>
        </div>
        <label class="mt-2 flex items-center gap-2 text-[11px] text-zinc-400">
          <input type="checkbox" checked={uplink()} onChange={(e) => setUplink(e.currentTarget.checked)} />
          作为上行（关闭热点，供 USB/4G 共享）
        </label>
        <Note text={msg()} tone={err() ? "err" : "ok"} />
        <Show when={apMode()}>
          <p class="mt-2 text-[10px] text-amber-400/80">热点开启时无线网卡无法扫描周边，可先停止热点再扫描</p>
        </Show>
        <Show when={saved().length}>
          <div class="mt-3 flex flex-wrap gap-1 text-[10px] text-zinc-500">
            <For each={saved()}>{(s) => <span class="rounded bg-white/[0.04] px-1.5 py-0.5">{s}</span>}</For>
          </div>
        </Show>
      </Card>

      <Card title="热点" right={<span class="text-[10px] text-zinc-600">192.168.4.1</span>}>
        <div class="flex gap-2">
          <Btn onClick={() => act(wifi.ap("start"), "热点已启动")}>启动</Btn>
          <Btn kind="danger" onClick={() => act(wifi.ap("stop"), "热点已停止")}>
            停止
          </Btn>
        </div>
        <Show when={apInfo()}>
          <div class="mt-3 flex items-start gap-3">
            <img
              alt="WiFi QR"
              class="h-24 w-24 rounded-lg bg-white p-1"
              src={`/api/qr?text=${encodeURIComponent(`WIFI:T:WPA;S:${apInfo()!.ssid};P:${apInfo()!.password};;`)}`}
            />
            <div class="min-w-0 text-[10px] text-zinc-500">
              <p>SSID <span class="font-mono text-zinc-300">{apInfo()!.ssid}</span></p>
              <p class="mt-1">密码 <span class="font-mono text-zinc-300">{apInfo()!.password}</span></p>
              <p class="mt-1 text-zinc-600">手机扫码直连</p>
            </div>
          </div>
        </Show>
        <p class="mt-3 text-[11px] text-zinc-600">无 Wi-Fi 配置时开机自动启动</p>
      </Card>

      <Card title="上行守护">
        <label class="flex items-center gap-2 text-[11px] text-zinc-400">
          <input
            type="checkbox"
            checked={guard().ap_fallback}
            onChange={(e) => setGuard({ ...guard(), ap_fallback: e.currentTarget.checked })}
          />
          上行掉线自动回退热点
        </label>
        <label class="mt-2 flex items-center gap-2 text-[11px] text-zinc-400">
          <input
            type="checkbox"
            checked={guard().health_check}
            onChange={(e) => setGuard({ ...guard(), health_check: e.currentTarget.checked })}
          />
          ICMP 健康检查（失败先重连 WiFi，再回退热点）
        </label>
        <label class="mt-2 flex items-center gap-2 text-[11px] text-zinc-400">
          <input
            type="checkbox"
            checked={isolated()}
            onChange={async (e) => {
              const v = e.currentTarget.checked;
              setIsolated(v);
              try {
                await isolation.set(v);
                setMsg(v ? "AP 客户端隔离已开启" : "AP 客户端隔离已关闭");
              } catch (err) {
                setMsg((err as Error).message);
              }
            }}
          />
          AP 客户端隔离（同一接口客户端互访阻断）
        </label>
        <div class="mt-2 flex items-center gap-2 text-[11px] text-zinc-500">
          超时
          <Input
            value={String(guard().timeout_sec)}
            onInput={(v) => setGuard({ ...guard(), timeout_sec: Number(v) || 90 })}
            class="!h-8 !w-20"
          />
          秒
          <Btn class="ml-auto" onClick={saveGuard}>
            保存
          </Btn>
        </div>
        <p class="mt-2 text-[10px] text-zinc-600">仅在没有默认路由且热点未开启时触发</p>
      </Card>

      <Card title="附近网络" class="lg:col-span-2">
        <Show when={nearby().length} fallback={<Empty text={apMode() ? "热点开启中，停止后可扫描周边" : "无扫描结果"} />}>
          <div class="grid gap-1 sm:grid-cols-2">
            <For each={nearby()}>
              {(ap) => (
                <button
                  onClick={() => setSel(ap.ssid)}
                  class={`flex items-center gap-2 rounded-lg px-2 py-2 text-left text-xs transition ${
                    sel() === ap.ssid ? "bg-emerald-400/10 text-emerald-300" : "text-zinc-400 hover:bg-white/[0.03]"
                  }`}
                >
                  <span class="truncate">{ap.ssid}</span>
                  <span class="num ml-auto text-zinc-600">{ap.signal}</span>
                  <span class="text-[10px] text-zinc-600">{ap.security || "OPEN"}</span>
                </button>
              )}
            </For>
          </div>
        </Show>
      </Card>
    </div>
  );
}
