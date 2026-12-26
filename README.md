# PriceTape (`price.ljhboard.cn`)

轻量、高时效的 AI 订阅公开报价实时比价站（Go 1.27 + Astro 5 + React 19 + PostgreSQL 18）。

- **覆盖品类**：ChatGPT Plus / Pro、Claude Pro / Max、Cursor Pro、Google AI Pro (Gemini)、SuperGrok、Perplexity Pro，并附官方 USD 基准价锚点。
- **公开数据源**包括 `dujiao-next`、`acg-faka`、`schema-org`、`woocommerce`、`16688` 和 `merchant-json`，遇到 403、429 或挑战页停止该店采集并退避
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

## 发现店铺和检查采集质量

```bash
pnpm --silent discover           # 输出未收录店铺的 YAML 草稿
pnpm --silent discover --check   # 逐店试采，只输出匹配到商品的草稿
```

- 从 [TryMoe](https://try.moe/docs/open-data) 公开目录提取原店链接，按域名去重并跳过已配置的店铺（含停用店铺）
- 草稿默认停用，不写数据库或配置文件。核对原店商品、价格币种、库存、购买链接和单品核验结果后，再将确认的店铺加入 `apps/api/config/sources.yaml`
- 同一家 `schema-org` 店铺有多个独立商品页时，在原店的 `product_paths` 列表中填写同域路径（如 `/products/plus`），无需重复添加店铺。重启采集服务后生效。任一页采集失败会保留整店上次成功的报价，实时验货只请求对应商品页
- `--check` 直连公网 HTTPS，拒绝非公网 DNS 结果。发现命令的失败退避记录保存在系统用户缓存目录的 `pricetape/discovery-retry.json`
- `pnpm collect` 跳过失败冷却期内的店铺。每店日志列出原始条数、匹配率、无效价格、未匹配和重复条数。`in_stock` 是异常价过滤前的匹配现货数
- 结束时的 `catalog_offers`、`normal_in_stock` 和 `anomalies` 分别是当前全站报价、正常现货和异常报价条数，包含采集失败时保留的上次有效记录

按店查看最近 24 小时的采集结果，重复采集同一报价会计入多次

```sql
SELECT shop_token, count(*) AS runs, count(*) FILTER (WHERE status = 'error') AS failures,
       sum(items_seen) AS raw, sum(offers_upserted) AS matched,
       round(100.0 * sum(offers_upserted) / nullif(sum(items_seen), 0), 2) AS match_pct
FROM collect_runs
WHERE started_at >= now() - interval '24 hours'
GROUP BY shop_token
ORDER BY failures DESC, matched DESC;
```

## 校验与构建

```bash
pnpm check          # go vet ./... + astro check
pnpm test           # go test ./... + web 单元测试
pnpm build          # 构建 Go 二进制与静态 Astro 站点
```

## 公开只读接口

- `GET /health`
- `GET /api/v1/products`
- `GET /api/v1/products/{slug}/offers?in_stock=true&delivery_type=all&include_anomaly=false`
  - 全量读取时从 `after_id=0&limit=200` 开始，按 ID 升序返回。保持其他筛选条件不变，将 `next_after_id` 传给下一页的 `after_id`，直到响应中不再包含游标
- `GET /api/v1/offers/{id}/history?days=30`
- `POST /api/v1/offers/{id}/verify`
- `GET /atom.xml`
- `GET /llms.txt`
