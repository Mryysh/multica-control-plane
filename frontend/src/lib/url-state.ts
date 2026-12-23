import { useEffect, useState } from "react";

// useUrlParam 把页内筛选、标签页、分页等状态同步到 URL query：
// - 写回用 replaceState，不额外堆历史记录；保留现有 p / days / q 等其它参数；
// - 浏览器后退/前进触发 popstate 时重新读取，值不在 allowed 内回落到 fallback；
// - fallback 不写进 URL，保持链接干净。
export function useUrlParam<T extends string = string>(
  key: string,
  fallback: T,
  allowed?: readonly T[],
): [T, (next: T) => void] {
  const normalize = (raw: string | null): T => {
    if (raw == null || raw === "") return fallback;
    if (allowed && !allowed.includes(raw as T)) return fallback;
    return raw as T;
  };
  const [value, setValue] = useState<T>(() => normalize(new URLSearchParams(location.search).get(key)));
  useEffect(() => {
    const onPop = () => setValue(normalize(new URLSearchParams(location.search).get(key)));
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
    // normalize 依赖 key / fallback / allowed；调用方传字面量与模块级常量。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  const update = (next: T) => {
    setValue(next);
    const params = new URLSearchParams(location.search);
    if (!next || next === fallback) params.delete(key);
    else params.set(key, next);
    const qs = params.toString();
    history.replaceState({}, "", qs ? location.pathname + "?" + qs : location.pathname);
  };
  return [value, update];
}
