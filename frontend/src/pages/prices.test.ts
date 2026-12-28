import { describe, expect, it } from "vitest";
import { invalidPriceField, looksFree, priceSourceText, splitUnmapped } from "./prices";

const base = { key: "vendor/model", input: "1", output: "2", cache_read: "", cache_write: "", is_free: false };

describe("价目表单校验", () => {
  it("key 是模型名不是数字：正常 key 不该被判非法", () => {
    expect(invalidPriceField(base)).toBeUndefined();
  });

  it("带空格、括号与大写的展示名 key 同样合法", () => {
    expect(invalidPriceField({ ...base, key: "antigravity/Gemini 4 Neon (High)" })).toBeUndefined();
  });

  it("负单价被拦，并指出是哪个字段", () => {
    expect(invalidPriceField({ ...base, input: "-5" })?.[0]).toBe("input");
    expect(invalidPriceField({ ...base, cache_write: "-1" })?.[0]).toBe("cache_write");
  });

  it("非数字被拦", () => {
    expect(invalidPriceField({ ...base, output: "abc" })?.[0]).toBe("output");
  });

  it("必填为空被拦，可留空的字段为空放行", () => {
    expect(invalidPriceField({ ...base, key: "  " })?.[0]).toBe("key");
    expect(invalidPriceField({ ...base, input: "" })?.[0]).toBe("input");
    expect(invalidPriceField({ ...base, cache_read: "", cache_write: "" })).toBeUndefined();
  });

  it("勾了「已确认免费」只查 key：四段单价此时被清空并禁用", () => {
    expect(invalidPriceField({ ...base, is_free: true, input: "", output: "" })).toBeUndefined();
    expect(invalidPriceField({ ...base, is_free: true, key: "  " })?.[0]).toBe("key");
  });
});

describe("免费候选", () => {
  it("名字以 free 结尾才给「标为免费」动作", () => {
    expect(looksFree("codebuddy/model-flash-free")).toBe(true);
    expect(looksFree("openai/gpt-4o:free")).toBe(true);
    expect(looksFree("vendor/free-model")).toBe(false);
    expect(looksFree("codebuddy/model-std")).toBe(false);
  });
});

describe("价目来源文案", () => {
  it("稳定代码翻成中文，未知代码原样显示", () => {
    expect(priceSourceText("manual")).toBe("人工维护");
    expect(priceSourceText("openrouter")).toBe("批量导入");
    expect(priceSourceText("")).toBe("人工维护");
    expect(priceSourceText(undefined)).toBe("人工维护");
    expect(priceSourceText("other")).toBe("other");
  });
});

describe("未映射价目分类", () => {
  it("待补价型号、网关路由分组、模型名未上报、已忽略分开", () => {
    const g = splitUnmapped([
      { key: "antigravity/gemini-pro-orchestrator", tokens: 100, kind: "model" },
      { key: "mcode/unknown", tokens: 50, kind: "unreported" },
      { key: "demo/group/research-failover", tokens: 20, kind: "gateway" },
      { key: "demo/group/custom-failover", tokens: 30, kind: "gateway", ignored: true },
      { key: "legacy/without-kind", tokens: 10 },
    ]);
    expect(g.actionable.map((m) => m.key)).toEqual(["antigravity/gemini-pro-orchestrator", "legacy/without-kind"]);
    expect(g.gateway.map((m) => m.key)).toEqual(["demo/group/research-failover"]);
    expect(g.unreported.map((m) => m.key)).toEqual(["mcode/unknown"]);
    expect(g.ignored.map((m) => m.key)).toEqual(["demo/group/custom-failover"]);
  });
});
