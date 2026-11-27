import { createSignal } from "solid-js";
import { Card, Btn, Input, Note } from "../components/ui";
import { tools } from "../lib/api";

export default function ToolsPage() {
  const [host, setHost] = createSignal("223.5.5.5");
  const [out, setOut] = createSignal("");
  const [msg, setMsg] = createSignal("");
  const [busy, setBusy] = createSignal(false);

  const run = async (action: "ping" | "traceroute" | "speedtest") => {
    setBusy(true);
    setMsg("");
    try {
      const r = await tools.run(action, host());
      if (action === "speedtest") {
        setOut(
          `下载 ${(r.bytes / 1e6).toFixed(1)} MB / ${r.seconds.toFixed(1)} s\n` +
            `≈ ${r.mbps.toFixed(1)} Mbps`,
        );
      } else {
        setOut(r.output || "(无输出)");
      }
    } catch (e) {
      setMsg((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div class="grid gap-4 lg:grid-cols-2">
      <Card title="网络工具">
        <div class="flex gap-2">
          <Input value={host()} onInput={setHost} placeholder="主机 / IP" />
        </div>
        <div class="mt-3 flex flex-wrap gap-2">
          <Btn kind="primary" disabled={busy()} onClick={() => run("ping")}>
            Ping
          </Btn>
          <Btn disabled={busy()} onClick={() => run("traceroute")}>
            Traceroute
          </Btn>
          <Btn disabled={busy()} onClick={() => run("speedtest")}>
            测速
          </Btn>
        </div>
        <Note text={msg()} />
        <p class="mt-3 text-[10px] text-zinc-600">测速从设备侧访问 Cloudflare 5MB 测试文件，走当前上行。</p>
      </Card>
      <Card title="输出">
        <pre class="h-[420px] overflow-auto rounded-xl bg-black/30 p-3 text-[11px] leading-relaxed text-zinc-400">
          {out()}
        </pre>
      </Card>
    </div>
  );
}
