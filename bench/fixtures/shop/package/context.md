Operators configure the service only through environment variables. Every setting must be readable from a variable named SHOP_ followed by the setting's name in capitals.

Integrators upgrade slowly. Never remove or rename a public client method outright: keep the old name working for one release and have it emit a DeprecationWarning.

The interface contract belongs to the platform team. Where code and contract disagree, the code is what changes.
