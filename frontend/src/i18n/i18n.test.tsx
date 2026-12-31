// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { UserMenu } from "../components/user-menu";
import { LOCALE_OPTIONS, getLocale, setLocale, t } from "./index";

afterEach(() => {
  cleanup();
  setLocale("zh-CN");
});

describe("i18n", () => {
  it("supports Chinese source strings, placeholders and English dictionary", () => {
    expect(getLocale()).toBe("zh-CN");
    expect(t("总览")).toBe("总览");
    expect(t("{tz} · 更新于 {time}", { tz: "GMT+8", time: "17:02" })).toBe("GMT+8 · 更新于 17:02");
    expect(LOCALE_OPTIONS.map((item) => item.value)).toEqual(["zh-CN", "en"]);

    setLocale("en");
    expect(getLocale()).toBe("en");
    expect(document.documentElement.lang).toBe("en");
    expect(t("总览")).toBe("Overview");
    expect(t("{tz} · 更新于 {time}", { tz: "GMT+8", time: "17:02" })).toBe("GMT+8 · Updated 17:02");
    expect(t("missing.message")).toBe("missing.message");
  });

  it("renders the account menu in English after switching locale", () => {
    setLocale("en");
    render(<UserMenu user="Zhang San" roleLabel="Platform admin" theme="system" onTheme={() => {}} />);
    fireEvent.click(screen.getByRole("button", { name: /Zhang San/ }));
    expect(screen.getByText("Theme")).toBeTruthy();
    expect(screen.getByText("Language")).toBeTruthy();
    expect(screen.getByRole("menuitemradio", { name: "English" }).getAttribute("aria-checked")).toBe("true");
    expect(screen.getByRole("menuitem", { name: "Sign out" })).toBeTruthy();
  });
});
