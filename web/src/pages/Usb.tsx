import { For, Show, createSignal, onMount } from "solid-js";
import { Card, Btn, Input, Label, Note, Empty } from "../components/ui";
import { gadget, storage, type GadgetStatus, type Image } from "../lib/api";

const presets: [string, string][] = [
  ["p0", "P0 管理"],
  ["p1", "P1 U 盘"],
  ["p2", "P2 键鼠"],
  ["p3", "P3 开发"],
  ["p4", "P4 作战"],
  ["p5", "P5 注入"],
  ["p6", "P6 纯盘"],
];

function fmt(n: number) {
  if (n >= 1 << 30) return (n / (1 << 30)).toFixed(1) + "G";
  if (n >= 1 << 20) return Math.round(n / (1 << 20)) + "M";
  return Math.round(n / 1024) + "K";
}

export default function Usb() {
  const [g, setG] = createSignal<GadgetStatus | null>(null);
  const [imgs, setImgs] = createSignal<Image[]>([]);
  const [msg, setMsg] = createSignal("");
  const [err, setErr] = createSignal(false);
  const [msdSize, setMsdSize] = createSignal("1024");
  const [msdActual, setMsdActual] = createSignal(0);

  const load = async () => {
    try {
      const r = await gadget.get();
      setG(r.status);
      const s = await storage.list();
      setImgs(s.items ?? []);
      const m = await storage.msd();
      setMsdSize(String(m.size_mb));
      setMsdActual(m.actual_mb);
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };
  onMount(load);

  const apply = async (p: string) => {
    setErr(false);
    try {
      await gadget.apply(p);
      setMsg(`${p.toUpperCase()} 已写入，设备重启中（约 40 秒）`);
      setTimeout(load, 45000);
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  const setMsd = async () => {
    setErr(false);
    try {
      await storage.setMsd(Number(msdSize()));
      setMsg("U 盘容量已更新（重建会清空数据）");
      load();
    } catch (e) {
      setErr(true);
      setMsg((e as Error).message);
    }
  };

  return (
    <div class="space-y-4">
      <Card title="USB 模式" right={<span class="text-[10px] text-zinc-600">{g()?.state ?? "—"}</span>}>
        <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <For each={presets}>
            {([id, label]) => (
              <button
                onClick={() => apply(id)}
                class={`rounded-xl border px-3 py-3 text-left transition ${
                  g()?.preset === id
                    ? "border-emerald-400/30 bg-emerald-400/10 text-emerald-300"
                    : "border-white/[0.06] bg-black/20 text-zinc-400 hover:border-white/10"
                }`}
              >
                <div class="text-xs font-medium">{label}</div>
                <div class="mt-1 text-[10px] text-zinc-600">{id.toUpperCase()}</div>
              </button>
            )}
          </For>
        </div>
        <div class="mt-3 flex flex-wrap gap-3 text-[11px] text-zinc-500">
          <span>UDC {g()?.udc || "—"}</span>
          <span class="truncate">{(g()?.functions ?? []).join(" · ") || "无功能"}</span>
        </div>
        <Note text={msg()} tone={err() ? "err" : "ok"} />
      </Card>

      <Card
        title="U 盘镜像"
        right={
          <div class="flex items-center gap-2">
            <span class="text-[10px] text-zinc-600">当前 {msdActual()}MB</span>
            <Input value={msdSize()} onInput={setMsdSize} placeholder="MB" class="!w-20 !h-8" />
            <Btn kind="primary" onClick={setMsd}>
              应用
            </Btn>
          </div>
        }
      >
        <Show when={imgs().length} fallback={<Empty text="无镜像" />}>
          <div class="divide-y divide-white/[0.04]">
            <For each={imgs()}>
              {(img) => (
                <div class="flex items-center gap-3 py-2 text-xs">
                  <span class="truncate text-zinc-300">{img.name}</span>
                  <span class="num ml-auto text-zinc-600">{fmt(img.size)}</span>
                  <Btn
                    kind="danger"
                    onClick={async () => {
                      try {
                        await storage.remove(img.name);
                        await load();
                      } catch (e) {
                        setErr(true);
                        setMsg((e as Error).message);
                      }
                    }}
                  >
                    删除
                  </Btn>
                </div>
              )}
            </For>
          </div>
        </Show>
      </Card>
    </div>
  );
}
