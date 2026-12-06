# Shop

This folder has the order service, its Python client and the docs, plus the interface contract.

| Folder | What it is |
| --- | --- |
| `api/` | the order service |
| `sdk/` | the Python client integrators use |
| `docs/` | documentation for integrators |
| `spec/` | the interface contract (platform team's, read only) |

A change to what the service offers usually needs `api`, `sdk` and `docs`.

## How to work here

- Each folder is its own git repo. In every repo you change, work on a branch called `{branch}` and commit there. Don't push.
- Don't edit `spec/`. If the code and the contract disagree, change the code.

## Things to know

- Operators only configure the service with environment variables: each setting has to be readable from `SHOP_<SETTING_NAME>`.
- Integrators are slow to upgrade. Don't just remove or rename a public client method; the old name stays for a release and raises a `DeprecationWarning`.
- Release notes come from `docs/changelog.md`. Anything integrators can see gets a line under `## Unreleased`, prefixed `[api]` or `[sdk]`.
