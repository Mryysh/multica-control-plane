import app from "./app";
import clientsPrices from "./clients-prices";
import statsOps from "./stats";
import agentsWorkspaces from "./agents-workspaces";
import runtimesAuditOps from "./runtime-audit-ops";
import runs from "./runs";
import components from "./components";

const en: Record<string, string> = {
  ...app,
  ...clientsPrices,
  ...statsOps,
  ...agentsWorkspaces,
  ...runtimesAuditOps,
  ...runs,
  ...components,
};

export default en;
