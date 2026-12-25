# PriceTape (`price.ljhboard.cn`)

轻量、高时效的 AI 订阅公开报价实时比价站（Go 1.27 + Astro 5 + React 19 + PostgreSQL 18）。

- **覆盖品类**：ChatGPT Plus / Pro、Claude Pro / Max、Cursor Pro、Google AI Pro (Gemini)、SuperGrok、Perplexity Pro，并附官方 USD 基准价锚点。
- **方案 A 合规数据源**：仅直连公开免反爬 HTTP/JSON 源（`dujiao-next`、`acg-faka`、`16688`、`merchant-json`），不绕过 WAF/CAPTCHA，遇 403/429 或 HTML 挑战页自动熔断退避。
- **高频增量刷新 + 点前即时核验**：`hot` (5m) / `warm` (15m) / `cold` (2h) 分级调度，单店独立事务入库；`POST /api/v1/offers/{id}/verify` 内置 `singleflight` 并发合并、60s 冷却与 2.5s 硬超时。
- **低内存部署**：单二进制 Go 服务（`<64 MiB` RSS）+ 宿主机 Nginx 直出静态 Astro 产物，共享北京 ECS PostgreSQL 18 实例。

## 本地开发

```bash
cp .env.example .env
pnpm install
pnpm db:up          # 启动本地 PG18 (127.0.0.1:55434)
pnpm collect        # 执行一次公开店铺增量采集
pnpm dev            # 同时启动 Go API (:8091) 与 Astro (:4322)
```

## 校验与构建

```bash
pnpm check          # go vet ./... + astro check
pnpm test           # go test ./...
pnpm build          # 构建 Go 二进制与静态 Astro 站点
```

## 公开只读接口

- `GET /health`
- `GET /api/v1/products`
- `GET /api/v1/products/{slug}/offers?in_stock=true&delivery_type=all&include_anomaly=false`
- `GET /api/v1/offers/{id}/history?days=30`
- `POST /api/v1/offers/{id}/verify`
- `GET /atom.xml`
- `GET /llms.txt`
