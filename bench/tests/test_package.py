from importlib.metadata import version


def test_harbor_is_the_pinned_version():
    assert version("harbor") == "0.28.0"
