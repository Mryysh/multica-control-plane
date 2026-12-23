import { QueryClient } from "@tanstack/react-query";

// 全局查询客户端：useLoad 基于它复用服务端状态、后台刷新与请求取消；
// api.ts 在写操作成功后调用 invalidateQueries，避免修改后仍看到旧结果。
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      gcTime: 5 * 60_000,
      retry: false,
      refetchOnWindowFocus: false,
    },
  },
});
