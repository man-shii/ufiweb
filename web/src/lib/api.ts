export type Me = {
  setup: boolean;
  authenticated: boolean;
  csrf?: string;
  totp?: boolean;
};

export const totp = {
  get: () => api<{ enabled: boolean; secret: string; uri: string }>("/api/auth/totp"),
  set: (enabled: boolean, code: string) =>
    api<{ ok: boolean; enabled: boolean; recovery_codes?: string[] }>("/api/auth/totp", {
      method: "POST",
      body: JSON.stringify({ enabled, code }),
    }),
  regen: (code: string) =>
    api<{ ok: boolean; recovery_codes: string[] }>("/api/auth/totp/recovery", {
      method: "POST",
      body: JSON.stringify({ code }),
    }),
};

export const sessions = {
  list: () => api<{ items: { id: string; created: number; exp: number }[]; current: string }>("/api/auth/sessions"),
  revokeAll: () => api<{ ok: boolean; revoked: number }>("/api/auth/sessions", { method: "DELETE" }),
};

export const audit = () =>
  api<{ items: { time: number; event: string; detail: string; ok: boolean }[] }>("/api/audit?limit=100");

export type AlertsCfg = {
  enabled: boolean;
  webhook: string;
  telegram_token: string;
  chat_id: string;
  smtp_host: string;
  smtp_port: number;
  smtp_user: string;
  smtp_pass: string;
  mail_from: string;
  mail_to: string;
};
export const alertsCfg = {
  get: () => api<AlertsCfg>("/api/alerts-config"),
  save: (c: AlertsCfg) => api<AlertsCfg>("/api/alerts-config", { method: "POST", body: JSON.stringify(c) }),
  test: () => api<{ ok: boolean; errors: string[] }>("/api/alerts/test", { method: "POST" }),
};

export const tokens = {
  list: () => api<{ items: { name: string; scope: string; created: number; expires: number; last_used: number }[] }>("/api/tokens"),
  create: (name: string, scope = "admin", expires_hours = 0) =>
    api<{ ok: boolean; token: string }>("/api/tokens", { method: "POST", body: JSON.stringify({ name, scope, expires_hours }) }),
  remove: (name: string) => api<{ ok: boolean }>(`/api/tokens?name=${encodeURIComponent(name)}`, { method: "DELETE" }),
};

export const performance = {
  get: () => api<{ governor: string; available: string[]; temp: number }>("/api/performance"),
  set: (governor: string) => api<{ ok: boolean; governor: string }>("/api/performance", { method: "POST", body: JSON.stringify({ governor }) }),
};

export const tlsInfo = {
  get: () => api<{ ok: boolean; subject?: string; dns?: string[]; not_after?: number }>("/api/tls"),
  upload: async (cert: File, key: File) => {
    const fd = new FormData();
    fd.append("cert", cert);
    fd.append("key", key);
    const res = await fetch("/api/tls", { method: "POST", body: fd, headers: { "X-UFIWeb-CSRF": csrf() } });
    if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || "upload failed");
    return res.json();
  },
};

export type SubAuto = { enabled: boolean; url: string; hours: number; last_ok: number; last_error: string };
export const subAuto = {
  get: () => api<SubAuto>("/api/proxy/subscription-auto"),
  save: (c: SubAuto) => api<SubAuto>("/api/proxy/subscription-auto", { method: "POST", body: JSON.stringify(c) }),
};

export const isolation = {
  get: () => api<{ enabled: boolean }>("/api/wifi/isolation"),
  set: (enabled: boolean) => api<{ enabled: boolean }>("/api/wifi/isolation", { method: "POST", body: JSON.stringify({ enabled }) }),
};

export type Status = {
  time: string;
  version: string;
  setup: boolean;
  host: {
    name: string;
    kernel: string;
    uptime: string;
    uptime_sec: number;
    load: string;
    mem_total_kb: number;
    mem_avail_kb: number;
    disk_total_b: number;
    disk_free_b: number;
    temp_c: number;
  };
  gadget: {
    preset: string;
    udc: string;
    state: string;
    functions: string[];
    pending: string;
  };
  interfaces: { name: string; state: string; ip: string; mac: string }[];
  wifi: { state: string; ssid: string };
  modem: { state: string; reason: string; signal: number; operator: string; sim: boolean };
};

