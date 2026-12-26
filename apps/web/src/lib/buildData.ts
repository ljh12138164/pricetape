import type { Offer, ProductSummary } from "./api";

const nodeEnv = (globalThis as { process?: { env?: Record<string, string | undefined> } }).process?.env;
const BUILD_API_BASE = (
  nodeEnv?.BUILD_API_BASE ||
  (import.meta.env.BUILD_API_BASE as string | undefined) ||
  ""
).replace(/\/+$/, "");

let productsCachePromise: Promise<ProductSummary[]> | null = null;
const offersCache = new Map<string, Promise<Offer[]>>();

async function fetchJsonWithTimeout<T>(url: string, timeoutMs = 6000): Promise<T | null> {
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), timeoutMs);
  try {
    const res = await fetch(url, {
      headers: { Accept: "application/json", "User-Agent": "PriceTape-AstroBuild/1.0" },
      signal: ctrl.signal,
    });
    if (!res.ok) return null;
    return (await res.json()) as T;
  } catch {
    return null;
  } finally {
    clearTimeout(timer);
  }
}

export function loadBuildProducts(): Promise<ProductSummary[]> {
  if (!BUILD_API_BASE) return Promise.resolve([]);
  if (!productsCachePromise) {
    productsCachePromise = fetchJsonWithTimeout<{ products?: ProductSummary[] }>(
      `${BUILD_API_BASE}/api/v1/products`,
    ).then((d) => (Array.isArray(d?.products) ? d.products : []));
  }
  return productsCachePromise;
}

export function loadBuildOffers(slug: string): Promise<Offer[]> {
  if (!BUILD_API_BASE || !slug) return Promise.resolve([]);
  const existing = offersCache.get(slug);
  if (existing) return existing;
  const p = fetchJsonWithTimeout<{ offers?: Offer[] }>(
    `${BUILD_API_BASE}/api/v1/products/${encodeURIComponent(slug)}/offers?in_stock=true&include_anomaly=false&sort=price_asc&limit=30`,
  ).then((d) => (Array.isArray(d?.offers) ? d.offers : []));
  offersCache.set(slug, p);
  return p;
}
