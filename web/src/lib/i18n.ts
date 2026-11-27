import { I18N } from "./i18n-map";

type Lang = "zh" | "en";

const originals = new WeakMap<Text, string>();
const attrOriginals = new WeakMap<Element, Record<string, string>>();
let current: Lang = "zh";
let observer: MutationObserver | undefined;

const SKIP = "script,style,pre,code,textarea,.xterm,.cm-editor,.cm-content,[data-i18n-skip]";

const EXTRA: Record<string, string> = {
  未知: "Unknown",
  未连接: "Not connected",
  已连接: "Connected",
  离线: "Offline",
  在线: "Online",
  运行中: "Running",
  已停止: "Stopped",
  已保存: "Saved",
  已删除: "Deleted",
  已完成: "Done",
  失败: "Failed",
  成功: "Success",
  暂无: "None",
  无: "None",
  当前: "Current",
  状态: "Status",
  网关: "Gateway",
  温度: "Temperature",
  负载: "Load",
  内存: "Memory",
  可用: "Available",
  客户端: "Clients",
  已加载: "Loaded",
  "等待 HID（切换到 P2/P3/P4）": "Wait for HID (switch to P2/P3/P4)",
  否: "No",
  个: "",
  条: "",
  上传: "Up",
  下载: "Down",
  总量: "Total",
  历史: "History",
  采样: "Sampling",
  最近: "Recent",
  端口: "Port",
  代理: "Proxy",
  节点: "Nodes",
  规则: "Rules",
  连接: "Connections",
  日志: "Logs",
  配置: "Config",
  服务: "Service",
  开启: "On",
  关闭: "Off",
  启用: "Enable",
  保存: "Save",
  删除: "Delete",
  刷新: "Refresh",
  测试: "Test",
  未启用: "Disabled",
  已启用: "Enabled",
  已关闭: "Disabled",
  已开启: "Enabled",
  秒: "s",
  分钟: "min",
  小时: "h",
  天: "d",
};
const DICT: Record<string, string> = { ...I18N, ...EXTRA };
const WORD_KEYS = Object.keys(EXTRA).sort((a, b) => b.length - a.length);

function translated(raw: string): string {
  const lead = raw.match(/^\s*/)?.[0] ?? "";
  const trail = raw.match(/\s*$/)?.[0] ?? "";
  const key = raw.trim();
  const hit = DICT[key];
  if (hit) return lead + hit + trail;
  let out = raw;
  for (const k of WORD_KEYS) {
    if (out.includes(k)) out = out.split(k).join(EXTRA[k]);
  }
  return out;
}

function visitText(node: Text, lang: Lang) {
  if (!originals.has(node)) originals.set(node, node.nodeValue ?? "");
  const original = originals.get(node) ?? "";
  node.nodeValue = lang === "en" ? translated(original) : original;
}

function translateAttrs(root: ParentNode, lang: Lang) {
  const els = root instanceof Element && root.matches("[placeholder],[title],[aria-label]") ? [root] : [];
  els.push(...Array.from(root.querySelectorAll?.("[placeholder],[title],[aria-label]") ?? []));
  for (const el of els) {
    if (el.closest(SKIP)) continue;
    let saved = attrOriginals.get(el);
    if (!saved) {
      saved = {};
      attrOriginals.set(el, saved);
    }
    for (const attr of ["placeholder", "title", "aria-label"]) {
      if (!el.hasAttribute(attr)) continue;
      if (!(attr in saved)) saved[attr] = el.getAttribute(attr) ?? "";
      const raw = saved[attr];
      el.setAttribute(attr, lang === "en" ? translated(raw) : raw);
    }
  }
}

export function applyLang(lang: Lang) {
  current = lang;
  document.documentElement.lang = lang === "en" ? "en" : "zh-CN";
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  const nodes: Text[] = [];
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const t = n as Text;
    if (t.parentElement?.closest(SKIP)) continue;
    nodes.push(t);
  }
  for (const n of nodes) visitText(n, lang);
  translateAttrs(document.body, lang);
}

export function installI18n(lang: Lang) {
  applyLang(lang);
  if (observer) return;
  observer = new MutationObserver((mutations) => {
    if (current !== "en") return;
    for (const m of mutations) {
      if (m.type === "characterData") {
        const t = m.target as Text;
        if (t.parentElement?.closest(SKIP)) continue;
        const prev = originals.get(t) ?? "";
        if (t.nodeValue === translated(prev)) continue; // our own translation, not new content
        originals.set(t, t.nodeValue ?? "");
        visitText(t, "en");
        continue;
      }
      for (const n of m.addedNodes) {
        if (n.nodeType === Node.TEXT_NODE) {
          const t = n as Text;
          if (!t.parentElement?.closest(SKIP)) visitText(t, "en");
        } else if (n.nodeType === Node.ELEMENT_NODE) {
          const el = n as Element;
          if (el.closest(SKIP)) continue;
          const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
          for (let x = walker.nextNode(); x; x = walker.nextNode()) {
            const t = x as Text;
            if (!t.parentElement?.closest(SKIP)) visitText(t, "en");
          }
          translateAttrs(el, "en");
        }
      }
    }
  });
  observer.observe(document.body, { childList: true, subtree: true, characterData: true });
}
