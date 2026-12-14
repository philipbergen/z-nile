--!strict
-- artillery's spec runner (c0184): the repository's one runner, z-nile/tests/run.luau, run from this project's home, so
-- its specs, their fixtures (artillery/.cache) and the paths they name are artillery's. From artillery/:
--   lune run tests/run [-- <spec files relative to artillery/>]
return require("../../z-nile/tests/run")
