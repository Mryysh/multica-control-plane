import { describe, expect, it } from "vitest";

import { auditReasonHeader } from "./audit";

describe("auditReasonHeader", () => {
  it("percent-encodes Chinese reasons so fetch can send them", () => {
    const reason = "新项目组 100%";
    const headers = auditReasonHeader(reason);

    expect(headers["X-Audit-Reason"]).toBe(encodeURIComponent(reason));
    for (const char of headers["X-Audit-Reason"]) {
      expect(char.charCodeAt(0)).toBeLessThan(128);
    }
    expect(() => new Headers(headers)).not.toThrow();
  });

  it("omits empty reasons", () => {
    expect(auditReasonHeader("   ")).toEqual({});
  });
});
