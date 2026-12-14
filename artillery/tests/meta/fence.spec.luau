--!strict
-- artillery's specs run from artillery/, jailed to artillery/.cache (c0184): the repository-fence spec, run here too, proves in artillery's own
-- gate that this run is guarded and can write nothing outside its .cache.
return require("../../../z-nile/tests/tooling/repo-fence.spec")
