"""The agent every arm runs: Harbor's Claude Code in a trusted workspace."""

import shlex

from harbor.agents.installed.claude_code import ClaudeCode
from harbor.environments.base import BaseEnvironment

TRUST = (
    "import json, os, pathlib, sys; "
    "config = pathlib.Path(sys.argv[1]); config.mkdir(parents=True, exist_ok=True); "
    "(config / '.claude.json').write_text("
    "json.dumps({'projects': {os.getcwd(): {'hasTrustDialogAccepted': True}}}))"
)
"""Marks the working directory as trusted in the config directory given as the
first argument."""


class TrustedClaudeCode(ClaudeCode):
    """Claude Code started in a workspace its user has already trusted.

    Someone opening a workspace accepts the trust dialog once. Without that,
    Claude Code ignores a project's permissions and does not load its plugins,
    which includes the vmono plugin and its session-start hook. Harbor runs it
    with an empty config directory, so the acceptance is written there before it
    starts. Every arm uses this agent, so that they differ only in what is in
    the workspace.
    """

    async def setup(self, environment: BaseEnvironment) -> None:
        await super().setup(environment)
        config = (self.environment_logs_dir / "sessions").as_posix()
        await self.exec_as_agent(environment, command=f"python3 -c {shlex.quote(TRUST)} {shlex.quote(config)}")