function csrf(): string {
  const m = document.cookie.match(/(?:^|;\s*)ufiweb_csrf=([^;]+)/);
  return m ? decodeURIComponent(m[1]) : "";
}

const QUEUE_KEY = "ufiweb-offline-queue";
const QUEUEABLE = ["/api/performance", "/api/ducky/auto", "/api/clients", "/api/wifi/isolation", "/api/alerts-config"];

type QueuedReq = { path: string; body: string; at: number };

function readQueue(): QueuedReq[] {
  try {
    return JSON.parse(localStorage.getItem(QUEUE_KEY) || "[]");
  } catch {
    return [];
  }
}

function writeQueue(q: QueuedReq[]) {
  localStorage.setItem(QUEUE_KEY, JSON.stringify(q));
}

function enqueue(path: string, body: string) {
  const q = readQueue().filter((x) => x.path !== path);
  q.push({ path, body, at: Date.now() });
  writeQueue(q);
}

export async function flushOfflineQueue(): Promise<number> {
  const q = readQueue();
  if (!q.length) return 0;
  const left: QueuedReq[] = [];
  let done = 0;
  for (const item of q) {
    try {
      const res = await fetch(item.path, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-UFIWeb-CSRF": csrf() },
        body: item.body,
        credentials: "include",
      });
      if (res.ok) done++;
      else left.push(item);
    } catch {
      left.push(item);
    }
  }
  writeQueue(left);
  return done;
}

if (typeof window !== "undefined") {
  window.addEventListener("online", () => void flushOfflineQueue());
  setTimeout(() => void flushOfflineQueue(), 2000);
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body) headers.set("Content-Type", "application/json");
  if (init.method && init.method !== "GET") headers.set("X-UFIWeb-CSRF", csrf());
  let res: Response;
  try {
    res = await fetch(path, { ...init, headers, credentials: "include" });
  } catch (e) {
    if ((init.method || "GET") !== "GET" && QUEUEABLE.includes(path)) {
      enqueue(path, String(init.body || ""));
      throw new Error("离线：已加入队列，联网后自动提交");
    }
    throw e;
  }
  if (res.status === 401 && !path.startsWith("/api/auth/")) {
    window.dispatchEvent(new Event("ufiweb-unauth"));
  }
  if (!res.ok) {
    let msg = res.statusText;
    try {
      const j = await res.json();
      if (j && j.error) msg = j.error;
    } catch {
      /* ignore */
    }
    throw new Error(msg);
  }
  return res.json() as Promise<T>;
}

export const auth = {
  me: () => api<Me>("/api/auth/me"),
  login: (password: string, code = "") =>
    api<{ ok: boolean; csrf: string }>("/api/auth/login", {
      method: "POST",
      body: JSON.stringify({ password, code }),
    }),
  setup: (password: string) =>
    api<{ ok: boolean; csrf: string }>("/api/auth/setup", {
      method: "POST",
      body: JSON.stringify({ password }),
    }),
  logout: () => api<{ ok: boolean }>("/api/auth/logout", { method: "POST" }),
};

export const status = () => api<Status>("/api/status");

// ---- gadget ----
export type GadgetStatus = {
  preset: string;
  udc: string;
  state: string;
  functions: string[];
  pending: string;
};
export const gadget = {
  get: () => api<{ status: GadgetStatus; applying: boolean; error: string }>("/api/gadget"),
  apply: (preset: string) =>
    api<{ ok: boolean }>("/api/gadget/apply", { method: "POST", body: JSON.stringify({ preset }) }),
};

