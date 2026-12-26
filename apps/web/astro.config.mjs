import http from "node:http";
import { defineConfig } from "astro/config";
import react from "@astrojs/react";

const DEV_API_PREFIXES = ["/api/", "/atom.xml", "/llms.txt", "/health"];

function devBackendProxyPlugin() {
  return {
    name: "pricetape-dev-backend-proxy",
    configureServer(server) {
      const handle = (req, res, next) => {
        const url = req.url || "";
        if (!DEV_API_PREFIXES.some((p) => url.startsWith(p))) return next();
        const proxyReq = http.request(
          {
            hostname: "127.0.0.1",
            port: 8091,
            path: url,
            method: req.method,
            headers: { ...req.headers, host: "127.0.0.1:8091" },
          },
          (proxyRes) => {
            res.writeHead(proxyRes.statusCode || 502, proxyRes.headers);
            proxyRes.pipe(res, { end: true });
          },
        );
        proxyReq.on("error", () => {
          if (!res.headersSent) res.writeHead(502, { "Content-Type": "text/plain" });
          res.end("Local PriceTape Go API unavailable on 127.0.0.1:8091");
        });
        req.pipe(proxyReq, { end: true });
      };
      return () => {
        server.middlewares.stack.unshift({ route: "", handle });
      };
    },
  };
}

export default defineConfig({
  output: "static",
  site: process.env.PUBLIC_SITE_URL || "https://price.ljhboard.cn",
  trailingSlash: "always",
  devToolbar: { enabled: false },
  integrations: [react()],
  build: {
    assets: "_astro",
    inlineStylesheets: "always",
  },
  vite: {
    plugins: [devBackendProxyPlugin()],
  },
});
