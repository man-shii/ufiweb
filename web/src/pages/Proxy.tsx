import { For, Show, createSignal, onMount } from "solid-js";
import { Card, Btn, Input, Note, Empty } from "../components/ui";
import { proxy, subAuto, type SubAuto, type WireGuardConfig } from "../lib/api";

type Tab = "overview" | "proxies" | "rules" | "conns" | "logs" | "wg" | "config";

export default function ProxyPage() {
  const [tab, setTab] = createSignal<Tab>("overview");
  const [ov, setOv] = createSignal<any>(null);
  const [groups, setGroups] = createSignal<any[]>([]);
  const [providers, setProviders] = createSignal<any[]>([]);
  const [rules, setRules] = createSignal<any[]>([]);
  const [conns, setConns] = createSignal<any[]>([]);
  const [logs, setLogs] = createSignal<any[]>([]);
  const [wgPub, setWgPub] = createSignal("");
  const [tun, setTun] = createSignal(false);
  const [transparent, setTransparent] = createSignal(false);
  const [subURL, setSubURL] = createSignal("");
  const [auto, setAuto] = createSignal<SubAuto>({ enabled: false, url: "", hours: 6, last_ok: 0, last_error: "" });
  const [wg, setWg] = createSignal<WireGuardConfig>({
    enabled: false,
    server: "",
    port: 51820,
    private_key: "",
    peer_public_key: "",
    psk: "",
    address: "",
    dns: "1.1.1.1",
    mtu: 1420,
    mode: "rule",
    rules: "MATCH,UFIWeb-WG",
    redirect: false,
  });
  const [yaml, setYaml] = createSignal("");
  const [delays, setDelays] = createSignal<Record<string, number>>({});
  const [mode, setMode] = createSignal("rule");
  const [mixed, setMixed] = createSignal("7890");
  const [lan, setLan] = createSignal(false);
  const [msg, setMsg] = createSignal("");
  const [err, setErr] = createSignal(false);

  const fail = (e: unknown) => {
    setErr(true);
    setMsg((e as Error).message);
  };

  const loadOverview = async () => {
    try {
      const o = await proxy.overview();
      setOv(o);
      setMode(o.configs?.mode ?? "rule");
      setMixed(String(o.configs?.["mixed-port"] ?? 7890));
      setLan(!!o.configs?.["allow-lan"]);
    } catch (e) {
      fail(e);
    }
  };
  const loadGroups = async () => {
    try {
      const r = await proxy.proxies();
      setGroups(Object.values(r.proxies || {}).filter((p: any) => Array.isArray(p.all)));
      const pr = await proxy.providers();
      setProviders(Object.values(pr.providers || {}));
    } catch (e) {
      fail(e);
    }
  };
  const loadRules = async () => {
    try {
      const r = await proxy.rules();
      setRules(r.rules || []);
    } catch (e) {
      fail(e);
    }
  };
  const loadConns = async () => {
    try {
      const r = await proxy.connections();
      setConns(r.connections || []);
    } catch (e) {
      fail(e);
    }
  };
  const loadLogs = async () => {
    try {
      const r = await proxy.logs("info");
      setLogs(r.items || []);
    } catch (e) {
      fail(e);
    }
  };
  const loadYaml = async () => {
    try {
      setYaml((await proxy.config()).yaml);
    } catch (e) {
      fail(e);
    }
  };
  const loadWG = async () => {
    try {
      const r = await proxy.wireguard.get();
      setWg(r.config);
      setWgPub(r.public_key || "");
    } catch (e) {
      fail(e);
    }
  };
  const applyWG = async () => {
    setErr(false);
    try {
      await proxy.wireguard.save(wg());
      setMsg(wg().enabled ? "WireGuard 已应用" : "WireGuard 已关闭");
      await loadWG();
    } catch (e) {
      fail(e);
    }
  };
  const genKeys = async () => {
    try {
      const k = await proxy.wireguard.keygen();
      setWg({ ...wg(), private_key: k.private_key });
      setWgPub(k.public_key);
      setMsg("已生成密钥对");
    } catch (e) {
      fail(e);
    }
  };

  onMount(async () => {
    await loadOverview();
    await loadGroups();
    try {
      setTun((await proxy.tun()).enabled);
      setTransparent((await proxy.transparent()).enabled);
      setAuto(await subAuto.get());
    } catch {
      /* ignore */
    }
  });

  const pick = async (group: string, name: string) => {
    setErr(false);
    try {
      await proxy.select(group, name);
      setMsg(`${group} → ${name}`);
      await loadGroups();
    } catch (e) {
      fail(e);
    }
  };
  const test = async (name: string) => {
    try {
      const r = await proxy.delay(name);
      setDelays({ ...delays(), [name]: r.delay });
    } catch (e) {
      fail(e);
    }
  };
  const applyRuntime = async () => {
    setErr(false);
    try {
      await proxy.patchRuntime({
        mode: mode(),
        "mixed-port": Number(mixed()),
        "allow-lan": lan(),
      });
      setMsg("运行时配置已应用");
      await loadOverview();
    } catch (e) {
      fail(e);
    }
  };
  const saveYaml = async () => {
    setErr(false);
    try {
      await proxy.save(yaml());
      await proxy.reload();
      setMsg("配置已保存并重载");
    } catch (e) {
      fail(e);
    }
  };
  const tabs: [Tab, string][] = [
    ["overview", "概览"],
    ["proxies", "节点"],
    ["rules", "规则"],
    ["conns", "连接"],
    ["logs", "日志"],
    ["wg", "WireGuard"],
    ["config", "配置"],
  ];

  return (
    <div class="space-y-4">
      <div class="flex flex-wrap gap-1 rounded-xl border border-white/[0.06] bg-white/[0.02] p-1">
        <For each={tabs}>
          {([id, label]) => (
            <button
              onClick={() => {
                setTab(id);
                if (id === "rules") loadRules();
                if (id === "conns") loadConns();
                if (id === "logs") loadLogs();
                if (id === "wg") loadWG();
                if (id === "config") loadYaml();
                if (id === "proxies") loadGroups();
              }}
              class={`rounded-lg px-3 py-1.5 text-xs transition ${
                tab() === id ? "bg-white/[0.08] text-white" : "text-zinc-500 hover:text-zinc-300"
              }`}
            >
              {label}
            </button>
          )}
        </For>
        <span class="ml-auto self-center pr-2 text-[10px] text-zinc-600">
          {ov()?.version?.version || "mihomo"}
        </span>
      </div>

      <Show when={tab() === "overview"}>
        <div class="grid gap-4 lg:grid-cols-3">
          <Card title="运行状态" class="lg:col-span-2">
            <div class="grid grid-cols-2 gap-3 text-xs sm:grid-cols-4">
              <div>
                <div class="text-[10px] text-zinc-600">模式</div>
                <div class="mt-1">{ov()?.configs?.mode ?? "—"}</div>
              </div>
              <div>
                <div class="text-[10px] text-zinc-600">混合端口</div>
                <div class="num mt-1">{ov()?.configs?.["mixed-port"] ?? "—"}</div>
              </div>
              <div>
                <div class="text-[10px] text-zinc-600">允许局域网</div>
                <div class="mt-1">{ov()?.configs?.["allow-lan"] ? "是" : "否"}</div>
              </div>
              <div>
                <div class="text-[10px] text-zinc-600">活动连接</div>
                <div class="num mt-1">{ov()?.connections ?? 0}</div>
              </div>
              <div>
                <div class="text-[10px] text-zinc-600">上传</div>
                <div class="num mt-1">{fmtBytes(ov()?.traffic?.up)}</div>
              </div>
              <div>
                <div class="text-[10px] text-zinc-600">下载</div>
                <div class="num mt-1">{fmtBytes(ov()?.traffic?.down)}</div>
              </div>
            </div>
          </Card>

          <Card title="运行时">
            <div class="space-y-2">
              <label class="block text-[10px] text-zinc-600">
                模式
                <select
                  value={mode()}
                  onChange={(e) => setMode(e.currentTarget.value)}
                  class="mt-1 h-8 w-full rounded-lg border border-white/10 bg-black/20 px-2 text-xs"
                >
                  <option value="rule">rule</option>
                  <option value="global">global</option>
                  <option value="direct">direct</option>
                </select>
              </label>
              <Input value={mixed()} onInput={setMixed} placeholder="mixed-port" />
              <label class="flex items-center gap-2 text-xs text-zinc-400">
                <input type="checkbox" checked={lan()} onChange={(e) => setLan(e.currentTarget.checked)} />
                允许局域网
              </label>
              <label class="flex items-center gap-2 text-xs text-zinc-400">
                <input
                  type="checkbox"
                  checked={tun()}
                  onChange={async (e) => {
                    const v = e.currentTarget.checked;
                    try {
                      await proxy.setTun(v);
                      setTun(v);
                      setMsg(v ? "TUN 已开启" : "TUN 已关闭");
                    } catch (err) {
                      fail(err);
                      setTun(!v);
                    }
                  }}
                />
                TUN 模式
              </label>
              <label class="flex items-center gap-2 text-[11px] text-zinc-400">
                <input
                  type="checkbox"
                  checked={transparent()}
                  onChange={async (e) => {
                    const v = e.currentTarget.checked;
                    try {
                      await proxy.setTransparent(v);
                      setTransparent(v);
                      setMsg(v ? "透明代理（redir）已开启" : "透明代理已关闭");
                    } catch (err) {
                      fail(err);
                      setTransparent(!v);
                    }
                  }}
                />
                透明代理（redir，无需 TUN）
              </label>
              <Btn kind="primary" onClick={applyRuntime}>
                应用
              </Btn>
            </div>
          </Card>
        </div>
      </Show>

      <Show when={tab() === "proxies"}>
        <div class="space-y-3">
          <Show when={groups().length} fallback={<Empty text="没有代理组" />}>
            <For each={groups()}>
              {(g) => (
                <Card
                  title={`${g.name} · ${g.type}`}
                  right={
                    <div class="flex items-center gap-2 text-[10px] text-zinc-500">
                      <span>当前 {g.now || "—"}</span>
                      <Show when={g.now}>
                        <Btn onClick={() => test(g.now)}>延迟</Btn>
                      </Show>
                    </div>
                  }
                >
                  <div class="flex flex-wrap gap-1">
                    <For each={g.all || []}>
                      {(name: string) => (
                        <button
                          onClick={() => pick(g.name, name)}
                          class={`rounded-lg px-2 py-1 text-[11px] ${
                            g.now === name
                              ? "bg-emerald-400/10 text-emerald-300"
                              : "bg-black/20 text-zinc-400 hover:bg-white/[0.04]"
                          }`}
                        >
                          {name}
                          <Show when={delays()[name] !== undefined}>
                            <span class="num ml-1 text-[10px] text-zinc-500">{delays()[name]}ms</span>
                          </Show>
                        </button>
                      )}
                    </For>
                  </div>
                </Card>
              )}
            </For>
          </Show>

          <Show when={providers().length}>
            <Card title="订阅 / Provider">
              <div class="divide-y divide-white/[0.04]">
                <For each={providers()}>
                  {(p) => (
                    <div class="flex items-center gap-2 py-2 text-xs">
                      <span class="truncate text-zinc-300">{p.name}</span>
                      <span class="text-[10px] text-zinc-600">{p.vehicleType || p.type}</span>
                      <Btn class="ml-auto" onClick={() => proxy.providerAction(p.name, "update").then(loadGroups)}>
                        更新
                      </Btn>
                      <Btn onClick={() => proxy.providerAction(p.name, "healthcheck")}>测速</Btn>
                    </div>
                  )}
                </For>
              </div>
            </Card>
          </Show>
          <Note text={msg()} tone={err() ? "err" : "ok"} />
        </div>
      </Show>

      <Show when={tab() === "rules"}>
        <Card title={`规则 ${rules().length}`} right={<Btn onClick={loadRules}>刷新</Btn>}>
          <Show when={rules().length} fallback={<Empty text="没有规则" />}>
            <div class="max-h-[60vh] divide-y divide-white/[0.04] overflow-auto">
              <For each={rules()}>
                {(r) => (
                  <div class="flex items-center gap-2 py-1.5 text-[11px]">
                    <span class="w-32 shrink-0 text-zinc-500">{r.type}</span>
                    <span class="truncate text-zinc-400">{r.payload}</span>
                    <span class="ml-auto text-zinc-300">{r.proxy}</span>
                  </div>
                )}
              </For>
            </div>
          </Show>
        </Card>
      </Show>

      <Show when={tab() === "conns"}>
        <Card
          title={`连接 ${conns().length}`}
          right={
            <div class="flex gap-2">
              <Btn onClick={loadConns}>刷新</Btn>
              <Btn kind="danger" onClick={() => proxy.closeConnections().then(loadConns)}>
                全部关闭
              </Btn>
            </div>
          }
        >
          <Show when={conns().length} fallback={<Empty text="没有活动连接" />}>
            <div class="max-h-[60vh] divide-y divide-white/[0.04] overflow-auto">
              <For each={conns()}>
                {(c) => (
                  <div class="flex items-center gap-2 py-1.5 text-[11px]">
                    <span class="w-14 shrink-0 text-zinc-500">{c.metadata?.network || "-"}</span>
                    <span class="truncate text-zinc-300">
                      {c.metadata?.host || c.metadata?.destinationIP}:{c.metadata?.destinationPort}
                    </span>
                    <span class="ml-auto text-zinc-500">{c.chains?.join(" → ")}</span>
                    <button class="text-rose-400/80" onClick={() => proxy.closeConnections(c.id).then(loadConns)}>
                      关闭
                    </button>
                  </div>
                )}
              </For>
            </div>
          </Show>
        </Card>
      </Show>

      <Show when={tab() === "logs"}>
        <Card
          title="日志"
          right={
            <div class="flex gap-2">
              <Btn onClick={loadLogs}>刷新</Btn>
            </div>
          }
        >
          <Show when={logs().length} fallback={<Empty text="暂无日志（采样 2 秒）" />}>
            <pre class="h-[55vh] overflow-auto rounded-xl bg-black/30 p-2 text-[10px] leading-relaxed text-zinc-500">
              {logs()
                .map((l) => `${l.time || ""} ${l.level || ""} ${l.payload || ""}`)
                .join("\n")}
            </pre>
          </Show>
        </Card>
      </Show>

      <Show when={tab() === "wg"}>
        <div class="grid gap-4 lg:grid-cols-2">
          <Card
            title="WireGuard 出站"
            right={
              <label class="flex items-center gap-2 text-[10px] text-zinc-500">
                <input
                  type="checkbox"
                  checked={wg().enabled}
                  onChange={(e) => setWg({ ...wg(), enabled: e.currentTarget.checked })}
                />
                启用
              </label>
            }
          >
            <div class="grid grid-cols-2 gap-2">
              <label class="col-span-2 text-[10px] text-zinc-600">
                服务器
                <Input value={wg().server} onInput={(v) => setWg({ ...wg(), server: v })} placeholder="vpn.example.com" />
              </label>
              <label class="text-[10px] text-zinc-600">
                端口
                <Input
                  value={String(wg().port)}
                  onInput={(v) => setWg({ ...wg(), port: Number(v) || 51820 })}
                />
              </label>
              <label class="text-[10px] text-zinc-600">
                本机地址
                <Input value={wg().address} onInput={(v) => setWg({ ...wg(), address: v })} placeholder="10.0.0.2/32" />
              </label>
              <label class="col-span-2 text-[10px] text-zinc-600">
                私钥
                <textarea
                  value={wg().private_key}
                  onInput={(e) => setWg({ ...wg(), private_key: e.currentTarget.value })}
                  class="mt-1 h-16 w-full resize-none rounded-lg border border-white/10 bg-black/20 p-2 font-mono text-[10px] text-zinc-400"
                />
              </label>
              <label class="col-span-2 text-[10px] text-zinc-600">
                本机公钥（加到服务器 peers）
                <input
                  readOnly
                  value={wgPub()}
                  class="mt-1 h-8 w-full rounded-lg border border-white/10 bg-black/20 px-2 font-mono text-[10px] text-zinc-400"
                />
              </label>
              <label class="col-span-2 text-[10px] text-zinc-600">
                对端公钥
                <Input
                  value={wg().peer_public_key}
                  onInput={(v) => setWg({ ...wg(), peer_public_key: v })}
                  placeholder="服务器公钥"
                />
              </label>
              <label class="col-span-2 text-[10px] text-zinc-600">
                预共享密钥（可选）
                <Input value={wg().psk} onInput={(v) => setWg({ ...wg(), psk: v })} />
              </label>
              <label class="text-[10px] text-zinc-600">
                MTU
                <Input value={String(wg().mtu)} onInput={(v) => setWg({ ...wg(), mtu: Number(v) || 1420 })} />
              </label>
              <label class="text-[10px] text-zinc-600">
                模式
                <select
                  value={wg().mode}
                  onChange={(e) => setWg({ ...wg(), mode: e.currentTarget.value as "rule" | "global" })}
                  class="mt-1 h-8 w-full rounded-lg border border-white/10 bg-black/20 px-2 text-xs"
                >
                  <option value="rule">rule（按规则）</option>
                  <option value="global">global（全部）</option>
                </select>
              </label>
              <label class="col-span-2 text-[10px] text-zinc-600">
                规则（每行一条）
                <textarea
                  value={wg().rules}
                  onInput={(e) => setWg({ ...wg(), rules: e.currentTarget.value })}
                  class="mt-1 h-20 w-full resize-none rounded-lg border border-white/10 bg-black/20 p-2 font-mono text-[10px] text-zinc-400"
                />
              </label>
              <label class="col-span-2 flex items-center gap-2 text-[11px] text-zinc-400">
                <input
                  type="checkbox"
                  checked={wg().redirect}
                  onChange={(e) => setWg({ ...wg(), redirect: e.currentTarget.checked })}
                />
                接管热点（wlan0）TCP/DNS 流量
              </label>
            </div>
            <div class="mt-3 flex gap-2">
              <Btn onClick={genKeys}>生成密钥</Btn>
              <Btn kind="primary" onClick={applyWG}>
                应用
              </Btn>
              <Btn onClick={() => setWg({ ...wg(), enabled: false })}>仅关闭</Btn>
            </div>
            <Note text={msg()} tone={err() ? "err" : "ok"} />
          </Card>
          <Card title="说明">
            <p class="text-[11px] leading-relaxed text-zinc-500">
              mihomo 原生 WireGuard 出站，不依赖内核模块。服务器端需配置本机公钥与 AllowedIPs。
              开启「接管热点」后，Windows 连接设备热点时 TCP/DNS 会经 mihomo 规则转到 WireGuard。
            </p>
            <p class="mt-3 text-[10px] text-zinc-600">
              生成密钥后，本机公钥会显示在提示中；把它加到服务器 peers。
            </p>
          </Card>
        </div>
      </Show>

      <Show when={tab() === "config"}>
        <Card
          title="config.yaml"
          right={
            <div class="flex gap-2">
              <Btn onClick={loadYaml}>重载文件</Btn>
              <Btn kind="primary" onClick={saveYaml}>
                保存并重启
              </Btn>
            </div>
          }
        >
          <div class="mb-2 flex gap-2">
            <Input value={subURL()} onInput={setSubURL} placeholder="订阅 URL（mihomo/clash YAML）" />            <Btn
              onClick={async () => {
                try {
                  await proxy.subscription(subURL());
                  setMsg("订阅已导入并重载");
                  await loadYaml();
                  await loadGroups();
                } catch (e) {
                  fail(e);
                }
              }}
            >
              导入订阅
            </Btn>
            <a
              href={`/api/qr?text=${encodeURIComponent(subURL())}`}
              target="_blank"
              rel="noreferrer"
              class="inline-flex h-8 items-center rounded-lg border border-white/10 px-3 text-xs text-zinc-300"
            >
              二维码
            </a>
          </div>
          <div class="mb-2 border-t border-white/[0.06] pt-2">
            <label class="flex items-center gap-2 text-[11px] text-zinc-400">
              <input
                type="checkbox"
                checked={auto().enabled}
                onChange={(e) => setAuto({ ...auto(), enabled: e.currentTarget.checked, url: subURL() })}
              />
              自动刷新订阅
            </label>
            <div class="mt-2 flex items-center gap-2">
              <Input value={String(auto().hours)} onInput={(v) => setAuto({ ...auto(), hours: Number(v) || 6 })} class="!h-8 !w-20" />
              <span class="text-[11px] text-zinc-500">小时</span>
              <Btn
                class="ml-auto"
                onClick={async () => {
                  try {
                    setAuto(await subAuto.save({ ...auto(), url: subURL() || auto().url }));
                    setMsg("订阅自动刷新已保存");
                  } catch (e) {
                    fail(e);
                  }
                }}
              >
                保存自动刷新
              </Btn>
            </div>
            <Show when={auto().last_error}>
              <p class="mt-1 text-[10px] text-rose-400">{auto().last_error}</p>
            </Show>
          </div>
          <textarea
            value={yaml()}
            onInput={(e) => setYaml(e.currentTarget.value)}
            spellcheck={false}
            class="h-[60vh] w-full resize-none rounded-xl border border-white/[0.06] bg-black/20 p-3 font-mono text-xs text-zinc-300 outline-none focus:border-emerald-400/30"
          />
          <Note text={msg()} tone={err() ? "err" : "ok"} />
        </Card>
      </Show>
    </div>
  );
}

function fmtBytes(n?: number) {
  if (!n) return "0";
  if (n > 1 << 30) return (n / (1 << 30)).toFixed(1) + "G";
  if (n > 1 << 20) return (n / (1 << 20)).toFixed(1) + "M";
  if (n > 1 << 10) return (n / (1 << 10)).toFixed(0) + "K";
  return String(n);
}
