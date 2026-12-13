- **Agents can be kept from knowing which model another agent runs on.** Turn
  on `context.hide_models` (`PATCH /api/v0/settings/permissions`). A delivered
  result then names the agent but not its model, and what an agent reads
  through AgentBus names no harness, access or model. Off by default.
