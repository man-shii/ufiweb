import { onCleanup, onMount } from "solid-js";
import { EditorView } from "@codemirror/view";
import { EditorState } from "@codemirror/state";
import { basicSetup } from "codemirror";
import { StreamLanguage } from "@codemirror/language";

const duckyLang = StreamLanguage.define({
  token(stream) {
    if (stream.match(/^REM\b.*/i)) return "comment";
    if (stream.match(/^STRINGLN?\b/i)) {
      stream.skipToEnd();
      return "string";
    }
    if (stream.match(/^\$[_A-Za-z0-9]+/)) return "variableName";
    if (stream.match(/^#[_A-Za-z0-9]+/)) return "atom";
    if (stream.match(/^\d+/)) return "number";
    if (stream.match(/^[A-Za-z_][A-Za-z0-9_]*/)) return "keyword";
    stream.next();
    return null;
  },
});

const theme = EditorView.theme(
  {
    "&": { backgroundColor: "transparent", color: "#e4e4e7", fontSize: "12px" },
    ".cm-content": { fontFamily: "ui-monospace, SFMono-Regular, Menlo, monospace", padding: "8px 0" },
    ".cm-gutters": { backgroundColor: "transparent", color: "#52525b", border: "none" },
    ".cm-activeLine": { backgroundColor: "rgba(255,255,255,0.03)" },
    ".cm-activeLineGutter": { backgroundColor: "transparent" },
    "&.cm-focused": { outline: "none" },
    ".cm-cursor": { borderLeftColor: "#34d399" },
    ".cm-selectionBackground, &.cm-focused .cm-selectionBackground": { backgroundColor: "rgba(52,211,153,0.18)" },
  },
  { dark: true },
);

export default function CodeEditor(props: {
  value: string;
  onChange: (v: string) => void;
  height?: string;
}) {
  let host!: HTMLDivElement;
  let view: EditorView | undefined;

  onMount(() => {
    view = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: props.value,
        extensions: [
          basicSetup,
          duckyLang,
          theme,
          EditorView.lineWrapping,
          EditorView.updateListener.of((u) => {
            if (u.docChanged) props.onChange(u.state.doc.toString());
          }),
        ],
      }),
    });
  });

  onCleanup(() => view?.destroy());

  return (
    <div
      ref={host}
      class="overflow-auto rounded-xl border border-white/[0.06] bg-black/20"
      style={{ height: props.height ?? "360px" }}
    />
  );
}