// ---- storage ----
export type Image = { name: string; size: number; mod_time: number };
export const storage = {
  list: () => api<{ items: Image[] }>("/api/storage/images"),
  create: (name: string, size_mb: number) =>
    api<{ ok: boolean; name: string }>("/api/storage/images", {
      method: "POST",
      body: JSON.stringify({ name, size_mb }),
    }),
  remove: (name: string) => api<{ ok: boolean }>(`/api/storage/images/${encodeURIComponent(name)}`, { method: "DELETE" }),
  msd: () => api<{ size_mb: number; actual_mb: number; bound: boolean; path: string }>("/api/storage/msd"),
  setMsd: (size_mb: number) =>
    api<{ ok: boolean; size_mb: number }>("/api/storage/msd", {
      method: "POST",
      body: JSON.stringify({ size_mb }),
    }),
};

// ---- ducky ----
export type Payload = { name: string; size: number; mod_time: number };
export type DuckyStats = { keys: number; mouse: number; duration_ms: number };
export const ducky = {
  list: () => api<{ items: Payload[] }>("/api/ducky/payloads"),
  get: (name: string) => api<{ name: string; content: string }>(`/api/ducky/payloads/${encodeURIComponent(name)}`),
  save: (name: string, content: string) =>
    api<{ ok: boolean }>("/api/ducky/payloads", { method: "POST", body: JSON.stringify({ name, content }) }),
  remove: (name: string) => api<{ ok: boolean }>(`/api/ducky/payloads/${encodeURIComponent(name)}`, { method: "DELETE" }),
  validate: (source: string) =>
    api<{ ok: boolean; stats?: DuckyStats; error?: string }>("/api/ducky/validate", {
      method: "POST",
      body: JSON.stringify({ source }),
    }),
  run: (source: string) =>
    api<{ ok: boolean }>("/api/ducky/run", { method: "POST", body: JSON.stringify({ source }) }),
  stop: () => api<{ stopped: boolean }>("/api/ducky/stop", { method: "POST" }),
  state: () =>
    api<{ running: boolean; last_error: string; hid_present: boolean; loot_bytes: number; attackmode: string }>(
      "/api/ducky/status",
    ),
  clearLoot: () => api<{ ok: boolean }>("/api/ducky/loot", { method: "DELETE" }),
  button: () => api<{ ok: boolean }>("/api/ducky/button", { method: "POST" }),
  history: () => api<{ items: { time: number; payload: string; ok: boolean; error: string }[] }>("/api/ducky/history"),
  auto: () =>
    api<{ config: AutoConfig; hid_present: boolean; running: boolean; last_error: string; last_run: number; payload: string }>(
      "/api/ducky/auto",
    ),
  setAuto: (c: AutoConfig) =>
    api<{ config: AutoConfig; hid_present: boolean }>("/api/ducky/auto", {
      method: "POST",
      body: JSON.stringify(c),
    }),
};
export type AutoConfig = { enabled: boolean; payload: string; delay_ms: number; schedule?: string };

// ---- wifi ----
export type AP = { ssid: string; signal: number; security: string; active: boolean };
export type WifiState = { state: string; ssid: string };
export const wifi = {
  scan: () => api<{ items: AP[] }>("/api/wifi/scan"),
  status: () => api<{ status: WifiState; saved: string[] }>("/api/wifi/status"),
  connect: (ssid: string, password: string, uplink = false) =>
    api<{ ok: boolean }>("/api/wifi/connect", {
      method: "POST",
      body: JSON.stringify({ ssid, password, uplink }),
    }),
  disconnect: () => api<{ ok: boolean }>("/api/wifi/disconnect", { method: "POST" }),
  apInfo: () => api<{ ssid: string; password: string; addr: string }>("/api/wifi/ap"),
  ap: (action: "start" | "stop") =>
    api<{ ok: boolean }>("/api/wifi/ap", { method: "POST", body: JSON.stringify({ action }) }),
};

