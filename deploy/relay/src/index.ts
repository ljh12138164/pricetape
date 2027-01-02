// PriceTape Read-Only Allowlisted Overseas Relay (Cloudflare Worker)
// Relays strictly allowlisted public shop catalog GET requests for Beijing ECS
// hosts affected by DNS poisoning or cross-border TCP loss. Never bypasses WAF/403/429.

interface RateLimitBinding {
  limit(options: { key: string }): Promise<{ success: boolean }>;
}

export interface Env {
  RELAY_SECRET: string;
  ALLOWED_IPS?: string;
  RELAY_RL?: RateLimitBinding;
  UNAUTH_RL?: RateLimitBinding;
}

const ALLOWED_HOSTS = new Set([
  // 12 Beijing ECS DNS-poisoned public shops verified HTTP 200 via relay
  "mfhubs.com",
  "shop.whh985.com",
  "flyai.qzz.io",
  "card.dali2897.com",
  "jzai1688.com",
  "zhanghao66.com",
  "www.aixiamo.com",
  "shaokai88.vip",
  "cool.cheggnow.com",
  "ki1.me",
  "gptplus.cv",
  "upclaude.com",
  // 8 Beijing cross-border TCP/TLS timeout public shops
  "xingqiaosub.com",
  "gssyxzz.top",
  "aihuatian.top",
  "yufenggpt.com",
  "gptmiao.com",
  "ycy.baibaicat.site",
  "kw.yaoyao.chat",
  "www.chu10086.com",
]);

const BASE_HEADERS = {
  "X-Robots-Tag": "noindex, nofollow",
  "X-Content-Type-Options": "nosniff",
  "Cache-Control": "no-store",
};

async function timingSafeEqualStr(a: string, b: string): Promise<boolean> {
  const enc = new TextEncoder();
  const [ha, hb] = await Promise.all([
    crypto.subtle.digest("SHA-256", enc.encode(a)),
    crypto.subtle.digest("SHA-256", enc.encode(b)),
  ]);
  const ba = new Uint8Array(ha);
  const bb = new Uint8Array(hb);
  const subtle = crypto.subtle as SubtleCrypto & {
    timingSafeEqual?: (x: ArrayBufferView, y: ArrayBufferView) => boolean;
  };
  if (typeof subtle.timingSafeEqual === "function") {
    return subtle.timingSafeEqual(ba, bb);
  }
  let diff = 0;
  for (let i = 0; i < ba.length; i++) diff |= ba[i]! ^ bb[i]!;
  return diff === 0;
}

function isIPAllowed(clientIP: string, allowedCSV?: string): boolean {
  const raw = (allowedCSV || "").trim();
  if (!raw) return true;
  const set = new Set(raw.split(",").map((s) => s.trim()).filter(Boolean));
  return set.size === 0 || set.has(clientIP);
}

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    if (request.method !== "GET") {
      return new Response("Method Not Allowed", { status: 405, headers: BASE_HEADERS });
    }

    const clientIP = request.headers.get("CF-Connecting-IP") || "unknown";
    if (!isIPAllowed(clientIP, env.ALLOWED_IPS)) {
      return new Response("Forbidden", { status: 403, headers: BASE_HEADERS });
    }

    const secret = request.headers.get("X-Relay-Secret") || "";
    const authed = Boolean(env.RELAY_SECRET) && (await timingSafeEqualStr(secret, env.RELAY_SECRET));
    if (!authed) {
      if (env.UNAUTH_RL) {
        const { success } = await env.UNAUTH_RL.limit({ key: `unauth:${clientIP}` });
        if (!success) {
          return new Response("Too Many Requests", {
            status: 429,
            headers: { ...BASE_HEADERS, "Retry-After": "60" },
          });
        }
      }
      return new Response("Unauthorized", { status: 401, headers: BASE_HEADERS });
    }

    if (env.RELAY_RL) {
      const { success } = await env.RELAY_RL.limit({ key: `auth:${clientIP}` });
      if (!success) {
        return new Response("Too Many Requests", {
          status: 429,
          headers: { ...BASE_HEADERS, "Retry-After": "60" },
        });
      }
    }

    const reqUrl = new URL(request.url);
    const targetRaw = reqUrl.searchParams.get("target");
    if (!targetRaw) {
      return new Response("Missing target parameter", { status: 400, headers: BASE_HEADERS });
    }

    let target: URL;
    try {
      target = new URL(targetRaw);
    } catch {
      return new Response("Invalid target URL", { status: 400, headers: BASE_HEADERS });
    }

    if (
      target.protocol !== "https:" ||
      (target.port !== "" && target.port !== "443") ||
      !ALLOWED_HOSTS.has(target.hostname.toLowerCase())
    ) {
      return new Response("Target host not allowlisted", { status: 403, headers: BASE_HEADERS });
    }

    let upstream: Response;
    try {
      upstream = await fetch(target.toString(), {
        method: "GET",
        headers: {
          "User-Agent": "PriceTape-Collector/1.0 (+https://price.ljhboard.cn)",
          Accept: request.headers.get("Accept") || "application/json, text/html, */*",
          "Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
        },
        redirect: "manual",
        signal: AbortSignal.timeout(15_000),
      });
    } catch (cause) {
      const timedOut = cause instanceof Error && cause.name === "TimeoutError";
      return new Response(timedOut ? "Upstream timeout" : "Upstream fetch failed", {
        status: timedOut ? 504 : 502,
        headers: BASE_HEADERS,
      });
    }

    const outHeaders = new Headers();
    for (const h of ["Content-Type", "Last-Modified", "ETag", "Cache-Control"]) {
      const v = upstream.headers.get(h);
      if (v) outHeaders.set(h, v);
    }
    outHeaders.set("X-PriceTape-Relay", "cf-worker");
    outHeaders.set("X-Content-Type-Options", "nosniff");
    outHeaders.set("X-Robots-Tag", "noindex, nofollow");

    return new Response(upstream.body, {
      status: upstream.status,
      headers: outHeaders,
    });
  },
};
