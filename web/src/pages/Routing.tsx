import { For, Show, createSignal, onMount } from "solid-js";
import { Card, Btn, Input, Label, Note, Empty } from "../components/ui";
import { routing, type RoutingConfig } from "../lib/api";

type Fwd = { proto: string; listen: number; to: string };

export default function Routing() {
  const [uplink, setUplink] = createSignal("wwan0");
  const [nat, setNat] = createSignal(true);
  const [fwd, setFwd] = createSignal<Fwd[]>([]);
  const [status, setStatus] = createSignal("");
  const [msg, setMsg] = createSignal("");
  const [err, setErr] = createSignal(false);
  const [host, setHost] = createSignal("1.1.1.1");
  const [port, setPort] = createSignal("443");
  const [diag, setDiag] = createSignal("");

  const load = async () => {
    const r = await routing.get();
    setUplink(r.config.uplink || "wwan0");
    setNat(r.config.nat);
    setFwd(r.config.forwards || []);
    setStatus(r.status || "");
  };
  onMount(load);

  const apply = async () => {
    setErr(false);
    try {
      const c: RoutingConfig = { uplink: uplink(), nat: nat(), forwards: fwd() };
      await routing.save(c);
      setMsg("已应用");
      load();
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  return (
    <div class="space-y-4">
      <Card
        title="出口 / NAT"
        right={
          <Btn kind="primary" onClick={apply}>
            应用
          </Btn>
        }
      >
        <div class="flex flex-wrap items-end gap-3">
          <div class="w-40">
            <Label>出口接口</Label>
            <Input value={uplink()} onInput={setUplink} placeholder="wwan0" />
          </div>
          <label class="flex h-9 items-center gap-2 text-xs text-zinc-400">
            <input type="checkbox" checked={nat()} onChange={(e) => setNat(e.currentTarget.checked)} />
            NAT 共享
          </label>
        </div>
        <Note text={msg()} tone={err() ? "err" : "ok"} />
      </Card>

      <Card
        title="端口转发"
        right={
          <Btn onClick={() => setFwd([...fwd(), { proto: "tcp", listen: 8081, to: "192.168.4.10:80" }])}>
            添加
          </Btn>
        }
      >
        <Show when={fwd().length} fallback={<Empty text="无规则" />}>
          <div class="space-y-2">
            <For each={fwd()}>
              {(f, i) => (
                <div class="flex items-center gap-2">
                  <select
                    value={f.proto}
                    onChange={(e) => {
                      const next = [...fwd()];
                      next[i()] = { ...f, proto: e.currentTarget.value };
                      setFwd(next);
                    }}
                    class="h-9 rounded-lg border border-white/10 bg-black/20 px-2 text-xs"
                  >
                    <option value="tcp">tcp</option>
                    <option value="udp">udp</option>
                  </select>
                  <Input
                    value={String(f.listen)}
                    onInput={(v) => {
                      const next = [...fwd()];
                      next[i()] = { ...f, listen: Number(v) || 0 };
                      setFwd(next);
                    }}
                    class="!w-24"
                  />
                  <Input
                    value={f.to}
                    onInput={(v) => {
                      const next = [...fwd()];
                      next[i()] = { ...f, to: v };
                      setFwd(next);
                    }}
                  />
                  <Btn kind="danger" onClick={() => setFwd(fwd().filter((_, j) => j !== i()))}>
                    删除
                  </Btn>
                </div>
              )}
            </For>
          </div>
        </Show>
      </Card>

      <Card title="诊断">
        <div class="flex gap-2">
          <Input value={host()} onInput={setHost} placeholder="主机" />
          <Input value={port()} onInput={setPort} placeholder="端口" class="!w-24" />
          <Btn
            onClick={async () => {
              const r = await routing.diagnose(host(), Number(port()));
              setDiag(r.ok ? `${r.ms} ms` : r.error || "失败");
            }}
          >
            检测
          </Btn>
        </div>
        <Show when={diag()}>
          <p class="mt-2 text-[11px] text-zinc-400">{diag()}</p>
        </Show>
        <Show when={status()}>
          <pre class="mt-3 max-h-40 overflow-auto rounded-lg bg-black/20 p-2 text-[10px] text-zinc-600">{status()}</pre>
        </Show>
      </Card>
    </div>
  );
}
