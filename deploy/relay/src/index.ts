// PriceTape Read-Only Allowlisted Overseas Relay (Cloudflare Worker)
// Relays strictly allowlisted public shop catalog GET requests for Beijing ECS
// hosts affected by DNS poisoning or cross-border TCP loss. Never bypasses WAF/403/429.

export interface Env {
  RELAY_SECRET: string;
}

const ALLOWED_HOSTS = new Set([
  // 15 Beijing ECS DNS-poisoned public shops
  "98-xj.com",
  "mfhubs.com",
  "shop.whh985.com",
  "flyai.qzz.io",
  "card.dali2897.com",
  "jzai1688.com",
  "zhanghao66.com",
  "aisou.pro",
  "www.aixiamo.com",
  "shaokai88.vip",
  "cool.cheggnow.com",
  "ai-melody.store",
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

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    if (request.method !== "GET") {
      return new Response("Method Not Allowed", { status: 405 });
    }

    const secret = request.headers.get("X-Relay-Secret") || "";
    if (!env.RELAY_SECRET || secret !== env.RELAY_SECRET) {
      return new Response("Unauthorized", { status: 401 });
    }

    const reqUrl = new URL(request.url);
    const targetRaw = reqUrl.searchParams.get("target");
    if (!targetRaw) {
      return new Response("Missing target parameter", { status: 400 });
    }

    let target: URL;
    try {
      target = new URL(targetRaw);
    } catch {
      return new Response("Invalid target URL", { status: 400 });
    }

    if (
      target.protocol !== "https:" ||
      (target.port !== "" && target.port !== "443") ||
      !ALLOWED_HOSTS.has(target.hostname.toLowerCase())
    ) {
      return new Response("Target host not allowlisted", { status: 403 });
    }

    const upstream = await fetch(target.toString(), {
      method: "GET",
      headers: {
        "User-Agent": "PriceTape-Collector/1.0 (+https://price.ljhboard.cn)",
        Accept: request.headers.get("Accept") || "application/json, text/html, */*",
        "Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
      },
      redirect: "manual",
    });

    const outHeaders = new Headers();
    for (const h of ["Content-Type", "Last-Modified", "ETag", "Cache-Control"]) {
      const v = upstream.headers.get(h);
      if (v) outHeaders.set(h, v);
    }
    outHeaders.set("X-PriceTape-Relay", "cf-worker");

    return new Response(upstream.body, {
      status: upstream.status,
      headers: outHeaders,
    });
  },
};
