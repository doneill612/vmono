import pytest

from vmonobench.fixtures import SpecError, load_fixture


def test_loads_repos_and_text(fixture_dir):
    fx = load_fixture(fixture_dir)
    assert fx.name == "shop"
    assert [r.name for r in fx.active] == ["api"]
    assert [r.name for r in fx.references] == ["spec"]
    assert fx.repo("api").path == fixture_dir / "repos" / "api"
    assert fx.notes == ("Timeouts are milliseconds.", "spec is owned elsewhere.")
    assert "{branch}" in fx.handwritten


def test_context_and_notes_are_optional(fixture_dir):
    (fixture_dir / "package" / "context.md").unlink()
    (fixture_dir / "package" / "notes.md").unlink()
    fx = load_fixture(fixture_dir)
    assert (fx.context, fx.notes) == ("", ())


def test_a_git_repo_is_pinned_to_a_full_commit(fixture_dir):
    toml = fixture_dir / "fixture.toml"
    entry = '[[repos]]\nname = "lib"\nmode = "active"\ngit = "https://example.invalid/lib"\n'
    toml.write_text(entry + 'rev = "main"\n')
    with pytest.raises(SpecError, match="40-character"):
        load_fixture(fixture_dir)
    toml.write_text(entry + f'rev = "{"a" * 40}"\n')
    assert load_fixture(fixture_dir).repo("lib").rev == "a" * 40


@pytest.mark.parametrize(
    "old, new, message",
    [
        ('mode = "reference"', 'mode = "readonly"', "mode must be"),
        ('name = "spec"', 'name = "api"', "share a name"),
        ('name = "spec"', 'name = "Spec_1"', "lowercase"),
        ('mode = "active"', 'mode = "reference"', "at least one active"),
        ('path = "repos/spec"', 'path = "repos/none"', "not a directory"),
        ('path = "repos/spec"', "", "either path or git"),
        ('role = "Field definitions."', 'rolle = "x"', "unknown repo keys"),
        ('path = "repos/spec"', 'path = "repos/spec"\nimport_path = "../x"', "import_path must be"),
        ('path = "repos/spec"', 'path = "repos/spec"\nimport_path = "/src"', "import_path must be"),
    ],
)
def test_rejects(fixture_dir, old, new, message):
    toml = fixture_dir / "fixture.toml"
    toml.write_text(toml.read_text().replace(old, new))
    with pytest.raises(SpecError, match=message):
        load_fixture(fixture_dir)


def test_purpose_is_required(fixture_dir):
    (fixture_dir / "package" / "purpose.md").unlink()
    with pytest.raises(SpecError, match="missing"):
        load_fixture(fixture_dir)


def test_import_paths_and_requirements_are_optional(fixture_dir):
    fx = load_fixture(fixture_dir)
    assert (fx.repo("api").import_path, fx.requirements) == (None, ())
    toml = fixture_dir / "fixture.toml"
    toml.write_text(toml.read_text().replace('path = "repos/api"', 'path = "repos/api"\nimport_path = "src/"'))
    (fixture_dir / "requirements.txt").write_text("# tests\npytest==8.4.2  # runner\n\npluggy==1.6.0\n")
    fx = load_fixture(fixture_dir)
    assert fx.repo("api").import_path == "src"
    assert fx.requirements == ("pytest==8.4.2", "pluggy==1.6.0")


@pytest.mark.parametrize(
    "line, message",
    [("pytest>=8", "must pin one version"), ("pytest", "must pin one version"), ("API==1.0", "is a repo")],
)
def test_requirements_pin_exact_versions_of_other_projects(fixture_dir, line, message):
    (fixture_dir / "requirements.txt").write_text(line + "\n")
    with pytest.raises(SpecError, match=message):
        load_fixture(fixture_dir)
