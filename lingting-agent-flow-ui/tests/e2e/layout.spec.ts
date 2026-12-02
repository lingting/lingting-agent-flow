import { expect, test, type Page } from "@playwright/test";

/**
 * 一级路由与对应的导航标签、页面标题。
 *
 * 环境管理已经并入设置中心（`V2-M1-E1`），独立的环境导航入口被移除；需求工作台
 * （`V2-M3-E2`）与需求页（`V2-M5`）作为一级入口加入，角色管理随后独立成菜单页。
 * 因此这里共有八个一级路由。
 *
 * 正文断言只使用**与接口状态无关**的固定结构文案：这些用例不 stub 任何接口，页面在
 * 后端不可达时会渲染错误提示，断言依赖接口数据的文案会把"后端没起"当成布局缺陷。
 */
const ROUTES = [
  { path: "/overview", label: "概览", text: "健康检查" },
  { path: "/planning", label: "需求工作台", text: "规划上下文" },
  { path: "/requirements", label: "需求", text: "业务状态" },
  { path: "/tasks", label: "任务", text: "创建任务" },
  { path: "/projects", label: "项目", text: "仓库地址" },
  { path: "/machines", label: "机器", text: "节点名称" },
  { path: "/roles", label: "角色", text: "禁用角色仍显示在列表中，但不能用于新任务。" },
  { path: "/settings", label: "设置", text: "环境管理" },
] as const;

/** 收集页面渲染期间的脚本错误，用于断言不存在 React 渲染错误 */
function collectPageErrors(page: Page) {
  const errors: string[] = [];

  page.on("pageerror", (error) => errors.push(error.message));
  page.on("console", (message) => {
    if (message.type() !== "error") return;
    const text = message.text();
    // 资源加载失败与 React 渲染错误无关，这里只关心脚本级错误
    if (text.includes("Failed to load resource")) return;
    errors.push(text);
  });

  return errors;
}

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );

  expect(overflow).toBeLessThanOrEqual(0);
}

test.describe("基础布局", () => {
  for (const route of ROUTES) {
    test(`${route.path} 可访问且导航高亮、页面标题一致`, async ({ page }) => {
      const errors = collectPageErrors(page);

      await page.goto(route.path);

      await expect(page).toHaveURL(new RegExp(`${route.path}$`));
      // 正文断言使用与接口状态无关的固定结构文案。
      await expect(page.locator("main")).toContainText(route.text);
      await expect(page.locator(".ant-menu-item-selected")).toHaveText(route.label);
      await expect(page).toHaveTitle(`AgentFlow - ${route.label}`);
      await expectNoHorizontalOverflow(page);
      expect(errors).toEqual([]);
    });
  }

  test("根路径重定向到概览页", async ({ page }) => {
    await page.goto("/");

    await expect(page).toHaveURL(/\/overview$/);
    await expect(page).toHaveTitle("AgentFlow - 概览");
  });

  test("点击导航切换页面并同步高亮", async ({ page }) => {
    await page.goto("/overview");

    await page.getByRole("menuitem", { name: "项目" }).click();

    await expect(page).toHaveURL(/\/projects$/);
    await expect(page.locator(".ant-menu-item-selected")).toHaveText("项目");
    // 项目页正文断言使用与接口状态无关的固定结构文案（表头）。
    await expect(page.locator("main")).toContainText("仓库地址");
  });

  test("未知路径显示 404 页面", async ({ page }) => {
    const errors = collectPageErrors(page);

    await page.goto("/no-such-page");

    await expect(page.getByText("页面不存在")).toBeVisible();
    await expect(page.getByRole("button", { name: /返回首页/ })).toBeVisible();
    await expectNoHorizontalOverflow(page);
    expect(errors).toEqual([]);
  });

  test("404 页面可以返回概览页", async ({ page }) => {
    await page.goto("/no-such-page");

    await page.getByRole("button", { name: /返回首页/ }).click();

    await expect(page).toHaveURL(/\/overview$/);
    await expect(page.locator(".ant-menu-item-selected")).toHaveText("概览");
  });
});

test.describe("响应式布局", () => {
  test("窄视口下侧栏切换为抽屉且不覆盖内容", async ({ page }) => {
    await page.setViewportSize({ width: 420, height: 820 });
    await page.goto("/tasks");

    // 抽屉展示方式下侧栏默认隐藏，内容区独占宽度
    await expect(page.locator(".sidebar-layout__sidebar")).toHaveCount(0);
    await expect(page.locator("main")).toContainText("创建任务");
    await expectNoHorizontalOverflow(page);

    await page.getByRole("button", { name: "切换侧边栏" }).click();

    await expect(page.locator(".ant-drawer")).toBeVisible();
    await expect(page.locator(".ant-drawer").getByRole("menuitem", { name: "项目" })).toBeVisible();
    await expectNoHorizontalOverflow(page);
  });

  test("桌面视口显示完整侧栏与导航", async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto("/settings");

    await expect(page.locator(".sidebar-layout__sidebar")).toBeVisible();
    await expect(page.getByRole("menuitem")).toHaveCount(ROUTES.length);
    await expectNoHorizontalOverflow(page);
  });
});
