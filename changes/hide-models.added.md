- **Agents can be kept from knowing which model another agent runs on.** Turn
  on `context.hide_models` (`PATCH /api/v0/settings/permissions`). A delivered
  result then names the agent but not its model, and what an agent reads
  through AgentBus names no harness, access or model. Another agent's reply
  and error also read with vendor and harness words hidden. Off by default.
