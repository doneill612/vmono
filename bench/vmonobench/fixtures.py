"""Fixtures: the repositories and package text that tasks run against."""

import re
import tomllib
from dataclasses import dataclass
from pathlib import Path

ACTIVE = "active"
REFERENCE = "reference"

NAME = re.compile(r"[a-z0-9][a-z0-9-]*")
"""Names of fixtures, repos, tasks and sessions. They become paths, package and
branch names, and environment variable suffixes, so only the plainest form is
accepted."""

COMMIT = re.compile(r"[0-9a-f]{40}")

REQUIREMENT = re.compile(r"([A-Za-z0-9][A-Za-z0-9._-]*)==([A-Za-z0-9.+!_-]+)")
"""One line of a fixture's `requirements.txt`: a distribution pinned to one
exact version."""


class SpecError(ValueError):
    """A fixture or task definition that cannot be used."""


@dataclass(frozen=True)
class Repo:
    """One repository of a fixture.

    Its content comes from exactly one place: `path`, a directory of plain files
    committed afresh (for synthetic fixtures), or `git` at the full commit hash
    `rev` (for real ones).

    `import_path`, relative to the repo's top, is the directory Python
    imports its packages from (`src` for a src layout, `.` for the top). Repos
    that give one are importable from every Python in the image, wherever the
    arm puts them.
    """

    name: str
    mode: str
    role: str
    path: Path | None = None
    git: str | None = None
    rev: str | None = None
    import_path: str | None = None


@dataclass(frozen=True)
class Fixture:
    """A repo set with the text that describes it to an agent.

    `purpose`, `context` and `notes` are handed to vmono. `handwritten` is the
    context file of the hand-rolled baseline, written by a person with the same
    facts; `{branch}` in it stands for the branch a task works on.

    `requirements` are the lines of the optional `requirements.txt`: every
    third-party distribution the repos and their tests need, each pinned to
    an exact version. They are installed without their dependencies, so the
    list must be complete, and so that pip never installs a released copy of
    a repo under test in place of the workspace's.
    """

    name: str
    dir: Path
    repos: tuple[Repo, ...]
    purpose: str
    context: str
    notes: tuple[str, ...]
    handwritten: str
    requirements: tuple[str, ...] = ()

    def repo(self, name: str) -> Repo:
        for repo in self.repos:
            if repo.name == name:
                return repo
        raise KeyError(name)

    @property
    def active(self) -> tuple[Repo, ...]:
        return tuple(r for r in self.repos if r.mode == ACTIVE)

    @property
    def references(self) -> tuple[Repo, ...]:
        return tuple(r for r in self.repos if r.mode == REFERENCE)


def load_fixture(directory: Path) -> Fixture:
    """Read the fixture in `directory`, named after it.

    The directory holds `fixture.toml`, `package/purpose.md`,
    `handwritten/AGENTS.md` and, optionally, `package/context.md` and
    `package/notes.md` (one note per `- ` line).
    """
    name = directory.name
    check_name(name, "fixture")
    data = read_toml(directory / "fixture.toml")
    repos = tuple(_repo(directory, entry) for entry in data.get("repos", []))
    names = [r.name for r in repos]
    if len(set(names)) != len(names):
        raise SpecError(f"fixture {name}: two repos share a name")
    if not any(r.mode == ACTIVE for r in repos):
        raise SpecError(f"fixture {name}: needs at least one active repo")

    context = directory / "package" / "context.md"
    notes = directory / "package" / "notes.md"
    requirements = directory / "requirements.txt"
    return Fixture(
        name=name,
        dir=directory,
        repos=repos,
        purpose=read_text(directory / "package" / "purpose.md"),
        context=read_text(context) if context.exists() else "",
        notes=_notes(notes) if notes.exists() else (),
        handwritten=read_text(directory / "handwritten" / "AGENTS.md"),
        requirements=_requirements(requirements, names) if requirements.exists() else (),
    )


def check_name(name: str, what: str) -> None:
    if not NAME.fullmatch(name):
        raise SpecError(f"{what} name {name!r} must be lowercase letters, digits and dashes")


def read_toml(path: Path) -> dict:
    try:
        return tomllib.loads(read_text(path))
    except tomllib.TOMLDecodeError as err:
        raise SpecError(f"{path}: {err}") from err


def read_text(path: Path) -> str:
    """The content of a required, non-empty file."""
    if not path.is_file():
        raise SpecError(f"missing {path}")
    text = path.read_text()
    if not text.strip():
        raise SpecError(f"{path} is empty")
    return text


def _repo(directory: Path, entry: dict) -> Repo:
    unknown = set(entry) - {"name", "mode", "role", "path", "git", "rev", "import_path"}
    if unknown:
        raise SpecError(f"{directory.name}: unknown repo keys {sorted(unknown)}")
    name = entry.get("name", "")
    check_name(name, "repo")
    mode = entry.get("mode")
    if mode not in (ACTIVE, REFERENCE):
        raise SpecError(f"repo {name}: mode must be {ACTIVE!r} or {REFERENCE!r}")
    role = entry.get("role", "")
    import_path = entry.get("import_path")
    if import_path is not None:
        parts = Path(import_path).parts
        if not import_path or Path(import_path).is_absolute() or ".." in parts or "\\" in import_path:
            raise SpecError(f"repo {name}: import_path must be a directory inside the repo, such as src or .")
        import_path = Path(import_path).as_posix()
    path, git, rev = entry.get("path"), entry.get("git"), entry.get("rev")
    if (path is None) == (git is None):
        raise SpecError(f"repo {name}: give either path or git")
    if path is not None:
        if rev is not None:
            raise SpecError(f"repo {name}: rev only applies to git")
        source = directory / path
        if not source.is_dir():
            raise SpecError(f"repo {name}: {source} is not a directory")
        return Repo(name, mode, role, path=source, import_path=import_path)
    if rev is None or not COMMIT.fullmatch(rev):
        raise SpecError(f"repo {name}: pin git with rev, a full 40-character commit hash")
    return Repo(name, mode, role, git=git, rev=rev, import_path=import_path)


def _notes(path: Path) -> tuple[str, ...]:
    notes = []
    for line in path.read_text().splitlines():
        if not line.strip():
            continue
        if not line.startswith("- "):
            raise SpecError(f"{path}: every line must be a note starting with '- '")
        notes.append(line[2:].strip())
    return tuple(notes)


def _requirements(path: Path, repos: list[str]) -> tuple[str, ...]:
    """The pinned lines of a `requirements.txt`, skipping blank lines and
    `#` comments."""
    lines = []
    for line in path.read_text().splitlines():
        line = line.split("#", 1)[0].strip()
        if not line:
            continue
        match = REQUIREMENT.fullmatch(line)
        if not match:
            raise SpecError(f"{path}: {line!r} must pin one version, as name==version")
        if re.sub(r"[-_.]+", "-", match.group(1)).lower() in repos:
            raise SpecError(f"{path}: {match.group(1)} is a repo of the fixture, so it comes from the workspace")
        lines.append(line)
    return tuple(lines)
