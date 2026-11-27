import { onCleanup, onMount, createSignal } from "solid-js";
import { Terminal as XTerm } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import { Card, Btn } from "../components/ui";
import { terminal } from "../lib/api";

export default function TerminalPage() {
  let host!: HTMLDivElement;
  let term: XTerm | undefined;
  let fit: FitAddon | undefined;
  let ws: WebSocket | undefined;
  const [state, setState] = createSignal("未连接");

  const sendResize = () => {
    if (ws?.readyState === 1 && term) {
      ws.send(JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }));
    }
  };

  const connect = async () => {
    setState("连接中…");
    try {
      const { ticket } = await terminal.ticket();
      const proto = location.protocol === "https:" ? "wss" : "ws";
      ws = new WebSocket(`${proto}://${location.host}/api/terminal/ws?ticket=${ticket}`);
      ws.binaryType = "arraybuffer";
      ws.onopen = () => {
        setState("已连接");
        fit?.fit();
        sendResize();
      };
      ws.onclose = () => setState("已断开");
      ws.onerror = () => setState("连接失败");
      ws.onmessage = (e) => {
        if (typeof e.data === "string") {
          try {
            const m = JSON.parse(e.data);
            if (m.type === "exit") setState("已退出");
          } catch {
            /* ignore */
          }
          return;
        }
        term?.write(new Uint8Array(e.data as ArrayBuffer));
      };
    } catch (e) {
      setState((e as Error).message);
    }
  };

  onMount(() => {
    term = new XTerm({
      fontSize: 12,
      fontFamily: "ui-monospace, SFMono-Regular, Menlo, monospace",
      theme: { background: "#09090b", foreground: "#e4e4e7", cursor: "#34d399" },
      cursorBlink: true,
      scrollback: 3000,
      convertEol: false,
    });
    fit = new FitAddon();
    term.loadAddon(fit);
    term.open(host);
    fit.fit();
    term.onData((d) => {
      if (ws?.readyState === 1) ws.send(new TextEncoder().encode(d));
    });
    term.onResize(() => sendResize());
    const ro = new ResizeObserver(() => fit?.fit());
    ro.observe(host);
    connect();
    onCleanup(() => {
      ro.disconnect();
      ws?.close();
      term?.dispose();
    });
  });

  return (
    <Card
      title="终端"
      right={
        <div class="flex items-center gap-2">
          <span class="text-[10px] text-zinc-600">{state()}</span>
          <Btn onClick={connect}>重连</Btn>
        </div>
      }
    >
      <div ref={host} class="h-[68vh] overflow-hidden rounded-xl bg-black/40 p-2" />
    </Card>
  );
}
