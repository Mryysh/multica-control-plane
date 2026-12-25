import { ApiError } from "./api";
import { t } from "../i18n";
import { keepPreviousData, useQuery } from "@tanstack/react-query";

// 列表页统一的数据获取：基于 TanStack Query 管理服务端状态缓存、后台刷新与请求取消。
// - queryKey 为 [load, key]：同一 key 在 staleTime 内命中缓存，切换页面回来无需重新等待；
// - key 变化时显示上一份数据（keepPreviousData），并自动中止旧请求（AbortSignal 原样透传）；
// - retry 返回手动重试；错误文案保持原有约定（需要登录时不显示错误）。
export function useLoad<T>(key: string, load: (signal: AbortSignal) => Promise<T>) {
  const query = useQuery({
    queryKey: ["load", key],
    queryFn: ({ signal }) => load(signal),
    placeholderData: keepPreviousData,
  });
  const retry = () => {
    void query.refetch();
  };
  const unauthorized = query.error instanceof ApiError && query.error.status === 401;
  const error = query.error
    ? unauthorized
      ? ""
      : query.error.message || t("加载失败")
    : "";
  return {
    data: query.data ?? null,
    error,
    loading: query.isFetching,
    retry,
  };
}
