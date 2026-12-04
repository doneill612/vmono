import pytest

from vmonobench.trajectory import Effort, effort, is_edit, orientation


def call(name, **arguments):
    return {"function_name": name, "arguments": arguments}


def step(*calls, tokens=100):
    metrics = {"prompt_tokens": tokens, "completion_tokens": tokens // 10, "cost_usd": tokens / 1000}
    return {"source": "agent", "tool_calls": list(calls), "metrics": metrics}


@pytest.mark.parametrize(
    "command",
    [
        "sed -i 's/a/b/' api.py",
        "sed -E -i.bak s/a/b/ api.py",
        "cat > api.py <<'EOF'\nx\nEOF",
        "echo x >> docs/changelog.md",
        "printf x | tee notes.md",
        "git apply fix.patch",
        "python3 -c \"open('a', 'w').write('x')\"",
        "python3 -c \"Path('a').write_text('x')\"",
    ],
)
def test_shell_commands_that_edit(command):
    assert is_edit(call("Bash", command=command))


@pytest.mark.parametrize(
    "command",
    [
        "ls -la",
        "cat api.py 2>/dev/null",
        "python3 -m unittest 2>&1 | tail",
        "grep -n 'a -> b' x.py",
        "python3 -c 'print(1 >= 0)'",
        "git log > /tmp/log.txt",
        "sed -n 1,5p api.py",
        "echo x >/dev/null",
    ],
)
def test_shell_commands_that_only_look(command):
    assert not is_edit(call("Bash", command=command))


def test_edit_tools_count_except_for_scratch_files():
    assert is_edit(call("Edit", file_path="/work/api/a.py"))
    assert not is_edit(call("Write", file_path="/tmp/scratch"))
    assert not is_edit(call("Read", file_path="/work/api/a.py"))


def test_orientation_stops_at_the_first_edit():
    trajectory = {
        "steps": [
            {"source": "user"},
            step(call("Bash", command="ls"), call("Read", file_path="a"), tokens=100),
            step(call("Read", file_path="b"), call("Edit", file_path="/work/a"), tokens=200),
            step(tokens=300),
        ]
    }
    assert orientation(trajectory) == Effort(1, 3, 100, 10, 0.1)
    total = effort(trajectory)
    assert (total.steps, total.tool_calls, total.input_tokens, total.output_tokens) == (3, 4, 600, 60)
    assert total.cost_usd == pytest.approx(0.6)


def test_an_agent_that_never_edits_has_no_orientation():
    assert orientation({"steps": [step(call("Bash", command="ls"))]}) is None
