// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { useLoad } from "./useLoad";

function wrapperFor(client: QueryClient) {
  return ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

describe("useLoad（TanStack Query）", () => {
  it("加载成功返回数据，并把 AbortSignal 传给请求", async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } });
    const load = vi.fn(async (signal: AbortSignal) => {
      expect(signal).toBeInstanceOf(AbortSignal);
      return { ok: 1 };
    });
    const { result } = renderHook(() => useLoad("t1", load), { wrapper: wrapperFor(client) });
    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.data).toEqual({ ok: 1 });
    expect(result.current.error).toBe("");
    expect(load).toHaveBeenCalledTimes(1);
  });

  it("同一缓存键在有效期内复用缓存，重新挂载不重复请求", async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 30_000, gcTime: 60_000 } } });
    const load = vi.fn(async () => "data");
    const first = renderHook(() => useLoad("cache-key", load), { wrapper: wrapperFor(client) });
    await waitFor(() => expect(first.result.current.data).toBe("data"));
    first.unmount();
    const second = renderHook(() => useLoad("cache-key", load), { wrapper: wrapperFor(client) });
    expect(second.result.current.data).toBe("data");
    expect(load).toHaveBeenCalledTimes(1);
  });

  it("失败返回错误信息，重试会重新请求", async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } });
    let calls = 0;
    const load = vi.fn(async () => {
      calls += 1;
      if (calls === 1) throw new Error("网络异常");
      return "ok";
    });
    const { result } = renderHook(() => useLoad("err-key", load), { wrapper: wrapperFor(client) });
    await waitFor(() => expect(result.current.error).toBe("网络异常"));
    await act(async () => {
      result.current.retry();
    });
    await waitFor(() => expect(result.current.data).toBe("ok"));
    expect(load).toHaveBeenCalledTimes(2);
  });
});