// ---- cellular ----
export type Modem = { state: string; reason: string; operator: string; signal: number; sim: boolean };
export type APN = { name: string; apn: string; active: boolean };
export const cellular = {
  status: () => api<{ modem: Modem; apns: APN[] }>("/api/cellular/status"),
  setAPN: (name: string, apn: string, user = "", pass = "") =>
    api<{ ok: boolean }>("/api/cellular/apn", { method: "POST", body: JSON.stringify({ name, apn, user, pass }) }),
  connect: (name: string, up = true) =>
    api<{ ok: boolean }>("/api/cellular/connect", { method: "POST", body: JSON.stringify({ name, up }) }),
  sms: () => api<{ items: any[]; error?: string }>("/api/cellular/sms"),
  sendSMS: (number: string, text: string) =>
    api<{ ok: boolean }>("/api/cellular/sms", { method: "POST", body: JSON.stringify({ number, text }) }),
  ussd: (code: string) =>
    api<{ output: string }>("/api/cellular/ussd", { method: "POST", body: JSON.stringify({ code }) }),
  data: () => api<{ limit_gb: number; cycle_day: number; enforce: boolean }>("/api/cellular/data"),
  setData: (limit_gb: number, cycle_day: number, enforce: boolean) =>
    api<{ limit_gb: number; cycle_day: number; enforce: boolean }>("/api/cellular/data", {
      method: "POST",
      body: JSON.stringify({ limit_gb, cycle_day, enforce }),
    }),
};

// ---- proxy / routing / system ----
export const proxy = {

  status: () => api<{ configured: boolean; running: boolean; path: string; version: string }>("/api/proxy/status"),
  config: () => api<{ yaml: string }>("/api/proxy/config"),
  save: (yaml: string) => api<{ ok: boolean }>("/api/proxy/config", { method: "POST", body: JSON.stringify({ yaml }) }),
  reload: () => api<{ ok: boolean }>("/api/proxy/reload", { method: "POST" }),
  overview: () => api<any>("/api/proxy/overview"),
  proxies: () => api<{ proxies: Record<string, any> }>("/api/proxy/proxies"),
  select: (group: string, name: string) =>
    api<{ ok: boolean }>("/api/proxy/proxies/select", { method: "POST", body: JSON.stringify({ group, name }) }),
  delay: (name: string) =>
    api<{ delay: number }>("/api/proxy/proxies/delay", { method: "POST", body: JSON.stringify({ name }) }),
  rules: () => api<{ rules: any[] }>("/api/proxy/rules"),
  connections: () => api<any>("/api/proxy/connections"),
  closeConnections: (id = "") =>
    api<{ ok: boolean }>("/api/proxy/connections" + (id ? "/" + encodeURIComponent(id) : ""), { method: "DELETE" }),
  runtime: () => api<any>("/api/proxy/runtime"),
  patchRuntime: (patch: Record<string, unknown>) =>
    api<{ ok: boolean }>("/api/proxy/runtime", { method: "PATCH", body: JSON.stringify(patch) }),
  providers: () => api<any>("/api/proxy/providers"),
  providerAction: (name: string, action: "update" | "healthcheck") =>
    api<{ ok: boolean }>("/api/proxy/providers", { method: "POST", body: JSON.stringify({ name, action }) }),
  logs: (level = "info") => api<{ items: any[] }>(`/api/proxy/logs?level=${level}`),
  tun: () => api<{ enabled: boolean }>("/api/proxy/tun"),
  setTun: (enabled: boolean) =>
    api<{ ok: boolean; enabled: boolean }>("/api/proxy/tun", { method: "POST", body: JSON.stringify({ enabled }) }),
  transparent: () => api<{ enabled: boolean }>("/api/proxy/transparent"),
  setTransparent: (enabled: boolean) =>
    api<{ enabled: boolean }>("/api/proxy/transparent", { method: "POST", body: JSON.stringify({ enabled }) }),
  subscription: (url: string) =>
    api<{ ok: boolean }>("/api/proxy/subscription", { method: "POST", body: JSON.stringify({ url }) }),
  dns: (name: string) => api<any>(`/api/proxy/dns?name=${encodeURIComponent(name)}`),
  wireguard: {
    get: () => api<{ config: WireGuardConfig; public_key: string }>("/api/proxy/wireguard"),
    save: (c: WireGuardConfig) =>
      api<{ ok: boolean }>("/api/proxy/wireguard", { method: "POST", body: JSON.stringify(c) }),
    keygen: () => api<{ private_key: string; public_key: string }>("/api/proxy/wireguard/keygen", { method: "POST" }),
  },
};

