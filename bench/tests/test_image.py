from helpers import isolated_env, layout_for, run, seed
from vmonobench.fixtures import Repo, load_fixture
from vmonobench.image import CONTEXT_DIR, dockerfile, seed_script
from vmonobench.repos import materialize


def test_the_same_files_give_the_same_commit(fixture_dir, tmp_path):
    repo = load_fixture(fixture_dir).repo("api")
    assert materialize(repo, tmp_path / "a.git") == materialize(repo, tmp_path / "b.git")


def test_a_git_repo_stops_at_its_pinned_commit(tmp_path):
    env = isolated_env(tmp_path / "home")
    upstream = tmp_path / "upstream"
    commit = "git -c user.name=a -c user.email=a@example.com commit -q --allow-empty -m"
    run(f"git init -q -b main {upstream} && cd {upstream} && {commit} one", env)
    pinned = run(f"git -C {upstream} rev-parse HEAD", env)
    run(f"cd {upstream} && {commit} two", env)

    repo = Repo("lib", "active", "", git=str(upstream), rev=pinned)
    assert materialize(repo, tmp_path / "lib.git") == pinned
    assert run(f"git -C {tmp_path}/lib.git log --all --format=%s", env) == "one"


def test_a_git_repo_arrives_without_its_history_and_is_fetched_once(tmp_path):
    env = isolated_env(tmp_path / "home")
    upstream = tmp_path / "upstream"
    commit = "git -c user.name=a -c user.email=a@example.com commit -q --allow-empty -m"
    run(f"git init -q -b main {upstream} && cd {upstream} && {commit} one && {commit} two", env)
    pinned = run(f"git -C {upstream} rev-parse HEAD", env)

    repo = Repo("lib", "active", "", git=str(upstream), rev=pinned)
    cache = tmp_path / "cache"
    assert materialize(repo, tmp_path / "a.git", cache) == pinned
    run(f"rm -rf {upstream}", env)
    assert materialize(repo, tmp_path / "b.git", cache) == pinned, "the second fetch comes from the cache"
    for seed in ("a.git", "b.git"):
        assert run(f"git -C {tmp_path}/{seed} log --all --format=%s", env) == "two"
    assert len(list(cache.iterdir())) == 1


def test_seeding_makes_a_remote_and_a_source_clone_per_repo(fixture_dir, tmp_path):
    fixture = load_fixture(fixture_dir)
    layout = layout_for(tmp_path)
    commits = seed(fixture, layout)
    env = isolated_env(tmp_path / "home")

    run(seed_script(fixture, layout), env)

    for name, commit in commits.items():
        source = f"{layout.sources}/{name}"
        assert run(f"git -C {source} rev-parse HEAD", env) == commit
        assert run(f"git -C {source} remote get-url origin", env) == f"{layout.remotes}/{name}.git"
        assert run(f"git -C {layout.remotes}/{name}.git remote", env) == ""


def test_the_dockerfile_removes_the_setup_inputs():
    text = dockerfile("/work", tools=("tool",), env={"A": "b"})
    assert f"RUN bash {CONTEXT_DIR}/setup.sh && rm -rf {CONTEXT_DIR}" in text
    assert "COPY --chmod=755 tool /usr/local/bin/tool" in text
    assert text.endswith('ENV A="b"\nWORKDIR /work\n')


def test_requirements_are_installed_from_wheels_without_dependencies():
    assert "requirements" not in dockerfile("/work")
    text = dockerfile("/work", requirements=True)
    assert "--no-deps --only-binary=:all: -r /tmp/requirements.txt" in text
    assert text.index("claude --version") < text.index("pip install") < text.index("setup.sh")


def test_the_agent_download_is_retried_and_then_checked():
    text = dockerfile("/work")
    assert "for attempt in 1 2 3 4 5" in text
    assert "| bash" not in text, "a pipe would hide a failed fetch of the installer"
    assert "&& /root/.local/bin/claude --version" in text
