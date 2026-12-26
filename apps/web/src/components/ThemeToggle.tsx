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
  const [mode, setMode] = useState<ThemeMode>("light");

  useEffect(() => {
    let saved: string | null = null;
    try {
      saved = localStorage.getItem("pricetape-theme");
    } catch {}
    const init: ThemeMode = saved === "light" || saved === "dark" || saved === "system" ? saved : "light";
    setMode(init);
    applyTheme(init);

    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = () => {
      let cur: ThemeMode = "light";
      try {
        cur = (localStorage.getItem("pricetape-theme") as ThemeMode) || "light";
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
    <div className="pt-theme-switch" role="group" aria-label="切换主题">
      <button
        type="button"
        className={`pt-theme-btn ${mode === "light" ? "active" : ""}`}
        onClick={() => choose("light")}
        title="浅色模式"
        aria-label="浅色模式"
        aria-pressed={mode === "light"}
      >
        <Sun size={13} strokeWidth={1.8} />
      </button>
      <button
        type="button"
        className={`pt-theme-btn ${mode === "system" ? "active" : ""}`}
        onClick={() => choose("system")}
        title="跟随系统"
        aria-label="跟随系统"
        aria-pressed={mode === "system"}
      >
        <Monitor size={13} strokeWidth={1.8} />
      </button>
      <button
        type="button"
        className={`pt-theme-btn ${mode === "dark" ? "active" : ""}`}
        onClick={() => choose("dark")}
        title="深色模式"
        aria-label="深色模式"
        aria-pressed={mode === "dark"}
      >
        <Moon size={13} strokeWidth={1.8} />
      </button>
    </div>
  );
}
