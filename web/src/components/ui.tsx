import { JSX, Show } from "solid-js";

export function Card(props: { title?: string; right?: JSX.Element; children: JSX.Element; class?: string }) {
  return (
    <section class={`rounded-2xl border border-white/[0.06] bg-white/[0.02] p-4 ${props.class ?? ""}`}>
      <Show when={props.title || props.right}>
        <div class="mb-3 flex items-center gap-2">
          <Show when={props.title}>
            <h2 class="text-sm font-medium">{props.title}</h2>
          </Show>
          <div class="ml-auto">{props.right}</div>
        </div>
      </Show>
      {props.children}
    </section>
  );
}

export function Btn(props: {
  children: JSX.Element;
  onClick?: () => void;
  kind?: "primary" | "ghost" | "danger";
  disabled?: boolean;
  type?: "button" | "submit";
  class?: string;
}) {
  const kind = () => props.kind ?? "ghost";
  const cls = () =>
    kind() === "primary"
      ? "bg-white text-zinc-950 hover:bg-zinc-200"
      : kind() === "danger"
        ? "bg-rose-500/10 text-rose-400 ring-1 ring-rose-500/20 hover:bg-rose-500/15"
        : "border border-white/10 bg-white/[0.03] text-zinc-300 hover:bg-white/[0.06]";
  return (
    <button
      type={props.type ?? "button"}
      onClick={props.onClick}
      disabled={props.disabled}
      class={`h-8 rounded-lg px-3 text-xs font-medium transition disabled:opacity-40 ${cls()} ${props.class ?? ""}`}
    >
      {props.children}
    </button>
  );
}

export function Input(props: {
  value: string;
  onInput: (v: string) => void;
  placeholder?: string;
  type?: string;
  class?: string;
}) {
  return (
    <input
      value={props.value}
      onInput={(e) => props.onInput(e.currentTarget.value)}
      placeholder={props.placeholder}
      type={props.type ?? "text"}
      class={`h-9 w-full rounded-lg border border-white/10 bg-black/20 px-3 text-sm text-zinc-100 outline-none placeholder:text-zinc-600 focus:border-emerald-400/40 ${props.class ?? ""}`}
    />
  );
}

export function Label(props: { children: JSX.Element }) {
  return <label class="mb-1 block text-[11px] text-zinc-500">{props.children}</label>;
}

export function Note(props: { text: string; tone?: "ok" | "err" }) {
  return (
    <Show when={props.text}>
      <p class={`mt-2 text-[11px] ${props.tone === "err" ? "text-rose-400" : "text-emerald-400"}`}>{props.text}</p>
    </Show>
  );
}

export function Empty(props: { text: string }) {
  return <div class="py-8 text-center text-[11px] text-zinc-600">{props.text}</div>;
}
