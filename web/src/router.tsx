import {
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
} from "@tanstack/react-router";
import { Layout } from "@/components/Layout";
import { LabsPage } from "@/pages/Labs";
import { LabDetailPage } from "@/pages/LabDetail";
import { SettingsPage } from "@/pages/Settings";
import { SessionsPage } from "@/pages/Sessions";
import { ScenariosPage } from "@/pages/Scenarios";
import { ScenarioEditorPage } from "@/pages/ScenarioEditor";

const rootRoute = createRootRoute({ component: Outlet });

const layoutRoute = createRoute({
  id: "layout",
  getParentRoute: () => rootRoute,
  component: Layout,
});

const labsRoute = createRoute({
  getParentRoute: () => layoutRoute,
  path: "/",
  component: LabsPage,
});

const labDetailRoute = createRoute({
  getParentRoute: () => layoutRoute,
  path: "/labs/$slug",
  component: LabDetailPage,
});

const sessionsRoute = createRoute({
  getParentRoute: () => layoutRoute,
  path: "/sessoes",
  component: SessionsPage,
});

const settingsRoute = createRoute({
  getParentRoute: () => layoutRoute,
  path: "/conta",
  component: SettingsPage,
});

const scenariosRoute = createRoute({
  getParentRoute: () => layoutRoute,
  path: "/cenarios",
  component: ScenariosPage,
});

const scenarioEditorRoute = createRoute({
  getParentRoute: () => layoutRoute,
  path: "/cenarios/$id",
  component: ScenarioEditorPage,
});

const routeTree = rootRoute.addChildren([
  layoutRoute.addChildren([
    labsRoute,
    labDetailRoute,
    sessionsRoute,
    settingsRoute,
    scenariosRoute,
    scenarioEditorRoute,
  ]),
]);

export const router = createRouter({ routeTree });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
