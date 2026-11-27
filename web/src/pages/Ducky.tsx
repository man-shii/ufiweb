import { For, Show, createEffect, createSignal, onCleanup, onMount } from "solid-js";
import { Card, Btn, Input, Label, Note, Empty } from "../components/ui";
import CodeEditor from "../components/CodeEditor";
import { ducky, type Payload, type DuckyStats, type AutoConfig } from "../lib/api";

const sample = `REM hello
DELAY 500
STRING Hello from UFIWeb
ENTER
`;

export default function Ducky() {
  const [items, setItems] = createSignal<Payload[]>([]);
  const [name, setName] = createSignal("hello");
  const [source, setSource] = createSignal(sample);
  const [stats, setStats] = createSignal<DuckyStats | null>(null);
  const [msg, setMsg] = createSignal("");
  const [err, setErr] = createSignal(false);
  const [running, setRunning] = createSignal(false);
  const [auto, setAuto] = createSignal<AutoConfig>({ enabled: false, payload: "", delay_ms: 1500, schedule: "" });
  const [autoState, setAutoState] = createSignal<any>(null);
  const [loot, setLoot] = createSignal(0);
  const [attackMode, setAttackMode] = createSignal("");
  const [history, setHistory] = createSignal<{ time: number; payload: string; ok: boolean; error: string }[]>([]);

  const load = async () => {
    try {
      const r = await ducky.list();
      setItems(r.items ?? []);
      const s = await ducky.state();
      setRunning(s.running);
      setLoot(s.loot_bytes || 0);
      setAttackMode(s.attackmode || "");
      const a = await ducky.auto();
      setAuto({ ...a.config, delay_ms: a.config.delay_ms ?? 1500 });
      setAutoState(a);
      setHistory((await ducky.history()).items ?? []);
      if (!a.config.payload && (r.items ?? []).length) {
        setAuto((c) => ({ ...c, payload: r.items[0].name }));
      }
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };
  onMount(load);
  onMount(() => {
    const t = setInterval(async () => {
      try {
        setAutoState(await ducky.auto());
      } catch {
        /* ignore */
      }
    }, 3000);
    onCleanup(() => clearInterval(t));
  });
  createEffect(() => {
    if (!running()) return;
    const t = setInterval(async () => {
      try {
        const s = await ducky.state();
        if (!s.running) {
          setRunning(false);
          setMsg("已完成");
        }
      } catch {
        /* ignore transient */
      }
    }, 1000);
    onCleanup(() => clearInterval(t));
  });

  const open = async (n: string) => {
    const r = await ducky.get(n);
    setName(n);
    setSource(r.content);
    setStats(null);
  };

  const validate = async () => {
    setErr(false);
    try {
      const r = await ducky.validate(source());
      if (!r.ok) throw new Error(r.error || "invalid");
      setStats(r.stats || null);
      setMsg("语法通过");
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  const save = async () => {
    setErr(false);
    try {
      await ducky.save(name(), source());
      setMsg("已保存");
      load();
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  const run = async () => {
    setErr(false);
    try {
      await ducky.run(source());
      setRunning(true);
      setMsg("运行中");
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  const stop = async () => {
    try {
      await ducky.stop();
      setRunning(false);
      setMsg("已停止");
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  const saveAuto = async () => {
    setErr(false);
    try {
      const r = await ducky.setAuto(auto());
      setAutoState(r);
      setMsg("自动运行已保存");
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  return (
    <div class="grid gap-4 lg:grid-cols-3">
      <Card title="脚本" class="lg:col-span-1">
        <Show when={items().length} fallback={<Empty text="无脚本" />}>
          <div class="max-h-[420px] space-y-1 overflow-auto">
            <For each={items()}>
              {(it) => (
                <button
                  onClick={() => open(it.name)}
                  class={`w-full truncate rounded-lg px-2 py-2 text-left text-xs transition ${
                    name() === it.name ? "bg-white/[0.06] text-white" : "text-zinc-400 hover:bg-white/[0.03]"
                  }`}
                >
                  {it.name}
                </button>
              )}
            </For>
          </div>
        </Show>
        <div class="mt-3 flex gap-2">
          <Input value={name()} onInput={setName} placeholder="文件名" class="!h-8" />
          <Btn onClick={save}>保存</Btn>
        </div>

        <div class="mt-4 space-y-2 border-t border-white/[0.06] pt-3">
          <div class="flex items-center gap-2">
            <span class="text-xs text-zinc-400">自动运行</span>
            <label class="ml-auto flex items-center gap-1 text-[10px] text-zinc-500">
              <input
                type="checkbox"
                checked={auto().enabled}
                onChange={(e) => setAuto({ ...auto(), enabled: e.currentTarget.checked })}
              />
              启用
            </label>
          </div>
          <select
            value={auto().payload}
            onChange={(e) => setAuto({ ...auto(), payload: e.currentTarget.value })}
            class="h-8 w-full rounded-lg border border-white/10 bg-black/20 px-2 text-xs"
          >
            <option value="">选择脚本</option>
            <For each={items()}>{(it) => <option value={it.name}>{it.name}</option>}</For>
          </select>
          <div class="flex items-center gap-2">
            <span class="text-[10px] text-zinc-600">延迟 ms</span>
            <Input
              value={String(auto().delay_ms)}
              onInput={(v) => setAuto({ ...auto(), delay_ms: Number(v) || 0 })}
              class="!h-8 !w-20"
            />
            <Btn class="ml-auto" onClick={saveAuto}>
              保存
            </Btn>
          </div>
          <Input
            value={auto().schedule || ""}
            onInput={(v) => setAuto({ ...auto(), schedule: v })}
            placeholder="cron：分 时 日 月 周，如 0 9 * * *"
            class="!h-8"
          />
          <div class="text-[10px] text-zinc-600">
            {autoState()?.hid_present ? "HID 已就绪" : "等待 HID（切换到 P2/P3/P4）"}
            {autoState()?.running ? " · 运行中" : ""}
            {autoState()?.last_error ? ` · ${autoState().last_error}` : ""}
          </div>
        </div>
      </Card>

      <div class="space-y-3 lg:col-span-2">
        <Card
          title="编辑"
          right={
            <div class="flex gap-2">
              <Btn onClick={validate}>校验</Btn>
              <Btn onClick={run} disabled={running()}>
                运行
              </Btn>
              <Show when={running()}>
                <Btn onClick={() => ducky.button()}>按键</Btn>
              </Show>
              <Btn kind="danger" onClick={stop} disabled={!running()}>
                停止
              </Btn>
            </div>
          }
        >
          <CodeEditor value={source()} onChange={setSource} />
          <div class="mt-2 flex items-center gap-4 text-[11px] text-zinc-500">
            <Show when={stats()}>
              <span class="num">{stats()!.keys} 键</span>
              <span class="num">{stats()!.duration_ms} ms</span>
            </Show>
            <Show when={running()}>
              <span class="text-emerald-400">运行中</span>
            </Show>
          </div>
          <Show when={loot() > 0 || attackMode()}>
            <div class="mt-2 flex items-center gap-3 text-[10px] text-zinc-600">              <Show when={loot() > 0}>
                <a class="text-emerald-400 hover:underline" href="/api/ducky/loot">
                  loot.bin ({loot()} B)
                </a>
                <button onClick={() => ducky.clearLoot().then(() => setLoot(0))}>清除</button>
              </Show>
              <Show when={attackMode()}>
                <span>ATTACKMODE: {attackMode()}</span>
              </Show>
            </div>
          </Show>
          <Note text={msg()} tone={err() ? "err" : "ok"} />
        </Card>

        <Card title="运行历史">
          <Show when={history().length} fallback={<Empty text="暂无运行记录" />}>
            <div class="divide-y divide-white/[0.04]">
              <For each={history().slice(0, 8)}>
                {(h) => (
                  <div class="flex items-center gap-2 py-1.5 text-[11px]">
                    <span class={`h-1.5 w-1.5 rounded-full ${h.ok ? "bg-emerald-400" : "bg-rose-400"}`} />
                    <span class="text-zinc-300">{h.payload}</span>
                    <span class="text-zinc-600">{new Date(h.time * 1000).toLocaleString()}</span>
                    <span class="ml-auto truncate text-rose-400/80">{h.error}</span>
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
