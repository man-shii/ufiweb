import { For, Show, createSignal, onMount } from "solid-js";
import { Card, Btn, Input, Label, Note } from "../components/ui";
import { remote, system, frp, wgServer, type RemoteConfig, type FRPConfig, type WGServerConfig } from "../lib/api";

export default function RemotePage() {
  const [cfg, setCfg] = createSignal<RemoteConfig>({
    enabled: false,
    host: "",
    port: 22,
    user: "root",
    remote_port: 18080,
    local_port: 8080,
    bind: "0.0.0.0",
  });
  const [pubkey, setPubkey] = createSignal("");
  const [active, setActive] = createSignal(false);
  const [msg, setMsg] = createSignal("");
  const [err, setErr] = createSignal(false);
  const [logs, setLogs] = createSignal("");
  const [frpCfg, setFrpCfg] = createSignal<FRPConfig>({
    enabled: false,
    server: "",
    port: 7000,
    token: "",
    remote_port: 18080,
    local_port: 8080,
  });
  const [wgCfg, setWgCfg] = createSignal<WGServerConfig>({
    enabled: false, listen_port: 51820, address: "10.66.66.1/24", peers: [], allow_internet: false,
  });
  const [wgServerPub, setWgServerPub] = createSignal("");
  const [wgName, setWgName] = createSignal("");
  const [wgEndpoint, setWgEndpoint] = createSignal("192.168.68.1");
  const [wgClientCfg, setWgClientCfg] = createSignal("");

  const load = async () => {
    try {
      const r = await remote.get();
      setCfg(r.config);
      setPubkey(r.pubkey);
      setActive(r.active);
      setFrpCfg(await frp.get());
      const w = await wgServer.get();
      setWgCfg(w.config);
      setWgServerPub(w.server_pubkey || "");
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };
  onMount(load);

  const save = async () => {
    setErr(false);
    try {
      await remote.save(cfg());
      setMsg(cfg().enabled ? "已保存，正在建立反向隧道" : "已保存，隧道已关闭");
      setTimeout(load, 1500);
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  const loadLogs = async () => {
    try {
      const r = await system.logs("ufiweb-remote", 80);
      setLogs((r.lines || []).join("\n"));
    } catch (e) {
      setMsg((e as Error).message);
    }
  };

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(pubkey());
      setMsg("公钥已复制");
    } catch {
      setMsg("复制失败，请手动选择");
    }
  };

  return (
    <div class="grid gap-4 lg:grid-cols-2">
      <Card
        title="反向 SSH"
        right={<span class={`text-[10px] ${active() ? "text-emerald-400" : "text-zinc-600"}`}>{active() ? "隧道运行中" : "未运行"}</span>}
      >
        <div class="grid grid-cols-2 gap-2">
          <div class="col-span-2">
            <Label>服务器</Label>
            <Input value={cfg().host} onInput={(v) => setCfg({ ...cfg(), host: v })} placeholder="example.com 或 IP" />
          </div>
          <div>
            <Label>SSH 端口</Label>
            <Input value={String(cfg().port)} onInput={(v) => setCfg({ ...cfg(), port: Number(v) || 22 })} />
          </div>
          <div>
            <Label>用户</Label>
            <Input value={cfg().user} onInput={(v) => setCfg({ ...cfg(), user: v })} />
          </div>
          <div>
            <Label>远程端口</Label>
            <Input
              value={String(cfg().remote_port)}
              onInput={(v) => setCfg({ ...cfg(), remote_port: Number(v) || 18080 })}
            />
          </div>
          <div>
            <Label>本地 Web 端口</Label>
            <Input
              value={String(cfg().local_port)}
              onInput={(v) => setCfg({ ...cfg(), local_port: Number(v) || 8080 })}
            />
          </div>
          <label class="col-span-2 flex items-center gap-2 text-xs text-zinc-400">
            <input
              type="checkbox"
              checked={cfg().enabled}
              onChange={(e) => setCfg({ ...cfg(), enabled: e.currentTarget.checked })}
            />
            启用反向隧道
          </label>
          <label class="col-span-2 flex items-center gap-2 text-[11px] text-zinc-500">
            绑定地址
            <select
              value={cfg().bind}
              onChange={(e) => setCfg({ ...cfg(), bind: e.currentTarget.value })}
              class="h-8 rounded-lg border border-white/10 bg-black/20 px-2 text-xs"
            >
              <option value="0.0.0.0">0.0.0.0（服务器需 GatewayPorts）</option>
              <option value="127.0.0.1">127.0.0.1（仅服务器本机）</option>
            </select>
          </label>
        </div>
        <div class="mt-3 flex gap-2">
          <Btn kind="primary" onClick={save}>
            保存
          </Btn>
          <Btn onClick={load}>刷新状态</Btn>
          <Btn onClick={loadLogs}>日志</Btn>
        </div>
        <Note text={msg()} tone={err() ? "err" : "ok"} />
        <p class="mt-3 text-[10px] text-zinc-600">
          服务器上把下面公钥加入 authorized_keys；远程访问 http://服务器:远程端口
        </p>
      </Card>

      <Card title="公钥" right={<Btn onClick={copy}>复制</Btn>}>        <textarea
          readOnly
          value={pubkey()}
          class="h-28 w-full resize-none rounded-xl border border-white/[0.06] bg-black/20 p-3 font-mono text-[10px] text-zinc-400"
        />
        <div class="mt-2 flex gap-2">
          <Btn onClick={load}>刷新</Btn>
          <Btn
            kind="danger"
            onClick={async () => {
              try {
                const r = await remote.keygen();
                setPubkey(r.pubkey);
                setMsg("已重置密钥，请到服务器更新 authorized_keys");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            重置密钥
          </Btn>
        </div>
        <Show when={logs()}>
          <pre class="mt-3 max-h-64 overflow-auto rounded-xl bg-black/30 p-2 text-[10px] text-zinc-500">{logs()}</pre>
        </Show>
      </Card>

      <Card title="FRP" right={<span class="text-[10px] text-zinc-600">{frpCfg().enabled ? "已启用" : "关闭"}</span>}>
        <div class="grid grid-cols-2 gap-2">
          <div class="col-span-2">
            <Label>frps 地址</Label>
            <Input value={frpCfg().server} onInput={(v) => setFrpCfg({ ...frpCfg(), server: v })} placeholder="frps.example.com" />
          </div>
          <div>
            <Label>frps 端口</Label>
            <Input value={String(frpCfg().port)} onInput={(v) => setFrpCfg({ ...frpCfg(), port: Number(v) || 7000 })} />
          </div>
          <div>
            <Label>Token</Label>
            <Input value={frpCfg().token} onInput={(v) => setFrpCfg({ ...frpCfg(), token: v })} type="password" />
          </div>
          <div>
            <Label>远程端口</Label>
            <Input
              value={String(frpCfg().remote_port)}
              onInput={(v) => setFrpCfg({ ...frpCfg(), remote_port: Number(v) || 18080 })}
            />
          </div>
          <div>
            <Label>本地 Web 端口</Label>
            <Input
              value={String(frpCfg().local_port)}
              onInput={(v) => setFrpCfg({ ...frpCfg(), local_port: Number(v) || 8080 })}
            />
          </div>
          <label class="col-span-2 flex items-center gap-2 text-xs text-zinc-400">
            <input
              type="checkbox"
              checked={frpCfg().enabled}
              onChange={(e) => setFrpCfg({ ...frpCfg(), enabled: e.currentTarget.checked })}
            />
            启用 frpc
          </label>
        </div>
        <div class="mt-3 flex gap-2">
          <Btn
            kind="primary"
            onClick={async () => {
              try {
                setFrpCfg(await frp.save(frpCfg()));
                setMsg(frpCfg().enabled ? "FRP 已启动" : "FRP 已关闭");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            保存
          </Btn>
        </div>
      </Card>

      <Card title="WireGuard 服务端" right={<span class="text-[10px] text-zinc-600">{wgCfg().enabled ? "已启用" : "关闭"}</span>}>
        <p class="text-[10px] text-zinc-600">服务端公钥</p>
        <input readOnly value={wgServerPub()} class="mt-1 h-8 w-full rounded-lg border border-white/10 bg-black/20 px-2 font-mono text-[9px] text-zinc-400" />
        <div class="mt-2 grid grid-cols-2 gap-2">
          <div>
            <Label>监听端口</Label>
            <Input value={String(wgCfg().listen_port)} onInput={(v) => setWgCfg({ ...wgCfg(), listen_port: Number(v) || 51820 })} />
          </div>
          <div>
            <Label>服务端地址</Label>
            <Input value={wgCfg().address} onInput={(v) => setWgCfg({ ...wgCfg(), address: v })} />
          </div>
          <label class="col-span-2 flex items-center gap-2 text-[11px] text-zinc-400">
            <input type="checkbox" checked={wgCfg().enabled} onChange={(e) => setWgCfg({ ...wgCfg(), enabled: e.currentTarget.checked })} />
            启用 wg0
          </label>
          <label class="col-span-2 flex items-center gap-2 text-[11px] text-zinc-400">
            <input type="checkbox" checked={wgCfg().allow_internet} onChange={(e) => setWgCfg({ ...wgCfg(), allow_internet: e.currentTarget.checked })} />
            允许客户端通过设备上网（NAT）
          </label>
        </div>
        <div class="mt-2 flex justify-end">
          <Btn
            onClick={async () => {
              try {
                const r = await wgServer.save(wgCfg());
                setWgCfg(r.config);
                setWgServerPub(r.server_pubkey || "");
                setMsg(r.config.enabled ? "WireGuard 已启动" : "WireGuard 已关闭");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            保存
          </Btn>
        </div>

        <div class="mt-4 border-t border-white/5 pt-3">
          <p class="text-[10px] text-zinc-500">客户端（{wgCfg().peers?.length || 0}）</p>
          <Show when={wgCfg().peers?.length} fallback={<p class="mt-1 text-[10px] text-zinc-600">暂无客户端</p>}>
            <div class="mt-1 space-y-1">
              <For each={wgCfg().peers}>
                {(p) => (
                  <div class="flex items-center justify-between rounded-lg bg-white/[0.03] px-2 py-1 text-[10px]">
                    <span class="truncate text-zinc-300">{p.name || "client"} · {p.ip}</span>
                    <button
                      class="ml-2 text-rose-300 hover:text-rose-200"
                      onClick={async () => {
                        try {
                          const r = await wgServer.removePeer(p.pubkey);
                          setWgCfg(r.config);
                          setMsg("客户端已删除");
                        } catch (e) {
                          setMsg((e as Error).message);
                        }
                      }}
                    >
                      删除
                    </button>
                  </div>
                )}
              </For>
            </div>
          </Show>
          <div class="mt-2 grid grid-cols-2 gap-2">
            <div>
              <Label>客户端名称</Label>
              <Input value={wgName()} onInput={setWgName} placeholder="phone" />
            </div>
            <div>
              <Label>公网 Endpoint</Label>
              <Input value={wgEndpoint()} onInput={setWgEndpoint} placeholder="vpn.example.com" />
            </div>
          </div>
          <div class="mt-2 flex justify-end">
            <Btn
              onClick={async () => {
                try {
                  const r = await wgServer.peer(wgName(), wgEndpoint());
                  setWgCfg(r.config);
                  setWgClientCfg(r.client_config);
                  setMsg("客户端已生成，配置仅显示一次");
                } catch (e) {
                  setMsg((e as Error).message);
                }
              }}
            >
              生成客户端配置
            </Btn>
          </div>
          <Show when={wgClientCfg()}>
            <div class="mt-2 flex items-start gap-3">
              <img
                alt="WireGuard QR"
                class="h-28 w-28 rounded-lg bg-white p-1"
                src={`/api/qr?text=${encodeURIComponent(wgClientCfg())}`}
              />
              <textarea
                readOnly
                value={wgClientCfg()}
                class="h-28 flex-1 rounded-lg border border-white/10 bg-black/20 p-2 font-mono text-[9px] text-zinc-400"
              />
            </div>
          </Show>
        </div>
      </Card>
    </div>
  );
}
