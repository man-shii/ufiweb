import { For, Show, createSignal, onMount } from "solid-js";
import { Card, Btn, Input, Note, Empty } from "../components/ui";
import { cellular, type Modem, type APN } from "../lib/api";

export default function Cellular() {
  const [modem, setModem] = createSignal<Modem | null>(null);
  const [apns, setApns] = createSignal<APN[]>([]);
  const [name, setName] = createSignal("internet");
  const [apn, setApn] = createSignal("internet");
  const [user, setUser] = createSignal("");
  const [pass, setPass] = createSignal("");
  const [msg, setMsg] = createSignal("");
  const [err, setErr] = createSignal(false);
  const [sms, setSms] = createSignal<any[]>([]);
  const [number, setNumber] = createSignal("");
  const [text, setText] = createSignal("");
  const [ussd, setUssd] = createSignal("");
  const [ussdOut, setUssdOut] = createSignal("");
  const [limit, setLimit] = createSignal(0);
  const [cycle, setCycle] = createSignal(1);
  const [enforce, setEnforce] = createSignal(false);

  const load = async () => {
    const r = await cellular.status();
    setModem(r.modem);
    setApns(r.apns || []);
    try {
      const d = await cellular.data();
      setLimit(d.limit_gb);
      setCycle(d.cycle_day);
      setEnforce(d.enforce);
    } catch {
      /* ignore */
    }
    if (r.modem?.sim) {
      try {
        setSms((await cellular.sms()).items || []);
      } catch {
        /* ignore */
      }
    }
  };
  onMount(load);

  const save = async () => {
    setErr(false);
    try {
      await cellular.setAPN(name(), apn(), user(), pass());
      setMsg("APN 已保存");
      load();
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  return (
    <div class="grid gap-4 lg:grid-cols-2">
      <Card title="4G" right={<span class="text-[10px] text-zinc-600">{modem()?.sim ? "SIM" : "无 SIM"}</span>}>
        <div class="grid grid-cols-3 gap-3">
          <div>
            <div class="text-[10px] text-zinc-600">状态</div>
            <div class="mt-1 text-sm">{modem()?.state ?? "—"}</div>
          </div>
          <div>
            <div class="text-[10px] text-zinc-600">信号</div>
            <div class="num mt-1 text-sm">{modem()?.signal ?? 0}%</div>
          </div>
          <div>
            <div class="text-[10px] text-zinc-600">运营商</div>
            <div class="mt-1 truncate text-sm">{modem()?.operator || "—"}</div>
          </div>
        </div>
        <Show when={modem()?.reason}>
          <p class="mt-3 text-[11px] text-amber-400">{modem()!.reason}</p>
        </Show>
      </Card>

      <Card title="流量套餐">
        <div class="flex items-center gap-2">
          <span class="text-[11px] text-zinc-500">每月</span>
          <Input value={String(limit())} onInput={(v) => setLimit(Number(v) || 0)} class="!h-8 !w-20" />
          <span class="text-[11px] text-zinc-500">GB，账单日</span>
          <Input value={String(cycle())} onInput={(v) => setCycle(Number(v) || 1)} class="!h-8 !w-16" />
          <Btn
            class="ml-auto"
            onClick={async () => {
              try {
                await cellular.setData(limit(), cycle(), enforce());
                setMsg("流量套餐已保存");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            保存
          </Btn>
        </div>
        <p class="mt-2 text-[10px] text-zinc-600">仅记录配置；4G 用量在监控页 wwan0 查看。</p>
        <label class="mt-2 flex items-center gap-2 text-[11px] text-zinc-400">
          <input type="checkbox" checked={enforce()} onChange={(e) => setEnforce(e.currentTarget.checked)} />
          到量自动断网（阻断转发到 wlan0/wwan0，管理面不受影响）
        </label>
      </Card>

      <Card title="APN">
        <div class="grid grid-cols-2 gap-2">
          <Input value={name()} onInput={setName} placeholder="名称" />
          <Input value={apn()} onInput={setApn} placeholder="APN" />
          <Input value={user()} onInput={setUser} placeholder="用户名（可选）" />
          <Input value={pass()} onInput={setPass} placeholder="密码（可选）" type="password" />
        </div>
        <div class="mt-2 flex justify-end">
          <Btn kind="primary" onClick={save}>
            保存
          </Btn>
        </div>
        <Note text={msg()} tone={err() ? "err" : "ok"} />

        <Show when={apns().length} fallback={<Empty text="无 APN" />}>
          <div class="mt-3 divide-y divide-white/[0.04]">
            <For each={apns()}>
              {(a) => (
                <div class="flex items-center gap-3 py-2 text-xs">
                  <span class="text-zinc-300">{a.name}</span>
                  <span class="text-zinc-600">{a.apn}</span>
                  <Show when={a.active}>
                    <span class="text-[10px] text-emerald-400">active</span>
                  </Show>
                  <Btn
                    class="ml-auto"
                    onClick={() =>
                      cellular
                        .connect(a.name, true)
                        .then(load)
                        .catch((e) => {
                          setErr(true);
                          setMsg((e as Error).message);
                        })
                    }
                  >
                    连接
                  </Btn>
                </div>
              )}
            </For>
          </div>
        </Show>
      </Card>

      <Card title="短信 / USSD" right={<span class="text-[10px] text-zinc-600">{modem()?.sim ? "可用" : "需 SIM"}</span>}>
        <Show when={modem()?.sim} fallback={<p class="py-6 text-center text-[11px] text-zinc-600">插入 SIM 后可收发短信与 USSD</p>}>
          <div class="grid grid-cols-2 gap-2">
            <Input value={number()} onInput={setNumber} placeholder="号码" />
            <Input value={text()} onInput={setText} placeholder="短信内容" />
          </div>
          <div class="mt-2 flex justify-end">
            <Btn
              onClick={async () => {
                try {
                  await cellular.sendSMS(number(), text());
                  setMsg("短信已发送");
                  load();
                } catch (e) {
                  setErr(true);
                  setMsg((e as Error).message);
                }
              }}
            >
              发送短信
            </Btn>
          </div>
          <div class="mt-3 flex gap-2">
            <Input value={ussd()} onInput={setUssd} placeholder="USSD 代码，如 *100#" />
            <Btn
              onClick={async () => {
                try {
                  setUssdOut((await cellular.ussd(ussd())).output);
                } catch (e) {
                  setMsg((e as Error).message);
                }
              }}
            >
              发送
            </Btn>
          </div>
          <Show when={ussdOut()}>
            <pre class="mt-2 max-h-40 overflow-auto rounded-lg bg-black/30 p-2 text-[10px] text-zinc-400">{ussdOut()}</pre>
          </Show>
          <div class="mt-3 max-h-48 divide-y divide-white/[0.04] overflow-auto">
            <For each={sms()}>
              {(s) => (
                <div class="py-1.5 text-[11px]">
                  <span class="text-zinc-500">{s.number}</span>
                  <span class="ml-2 text-zinc-300">{s.text}</span>
                </div>
              )}
            </For>
          </div>
        </Show>
      </Card>
    </div>
  );
}
