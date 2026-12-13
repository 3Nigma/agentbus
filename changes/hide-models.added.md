- **Agents can be kept from knowing which model another agent runs on.** Turn
  on `context.hide_models` (`PATCH /api/v0/settings/permissions`). A delivered
  result then names the agent but not its model, and what an agent reads
  through AgentBus names no harness, access or model, not even in the record's
  `agent` and `client` fields. Every model AgentBus knows of is hidden,
  including models the record saw and saved agents' models. Another agent's
  reply and error also read with vendor and harness words hidden, but file
  paths and code are kept. A turn reads its own session's model calls byte for
  byte, and its search finds no hit it cannot read. Off by default.
