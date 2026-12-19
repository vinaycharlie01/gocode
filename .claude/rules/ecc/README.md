# ECC rules

`common/` and `golang/` are copied unchanged from ECC (`affaan-m/ECC` 2.2.3, commit 794513ac4b18, MIT, see LICENSE here), whole directories as ECC's README asks, because Claude Code plugins cannot ship rules. To update: copy both directories again from a newer ECC and change the commit above.

Where these rules and AGENTS.md disagree, AGENTS.md wins (for example: the target is 1:1 with upstream tests, not a coverage percentage).
