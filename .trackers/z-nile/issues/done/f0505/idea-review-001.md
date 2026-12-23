# Idea review 001

## Findings

- F1: Solution bullets 1 and 3 leave the default state and scope of the enable/disable switch unspecified—a reader cannot verify whether configuring a fallback list without an explicit enable flag turns fallthrough on or off, or whether enable/disable is global-only or also overridable per stage/role.
- F2: Solution bullet 2 specifies fallback lists "globally, per stage, or per role, with stage or role settings overriding the global list," which leaves precedence between a stage setting and a role setting undefined; in `.models.toml`, `[roles.*]` is already legacy beside `[activities.*]`, so supporting both per-stage and per-role overrides is broader than the smallest solution unless one scope is chosen or their precedence is defined.

## Verdict

revise
