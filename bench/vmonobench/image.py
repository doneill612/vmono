"""The part of a task image that is the same in every arm."""

import shlex
from dataclasses import dataclass

from vmonobench.fixtures import Fixture
from vmonobench.repos import AUTHOR

BASE_IMAGE = "python:3.12-slim@sha256:5b5fe805d367f8f5a359ded6ab2652b7f9a206453ee6ee789c0045ba6ec15016"

CLAUDE_VERSION = "2.1.336"
"""The Claude Code built into every image, so that Harbor does not install
whatever is newest when a trial runs."""

CONTEXT_DIR = "/tmp/workspace"
"""Where an image's setup finds its inputs. It is removed once the workspace is
built: what one arm is told must not be readable from another."""


@dataclass(frozen=True)
class Layout:
    """Where things live in an image. Tests set `root` to build a workspace
    outside a container."""

    root: str = ""
    context: str = CONTEXT_DIR

    @property
    def remotes(self) -> str:
        """Bare repositories standing for the hosted remotes."""
        return f"{self.root}/srv/remotes"

    @property
    def sources(self) -> str:
        """Clones standing for the repos already on the user's machine."""
        return f"{self.root}/src"

    @property
    def work(self) -> str:
        """Where the workspace the agent opens is built."""
        return f"{self.root}/work"


def seed_script(fixture: Fixture, layout: Layout = Layout()) -> str:
    """Shell that creates each repo's remote and source clone from the bare
    repositories in `<context>/seed`, and sets the git identity."""
    name, email = AUTHOR
    lines = [
        "set -euo pipefail",
        f"git config --global user.name {shlex.quote(name)}",
        f"git config --global user.email {shlex.quote(email)}",
        "git config --global init.defaultBranch main",
        f"mkdir -p {layout.remotes} {layout.sources} {layout.work}",
    ]
    for repo in fixture.repos:
        remote = f"{layout.remotes}/{repo.name}.git"
        lines += [
            f"git clone -q --bare {layout.context}/seed/{repo.name}.git {remote}",
            f"git -C {remote} remote remove origin",
            f"git clone -q {remote} {layout.sources}/{repo.name}",
        ]
    return "\n".join(lines) + "\n"


def dockerfile(workdir: str, tools: tuple[str, ...] = (), env: dict[str, str] | None = None) -> str:
    """A task image's Dockerfile.

    The build context holds `workspace/`, whose `setup.sh` builds the arm's
    workspace. `tools` are files in the build context installed into
    `/usr/local/bin`; `env` is set for the agent, the solution and the verifier.
    """
    lines = [
        f"FROM {BASE_IMAGE}",
        # Plain HTTP to the Debian mirrors stalls under Docker Desktop.
        'RUN sed -i "s|http://deb.debian.org|https://deb.debian.org|g" /etc/apt/sources.list.d/debian.sources \\',
        "    && apt-get -o Acquire::Retries=3 update \\",
        "    && apt-get -o Acquire::Retries=3 install -y --no-install-recommends ca-certificates curl git procps \\",
        "    && rm -rf /var/lib/apt/lists/*",
        # The download is large and a dropped connection fails every trial waiting on the layer.
        "RUN for attempt in 1 2 3 4 5; do \\",
        "        curl -fsSL -o /tmp/claude.sh https://downloads.claude.ai/claude-code-releases/bootstrap.sh \\",
        f"            && bash /tmp/claude.sh {CLAUDE_VERSION} && break; \\",
        "        sleep $((attempt * 5)); \\",
        "    done && rm -f /tmp/claude.sh && /root/.local/bin/claude --version",
        "ENV PATH=/root/.local/bin:$PATH",
        *(f"COPY --chmod=755 {tool} /usr/local/bin/{tool}" for tool in tools),
        f"COPY workspace {CONTEXT_DIR}",
        f"RUN bash {CONTEXT_DIR}/setup.sh && rm -rf {CONTEXT_DIR}",
        *(f'ENV {key}="{value}"' for key, value in (env or {}).items()),
        f"WORKDIR {workdir}",
    ]
    return "\n".join(lines) + "\n"