export type WireGuardConfig = {
  enabled: boolean;
  server: string;
  port: number;
  private_key: string;
  peer_public_key: string;
  psk: string;
  address: string;
  dns: string;
  mtu: number;
  mode: "rule" | "global";
  rules: string;
  redirect: boolean;
};

export type RoutingConfig = {
  uplink: string;
  nat: boolean;
  forwards: { proto: string; listen: number; to: string }[];
};
export const routing = {
  get: () => api<{ config: RoutingConfig; status: string }>("/api/routing"),
  save: (c: RoutingConfig) => api<{ ok: boolean }>("/api/routing", { method: "POST", body: JSON.stringify(c) }),
  diagnose: (host: string, port: number) =>
    api<{ ok: boolean; ms: number; error?: string }>("/api/routing/diagnose", {
      method: "POST",
      body: JSON.stringify({ host, port }),
    }),
};

export const monitor = () => api<any>("/api/monitor");
export const monitorHistory = (hours = 24) => api<any>(`/api/monitor/history?hours=${hours}`);

export const clients = {
  get: () => api<{ blocked: string[]; qos: Record<string, { down_kbps: number; up_kbps: number }> }>("/api/clients"),
  block: (mac: string, blocked: boolean) =>
    api<{ ok: boolean; blocked: string[] }>("/api/clients", {
      method: "POST",
      body: JSON.stringify({ mac, blocked }),
    }),
  qos: (mac: string, down_kbps: number, up_kbps: number) =>
    api<{ ok: boolean; qos: Record<string, { down_kbps: number; up_kbps: number }> }>("/api/clients", {
      method: "POST",
      body: JSON.stringify({ mac, down_kbps, up_kbps }),
    }),
  quota: (mac: string, limit_gb: number, reset = false) =>
    api<{ ok: boolean; quota: Record<string, { limit_gb: number }> }>("/api/clients/quota", {
      method: "POST",
      body: JSON.stringify({ mac, limit_gb, reset }),
    }),
  quotas: () => api<{ quota: Record<string, { limit_gb: number }>; usage: Record<string, { bytes: number }> }>("/api/clients/quota"),
};

export const tools = {
  run: (action: "ping" | "traceroute" | "speedtest", host = "", count = 4) =>
    api<any>("/api/tools", { method: "POST", body: JSON.stringify({ action, host, count }) }),
};

export type DNSConfig = { enabled: boolean; url: string; updated: number; count: number };
export const dns = {
  get: () => api<DNSConfig>("/api/dns"),
  save: (c: DNSConfig) => api<DNSConfig>("/api/dns", { method: "POST", body: JSON.stringify(c) }),
  log: () => api<{ lines: string[]; path: string }>("/api/dns/log"),
};

export const ledAuto = {
  get: () => api<{ auto: boolean }>("/api/led-auto"),
  set: (auto: boolean) => api<{ auto: boolean }>("/api/led-auto", { method: "POST", body: JSON.stringify({ auto }) }),
};

export type DoHConfig = { enabled: boolean; url: string };
export const doh = {
  get: () => api<DoHConfig>("/api/doh"),
  save: (c: DoHConfig) => api<DoHConfig>("/api/doh", { method: "POST", body: JSON.stringify(c) }),
};

export async function restoreBackup(file: File, password = ""): Promise<void> {
  const fd = new FormData();
  fd.append("file", file);
  if (password) fd.append("password", password);
  const res = await fetch("/api/backup", {
    method: "POST",
    body: fd,
    headers: { "X-UFIWeb-CSRF": csrf() },
    credentials: "include",
  });
  if (!res.ok) {
    let msg = res.statusText;
    try {
      const j = await res.json();
      if (j?.error) msg = j.error;
    } catch {
      /* ignore */
    }
    throw new Error(msg);
  }
}

