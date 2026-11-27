import { For, Show, createSignal, onMount } from "solid-js";
import { Card, Btn, Input, Note } from "../components/ui";
import { alertsCfg, audit, dns, doh, factoryReset, ledAuto, performance, restoreBackup, rollback, sessions, system, tlsInfo, tokens, totp, uploadUpdate, type AlertsCfg, type DNSConfig, type DoHConfig } from "../lib/api";

export default function System() {
  const [host, setHost] = createSignal<Record<string, unknown>>({});
  const [unit, setUnit] = createSignal("ufiweb");
  const [lines, setLines] = createSignal<string[]>([]);
  const [confirm, setConfirm] = createSignal("");
  const [backupPass, setBackupPass] = createSignal("");
  const [fullBackup, setFullBackup] = createSignal(false);
  const [factoryConfirm, setFactoryConfirm] = createSignal("");
  const [msg, setMsg] = createSignal("");
  const [pick, setPick] = createSignal<File | null>(null);
  const [bin, setBin] = createSignal<File | null>(null);
  const [binHash, setBinHash] = createSignal("");
  const [totpInfo, setTotpInfo] = createSignal<{ enabled: boolean; secret: string; uri: string } | null>(null);
  const [totpCode, setTotpCode] = createSignal("");
  const [showTotp, setShowTotp] = createSignal(false);
  const [ledOn, setLedOn] = createSignal(false);
  const [dohCfg, setDohCfg] = createSignal<DoHConfig>({ enabled: false, url: "https://cloudflare-dns.com/dns-query" });
  const [recovery, setRecovery] = createSignal<string[]>([]);
  const [sess, setSess] = createSignal<{ id: string; created: number; exp: number }[]>([]);
  const [events, setEvents] = createSignal<{ time: number; event: string; detail: string; ok: boolean }[]>([]);
  const [tokenName, setTokenName] = createSignal("");
  const [tokenScope, setTokenScope] = createSignal("admin");
  const [tokenHours, setTokenHours] = createSignal(0);
  const [tokenList, setTokenList] = createSignal<{ name: string; scope: string; created: number; expires: number; last_used: number }[]>([]);
  const [newToken, setNewToken] = createSignal("");
  const [alertsC, setAlertsC] = createSignal<AlertsCfg>({
    enabled: false, webhook: "", telegram_token: "", chat_id: "",
    smtp_host: "", smtp_port: 587, smtp_user: "", smtp_pass: "", mail_from: "", mail_to: "",
  });
  const [perf, setPerf] = createSignal<{ governor: string; available: string[]; temp: number }>({ governor: "", available: [], temp: 0 });
  const [certIn, setCertIn] = createSignal<File | null>(null);
  const [keyIn, setKeyIn] = createSignal<File | null>(null);
  const [certInfo, setCertInfo] = createSignal<{ ok: boolean; subject?: string; dns?: string[]; not_after?: number }>({ ok: false });
  const [dnsCfg, setDnsCfg] = createSignal<DNSConfig>({
    enabled: false,
    url: "https://raw.githubusercontent.com/StevenBlack/hosts/master/hosts",
    updated: 0,
    count: 0,
  });
  const [dnsLines, setDnsLines] = createSignal<string[]>([]);

  const load = async () => {
    try {
      const r = await system.info();
      setHost(r.host);
      const logs = await system.logs(unit(), 120);
      setLines(logs.lines || []);
      setDnsCfg(await dns.get());
      setDohCfg(await doh.get());
      try {
        setDnsLines((await dns.log()).lines || []);
      } catch {
        /* log optional */
      }
      setSess((await sessions.list()).items);
      setEvents((await audit()).items);
      setTokenList((await tokens.list()).items);
      setAlertsC(await alertsCfg.get());
      setPerf(await performance.get());
      setCertInfo(await tlsInfo.get());
      setTotpInfo(await totp.get());
    } catch (e) {
      setMsg((e as Error).message);
    }
  };
  onMount(load);

  const led = async (which: string, on: boolean) => {
    try {
      await system.led(which, on);
    } catch (e) {
      setMsg((e as Error).message);
    }
  };

  const doRestore = async () => {
    const f = pick();
    if (!f) return;
    try {
      await restoreBackup(f, backupPass());
      setMsg("备份已导入，服务将重启");
    } catch (e) {
      setMsg((e as Error).message);
    }
  };

  const doFactory = async () => {
    if (factoryConfirm() !== "RESET") return;
    try {
      await factoryReset();
      setMsg("已恢复出厂，服务将重启");
    } catch (e) {
      setMsg((e as Error).message);
    }
  };

  const saveDNS = async () => {
    try {
      const r = await dns.save(dnsCfg());
      setDnsCfg(r);
      setMsg(`DNS 过滤已更新：${r.count} 条`);
    } catch (e) {
      setMsg((e as Error).message);
    }
  };

  return (
    <div class="grid gap-4 lg:grid-cols-2">
      <Card title="系统">
        <div class="grid grid-cols-2 gap-3 text-xs">
          <div>
            <div class="text-[10px] text-zinc-600">主机</div>
            <div class="mt-1">{String(host().name || "—")}</div>
          </div>
          <div>
            <div class="text-[10px] text-zinc-600">内核</div>
            <div class="mt-1 truncate">{String(host().kernel || "—")}</div>
          </div>
          <div>
            <div class="text-[10px] text-zinc-600">运行</div>
            <div class="mt-1">{String(host().uptime || "—")}</div>
          </div>
          <div>
            <div class="text-[10px] text-zinc-600">负载</div>
            <div class="num mt-1">{String(host().load || "—")}</div>
          </div>
          <div>
            <div class="text-[10px] text-zinc-600">内存可用</div>
            <div class="num mt-1">{Math.round(Number(host().mem_avail_kb || 0) / 1024)}M</div>
          </div>
          <div>
            <div class="text-[10px] text-zinc-600">温度</div>
            <div class="num mt-1">{Math.round(Number(host().temp_c || 0))}°</div>
          </div>
        </div>

        <div class="mt-4 flex flex-wrap items-center gap-2">
          <Btn onClick={() => led("red", true)}>红灯</Btn>
          <Btn onClick={() => led("green", true)}>绿灯</Btn>
          <Btn
            onClick={() => {
              led("red", false);
              led("green", false);
            }}
          >
            灭灯
          </Btn>
          <label class="ml-auto flex items-center gap-2 text-[11px] text-zinc-400">
            <input
              type="checkbox"
              checked={ledOn()}
              onChange={async (e) => {
                const v = e.currentTarget.checked;
                setLedOn(v);
                try {
                  await ledAuto.set(v);
                } catch (err) {
                  setMsg((err as Error).message);
                }
              }}
            />
            自动状态灯
          </label>
        </div>

        <div class="mt-4 flex items-center gap-2">
          <Input value={confirm()} onInput={setConfirm} placeholder="输入 REBOOT" />
          <Btn
            kind="danger"
            disabled={confirm() !== "REBOOT"}
            onClick={async () => {
              try {
                await system.reboot();
                setMsg("重启中…");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            重启
          </Btn>
        </div>
        <Note text={msg()} />
      </Card>

      <Card title="二次验证（TOTP）" right={<span class="text-[10px] text-zinc-600">{totpInfo()?.enabled ? "已启用" : "未启用"}</span>}>
        <div class="flex items-center gap-2">
          <Btn onClick={() => setShowTotp((v) => !v)}>{showTotp() ? "隐藏密钥" : "显示密钥 / 二维码"}</Btn>
          <span class="text-[10px] text-zinc-600">密钥默认隐藏</span>
        </div>
        <Show when={totpInfo() && showTotp()}>
          <div class="mt-2 flex items-start gap-3">
            <img
              alt="TOTP QR"
              class="h-28 w-28 rounded-lg bg-white p-1"
              src={`/api/qr?text=${encodeURIComponent(totpInfo()!.uri)}`}
            />
            <div class="min-w-0 flex-1">
              <p class="text-[10px] text-zinc-600">密钥</p>
              <input readOnly value={totpInfo()!.secret} class="mt-1 h-8 w-full rounded-lg border border-white/10 bg-black/20 px-2 font-mono text-[10px] text-zinc-400" />
              <p class="mt-2 text-[10px] text-zinc-600">otpauth URI</p>
              <input readOnly value={totpInfo()!.uri} class="mt-1 h-8 w-full rounded-lg border border-white/10 bg-black/20 px-2 font-mono text-[9px] text-zinc-500" />
            </div>
          </div>
        </Show>
        <div class="mt-3 flex items-center gap-2">
          <Input value={totpCode()} onInput={setTotpCode} placeholder="6 位动态码" class="!h-8 !w-28" />
          <Btn
            onClick={async () => {
              try {
                const r = await totp.set(true, totpCode());
                setRecovery(r.recovery_codes || []);
                setTotpInfo(await totp.get());
                setMsg("TOTP 已启用，下次登录需动态码");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            启用
          </Btn>
          <Btn
            kind="danger"
            onClick={async () => {
              try {
                await totp.set(false, totpCode());
                setTotpInfo(await totp.get());
                setMsg("TOTP 已关闭");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            关闭
          </Btn>
          <Btn
            onClick={async () => {
              try {
                const r = await totp.regen(totpCode());
                setRecovery(r.recovery_codes || []);
                setMsg("恢复码已重新生成");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            重生成恢复码
          </Btn>
        </div>
        <Show when={recovery().length}>
          <div class="mt-3 rounded-lg border border-amber-400/20 bg-amber-400/[0.05] p-2">
            <p class="text-[10px] text-amber-300">恢复码（仅显示一次，请保存）</p>
            <div class="mt-1 grid grid-cols-2 gap-1 font-mono text-[10px] text-zinc-300">
              <For each={recovery()}>{(c) => <span>{c}</span>}</For>
            </div>
            <a
              class="mt-2 inline-block text-[10px] text-emerald-300 hover:underline"
              download="ufiweb-recovery-codes.txt"
              href={"data:text/plain;charset=utf-8," + encodeURIComponent("UFIWeb TOTP recovery codes\n\n" + recovery().join("\n") + "\n")}
            >
              下载恢复码 TXT
            </a>
          </div>
        </Show>
      </Card>

      <Card title="会话与审计">
        <div class="flex items-center gap-2">
          <span class="text-[11px] text-zinc-500">当前会话 {sess().length} 个</span>
          <Btn
            class="ml-auto"
            kind="danger"
            onClick={async () => {
              try {
                await sessions.revokeAll();
                setSess((await sessions.list()).items);
                setMsg("已踢出其它会话");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            踢出其它会话
          </Btn>
        </div>
        <div class="mt-2 max-h-40 overflow-auto divide-y divide-white/[0.04]">
          <For each={events().slice(0, 12)}>
            {(e) => (
              <div class="flex items-center gap-2 py-1 text-[10px]">
                <span class={e.ok ? "text-emerald-400" : "text-rose-400"}>{e.event}</span>
                <span class="text-zinc-600">{e.detail}</span>
                <span class="ml-auto text-zinc-700">{new Date(e.time * 1000).toLocaleString()}</span>
              </div>
            )}
          </For>
        </div>
      </Card>

      <Card title="API Token">
        <div class="flex items-center gap-2">
          <Input value={tokenName()} onInput={setTokenName} placeholder="名称，如 cli" class="!h-8" />
          <select
            class="h-8 rounded-lg border border-white/10 bg-black/20 px-2 text-xs text-zinc-300"
            value={tokenScope()}
            onChange={(e) => setTokenScope(e.currentTarget.value)}
          >
            <option value="admin">admin</option>
            <option value="readonly">readonly</option>
          </select>
          <Input value={String(tokenHours())} onInput={(v) => setTokenHours(Number(v) || 0)} placeholder="有效小时" class="!h-8 !w-24" />
          <Btn
            onClick={async () => {
              try {
                const r = await tokens.create(tokenName(), tokenScope(), tokenHours());
                setNewToken(r.token);
                setTokenList((await tokens.list()).items);
                setMsg("Token 已创建，仅显示一次");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            创建
          </Btn>
        </div>
        <Show when={newToken()}>
          <input readOnly value={newToken()} class="mt-2 h-8 w-full rounded-lg border border-white/10 bg-black/20 px-2 font-mono text-[10px] text-amber-300" />
        </Show>
        <div class="mt-2 divide-y divide-white/[0.04]">
          <For each={tokenList()}>
            {(t) => (
              <div class="flex items-center gap-2 py-1 text-[10px]">
                <span>{t.name}</span>
                <span class="text-zinc-600">{t.scope}</span>
                <button
                  class="ml-auto text-rose-400/80"
                  onClick={async () => {
                    await tokens.remove(t.name);
                    setTokenList((await tokens.list()).items);
                  }}
                >
                  删除
                </button>
              </div>
            )}
          </For>
        </div>
      </Card>

      <Card title="告警外发">
        <label class="flex items-center gap-2 text-[11px] text-zinc-400">
          <input
            type="checkbox"
            checked={alertsC().enabled}
            onChange={(e) => setAlertsC({ ...alertsC(), enabled: e.currentTarget.checked })}
          />
          启用告警推送（Webhook / Telegram）
        </label>
        <Input value={alertsC().webhook} onInput={(v) => setAlertsC({ ...alertsC(), webhook: v })} placeholder="Webhook URL" class="mt-2" />
        <div class="mt-2 grid grid-cols-2 gap-2">
          <Input value={alertsC().telegram_token} onInput={(v) => setAlertsC({ ...alertsC(), telegram_token: v })} placeholder="Telegram Bot Token" />
          <Input value={alertsC().chat_id} onInput={(v) => setAlertsC({ ...alertsC(), chat_id: v })} placeholder="Chat ID" />
          <Input value={alertsC().smtp_host} onInput={(v) => setAlertsC({ ...alertsC(), smtp_host: v })} placeholder="SMTP Host" />
          <Input value={String(alertsC().smtp_port)} onInput={(v) => setAlertsC({ ...alertsC(), smtp_port: Number(v) || 587 })} placeholder="SMTP Port" />
          <Input value={alertsC().smtp_user} onInput={(v) => setAlertsC({ ...alertsC(), smtp_user: v })} placeholder="SMTP User" />
          <Input value={alertsC().smtp_pass} onInput={(v) => setAlertsC({ ...alertsC(), smtp_pass: v })} type="password" placeholder="SMTP Password" />
          <Input value={alertsC().mail_from} onInput={(v) => setAlertsC({ ...alertsC(), mail_from: v })} placeholder="From" />
          <Input value={alertsC().mail_to} onInput={(v) => setAlertsC({ ...alertsC(), mail_to: v })} placeholder="To" />
        </div>
        <div class="mt-2 flex justify-end gap-2">
          <Btn
            onClick={async () => {
              try {
                const r = await alertsCfg.test();
                setMsg(r.ok ? "测试告警已发送" : r.errors.join("; "));
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            测试
          </Btn>
          <Btn
            onClick={async () => {
              try {
                setAlertsC(await alertsCfg.save(alertsC()));
                setMsg("告警配置已保存");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            保存
          </Btn>
        </div>
      </Card>

      <Card title="性能模式" right={<span class="text-[10px] text-zinc-600">{perf().temp.toFixed(1)}°C</span>}>
        <div class="flex items-center gap-2">
          <select
            class="h-8 rounded-lg border border-white/10 bg-black/20 px-2 text-xs text-zinc-300"
            value={perf().governor}
            onChange={async (e) => {
              try {
                const r = await performance.set(e.currentTarget.value);
                setPerf({ ...perf(), governor: r.governor });
                setMsg("CPU governor 已切换");
              } catch (err) {
                setMsg((err as Error).message);
              }
            }}
          >
            <For each={perf().available}>{(g) => <option value={g}>{g}</option>}</For>
          </select>
          <span class="text-[10px] text-zinc-600">当前 {perf().governor || "—"}</span>
        </div>
      </Card>

      <Card title="DNS 过滤">
        <label class="flex items-center gap-2 text-[11px] text-zinc-400">
          <input
            type="checkbox"
            checked={dnsCfg().enabled}
            onChange={(e) => setDnsCfg({ ...dnsCfg(), enabled: e.currentTarget.checked })}
          />
          启用广告/恶意域名拦截
        </label>
        <div class="mt-2">
          <Input
            value={dnsCfg().url}
            onInput={(v) => setDnsCfg({ ...dnsCfg(), url: v })}
            placeholder="hosts 列表 URL"
          />
        </div>
        <div class="mt-2 flex items-center gap-2 text-[10px] text-zinc-600">
          <span>{dnsCfg().count} 条</span>
          <Btn class="ml-auto" onClick={saveDNS}>
            更新
          </Btn>
        </div>
        <div class="mt-3 border-t border-white/[0.06] pt-3">
          <label class="flex items-center gap-2 text-[11px] text-zinc-400">
            <input
              type="checkbox"
              checked={dohCfg().enabled}
              onChange={async (e) => {
                const c = { ...dohCfg(), enabled: e.currentTarget.checked };
                setDohCfg(c);
                try {
                  setDohCfg(await doh.save(c));
                  setMsg(c.enabled ? "DoH 已启用" : "DoH 已关闭");
                } catch (err) {
                  setMsg((err as Error).message);
                }
              }}
            />
            DoH 加密 DNS
          </label>
          <Input
            value={dohCfg().url}
            onInput={(v) => setDohCfg({ ...dohCfg(), url: v })}
            placeholder="https://cloudflare-dns.com/dns-query"
            class="mt-2"
          />
          <div class="mt-1 flex justify-end">
            <Btn
              onClick={async () => {
                try {
                  setDohCfg(await doh.save(dohCfg()));
                  setMsg("DoH 配置已保存");
                } catch (err) {
                  setMsg((err as Error).message);
                }
              }}
            >
              保存 DoH
            </Btn>
          </div>
        </div>
      </Card>

      <Card
        title="DNS 查询日志"
        right={
          <Btn
            onClick={async () => {
              try {
                setDnsLines((await dns.log()).lines || []);
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            刷新
          </Btn>
        }
      >
        <pre class="h-48 overflow-auto whitespace-pre-wrap rounded-lg bg-black/20 p-2 font-mono text-[9px] leading-relaxed text-zinc-500">
          {dnsLines().slice(-80).join("\n") || "暂无查询日志"}
        </pre>
        <p class="mt-1 text-[9px] text-zinc-600">dnsmasq log-queries，最多显示最近 80 条</p>
      </Card>

      <Card title="备份与恢复">
        <div class="flex flex-wrap items-center gap-2">
          <a href={`/api/backup${fullBackup() ? "?full=1" : ""}`} download="ufiweb-backup.zip">
            <Btn>导出备份</Btn>
          </a>
          <label class="flex items-center gap-1 text-[10px] text-zinc-500">
            <input type="checkbox" checked={fullBackup()} onChange={(e) => setFullBackup(e.currentTarget.checked)} />
            完整（含 WiFi）
          </label>
          <Btn
            onClick={async () => {
              const pw = window.prompt("加密密码（留空则普通 zip）", "");
              if (pw === null) return;
              if (!pw) {
                window.location.href = "/api/backup";
                return;
              }
              const res = await fetch(`/api/backup?password=${encodeURIComponent(pw)}${fullBackup() ? "&full=1" : ""}`);
              if (!res.ok) {
                setMsg("加密导出失败");
                return;
              }
              const blob = await res.blob();
              const a = document.createElement("a");
              a.href = URL.createObjectURL(blob);
              a.download = "ufiweb-backup.zip.enc";
              a.click();
              URL.revokeObjectURL(a.href);
              setMsg("已导出加密备份");
            }}
          >
            加密导出
          </Btn>
          <Input value={backupPass()} onInput={setBackupPass} type="password" placeholder="导入密码（加密包）" class="!h-8 !w-40" />
          <a href="/api/diagnostics" download="ufiweb-diagnostics.zip">
            <Btn>诊断包</Btn>
          </a>
          <input
            type="file"
            accept=".zip"
            onChange={(e) => setPick(e.currentTarget.files?.[0] ?? null)}
            class="text-[11px] text-zinc-500"
          />
          <Btn onClick={doRestore} disabled={!pick()}>
            导入
          </Btn>
        </div>
        <p class="mt-2 text-[10px] text-zinc-600">包含 config、mihomo、远程/代理配置、键鼠脚本；导入后服务重启。</p>
        <div class="mt-4 flex items-center gap-2 border-t border-white/[0.06] pt-3">
          <Input
            value={factoryConfirm()}
            onInput={setFactoryConfirm}
            placeholder='输入 RESET 恢复出厂'
          />
          <Btn kind="danger" disabled={factoryConfirm() !== "RESET"} onClick={doFactory}>
            恢复出厂
          </Btn>
        </div>
      </Card>

      <Card title="TLS 证书" right={<span class="text-[10px] text-zinc-600">{certInfo().ok ? "已加载" : "自签"}</span>}>
        <Show when={certInfo().ok}>
          <p class="text-[10px] text-zinc-500">到期：{new Date((certInfo().not_after || 0) * 1000).toLocaleDateString()}</p>
          <p class="mt-1 truncate text-[9px] text-zinc-600">{certInfo().dns?.join(", ") || certInfo().subject}</p>
        </Show>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <input type="file" accept=".pem,.crt" onChange={(e) => setCertIn(e.currentTarget.files?.[0] ?? null)} class="text-[11px] text-zinc-500" />
          <input type="file" accept=".pem,.key" onChange={(e) => setKeyIn(e.currentTarget.files?.[0] ?? null)} class="text-[11px] text-zinc-500" />
          <Btn
            disabled={!certIn() || !keyIn()}
            onClick={async () => {
              try {
                setCertInfo(await tlsInfo.upload(certIn()!, keyIn()!));
                setMsg("证书已上传，服务将重启");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            上传证书
          </Btn>
        </div>
        <p class="mt-1 text-[10px] text-zinc-600">上传受信任证书后，PWA/Service Worker 才能正常注册。</p>
      </Card>

      <Card title="本地域名">
        <p class="text-[11px] text-zinc-400">USB: <span class="font-mono text-zinc-300">http://usb.ufiweb.lan:8080</span></p>
        <p class="mt-1 text-[11px] text-zinc-400">AP: <span class="font-mono text-zinc-300">http://ap.ufiweb.lan:8080</span></p>
      </Card>

      <Card title="固件升级">
        <div class="flex flex-wrap items-center gap-2">
          <input
            type="file"
            onChange={(e) => setBin(e.currentTarget.files?.[0] ?? null)}
            class="text-[11px] text-zinc-500"
          />
          <Input
            value={binHash()}
            onInput={setBinHash}
            placeholder="SHA256（可选）"
            class="!h-8 !w-64"
          />
          <Btn
            disabled={!bin()}
            onClick={async () => {
              const f = bin();
              if (!f) return;
              try {
                await uploadUpdate(f, binHash());
                setMsg("升级已写入，服务将重启");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            上传升级
          </Btn>
          <Btn
            kind="danger"
            onClick={async () => {
              try {
                await rollback();
                setMsg("已回滚，服务将重启");
              } catch (e) {
                setMsg((e as Error).message);
              }
            }}
          >
            回滚
          </Btn>
        </div>
        <p class="mt-2 text-[10px] text-zinc-600">仅接受 ARM64 ufiweb 二进制；升级前保留上一版用于回滚。</p>
      </Card>

      <Card title="日志"
        right={
          <div class="flex items-center gap-2">
            <Input value={unit()} onInput={setUnit} class="!h-8 !w-32" />
            <Btn onClick={load}>刷新</Btn>
          </div>
        }
      >
        <Show when={lines().length} fallback={<div class="py-8 text-center text-[11px] text-zinc-600">无日志</div>}>
          <pre class="h-[420px] overflow-auto rounded-xl bg-black/30 p-2 text-[10px] leading-relaxed text-zinc-500">
            {lines().join("\n")}
          </pre>
        </Show>
      </Card>
    </div>
  );
}
