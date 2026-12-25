import { useEffect, useState } from "react";
import { Monitor, Moon, Sun } from "lucide-react";

type ThemeMode = "light" | "system" | "dark";

function applyTheme(mode: ThemeMode) {
  const resolved =
    mode === "system"
      ? window.matchMedia("(prefers-color-scheme: dark)").matches
        ? "dark"
        : "light"
      : mode;
  document.documentElement.setAttribute("data-theme", resolved);
  document.documentElement.style.colorScheme = resolved;
}

export function ThemeToggle() {
  const [mode, setMode] = useState<ThemeMode>("system");

  useEffect(() => {
    let saved: string | null = null;
    try {
      saved = localStorage.getItem("pricetape-theme");
    } catch {}
    const init: ThemeMode = saved === "light" || saved === "dark" || saved === "system" ? saved : "system";
    setMode(init);
    applyTheme(init);

    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = () => {
      let cur: ThemeMode = "system";
      try {
        cur = (localStorage.getItem("pricetape-theme") as ThemeMode) || "system";
      } catch {}
      if (cur === "system") applyTheme("system");
    };
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

  const choose = (next: ThemeMode) => {
    setMode(next);
    try {
      localStorage.setItem("pricetape-theme", next);
    } catch {}
    applyTheme(next);
  };

  return (
    <div className="theme-toggle" role="group" aria-label="切换主题">
      <button type="button" className={`theme-btn ${mode === "light" ? "active" : ""}`} onClick={() => choose("light")} title="浅色">
        <Sun size={14} />
      </button>
      <button type="button" className={`theme-btn ${mode === "system" ? "active" : ""}`} onClick={() => choose("system")} title="跟随系统">
        <Monitor size={14} />
      </button>
      <button type="button" className={`theme-btn ${mode === "dark" ? "active" : ""}`} onClick={() => choose("dark")} title="深色">
        <Moon size={14} />
      </button>
    </div>
  );
}