export const factoryReset = () => api<{ ok: boolean }>("/api/factory", { method: "POST" });

export async function uploadUpdate(file: File, sha256 = ""): Promise<void> {
  const fd = new FormData();
  fd.append("file", file);
  if (sha256) fd.append("sha256", sha256);
  const res = await fetch("/api/update", {
    method: "POST",
    body: fd,
    headers: { "X-UFIWeb-CSRF": csrf() },
    credentials: "include",
  });
  if (!res.ok) {
    let msg = res.statusText;
    try {
      const j = await res.json();
      if (j?.error) msg = j.error;
    } catch {
      /* ignore */
    }
    throw new Error(msg);
  }
}

export const rollback = () => api<{ ok: boolean }>("/api/rollback", { method: "POST" });

export type UplinkConfig = { ap_fallback: boolean; timeout_sec: number; health_check: boolean };
export const uplink = {
  get: () => api<UplinkConfig>("/api/uplink"),
  save: (c: UplinkConfig) => api<{ ok: boolean }>("/api/uplink", { method: "POST", body: JSON.stringify(c) }),
};

export type RemoteConfig = {
  enabled: boolean;
  host: string;
  port: number;
  user: string;
  remote_port: number;
  local_port: number;
  bind: string;
};
export const remote = {
  get: () =>
    api<{ config: RemoteConfig; pubkey: string; active: boolean; service: string }>("/api/remote"),
  save: (c: RemoteConfig) => api<{ ok: boolean }>("/api/remote", { method: "POST", body: JSON.stringify(c) }),
  keygen: () => api<{ pubkey: string }>("/api/remote/keygen", { method: "POST" }),
};

export type FRPConfig = {
  enabled: boolean;
  server: string;
  port: number;
  token: string;
  remote_port: number;
  local_port: number;
};
export const frp = {
  get: () => api<FRPConfig>("/api/frp"),
  save: (c: FRPConfig) => api<FRPConfig>("/api/frp", { method: "POST", body: JSON.stringify(c) }),
};

export type WGPeer = { name?: string; pubkey: string; ip: string };
export type WGServerConfig = {
  enabled: boolean;
  listen_port: number;
  address: string;
  peer_pubkey?: string;
  peer_ip?: string;
  peers?: WGPeer[];
  allow_internet: boolean;
};
export const wgServer = {
  get: () => api<{ config: WGServerConfig; server_pubkey: string }>("/api/wg-server"),
  save: (c: WGServerConfig) =>
    api<{ ok: boolean; config: WGServerConfig; server_pubkey: string }>("/api/wg-server", {
      method: "POST",
      body: JSON.stringify(c),
    }),
  peer: (name: string, endpoint: string) =>
    api<{ ok: boolean; config: WGServerConfig; peer: WGPeer; server_pubkey: string; client_config: string }>(
      "/api/wg-server/peer",
      { method: "POST", body: JSON.stringify({ name, endpoint }) },
    ),
  removePeer: (pubkey: string) =>
    api<{ ok: boolean; config: WGServerConfig }>(`/api/wg-server/peer?pubkey=${encodeURIComponent(pubkey)}`, {
      method: "DELETE",
    }),
};

export const system = {  info: () => api<{ host: Record<string, unknown>; version: string; time: string }>("/api/system/info"),
  logs: (unit = "ufiweb", lines = 200) =>
    api<{ unit: string; lines: string[] }>(`/api/system/logs?unit=${encodeURIComponent(unit)}&lines=${lines}`),
  reboot: () => api<{ ok: boolean }>("/api/system/reboot", { method: "POST", body: JSON.stringify({ confirm: "REBOOT" }) }),
  led: (led: string, on: boolean) =>
    api<{ ok: boolean }>("/api/led", { method: "POST", body: JSON.stringify({ led, on }) }),
};

export const terminal = {
  ticket: () => api<{ ticket: string; expires_in: number }>("/api/terminal/ticket", { method: "POST" }),
};
