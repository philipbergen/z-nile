#!/usr/bin/env python3
"""E3: Verify the full c0476 prototype (7 doc edits + 9 narrowed promoted specs + skill-renames)
passes stylua, selene, narrow.py (default + --scope), all 4 new acceptance specs, all 9 narrowed
promoted specs, and key regression specs in a standalone clone outside the checkout."""
import hashlib
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

# Reuse the exact 7 prototype edits from E2
sys.path.insert(0, str(Path(__file__).resolve().parent))
import importlib.util

e2_spec = importlib.util.spec_from_file_location(
    "e2", Path(__file__).resolve().parent / "E2-probe-overrides.py"
)
e2 = importlib.util.module_from_spec(e2_spec)
e2_spec.loader.exec_module(e2)


def run(cmd, cwd, env=None, check=True):
    return subprocess.run(cmd, cwd=cwd, env=env, text=True, capture_output=True, check=check)


def c0172_digest(raw: bytes) -> str:
    text = raw.decode("utf-8").replace("\r\n", "\n")
    text = re.sub(r"(?<![A-Za-z0-9_])[fdcR]\d+(?![A-Za-z0-9_])", "ID", text)
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def main():
    top = Path(run(["git", "rev-parse", "--show-toplevel"], cwd=os.getcwd()).stdout.strip())
    real_git = run(
        ["git", "rev-parse", "--path-format=absolute", "--git-common-dir"], cwd=top
    ).stdout.strip()

    tmp = tempfile.mkdtemp(prefix="c0476-e3-")
    if Path(tmp).resolve().is_relative_to(top.resolve()):
        shutil.rmtree(tmp, ignore_errors=True)
        sys.exit("refusing: mktemp is inside checkout")

    try:
        clone = Path(tmp) / "repo"
        run(["git", "clone", "-q", "--no-hardlinks", str(top), str(clone)], cwd=tmp)
        # Keep local refs/remotes/origin/main pointing at the base commit while removing the real remote URL
        base_sha = run(["git", "rev-parse", "HEAD"], cwd=clone).stdout.strip()
        run(["git", "remote", "remove", "origin"], cwd=clone)
        run(["git", "update-ref", "refs/remotes/origin/main", base_sha], cwd=clone)

        # Copy untracked c0476 acceptance + check.sh into clone
        src_issue = top / ".trackers/z-nile/issues/c0476"
        dst_issue = clone / ".trackers/z-nile/issues/c0476"
        if (dst_issue / "acceptance").exists():
            shutil.rmtree(dst_issue / "acceptance")
        shutil.copytree(src_issue / "acceptance", dst_issue / "acceptance")
        shutil.copy2(src_issue / "check.sh", dst_issue / "check.sh")

        # Load SPECS from narrow.py without executing main (read AST/exec safely or import)
        narrow_src = (dst_issue / "acceptance/narrow.py").read_text("utf-8")
        ns: dict = {}
        # Extract T and SPECS definitions cleanly
        m_specs = re.search(r'(T = b"\\t"\n\nSPECS = \[.*?\n\])', narrow_src, re.S)
        assert m_specs, "could not locate SPECS in narrow.py"
        exec(m_specs.group(1), ns)
        SPECS = ns["SPECS"]

        # 1. Apply the 7 doc edits
        (clone / "AGENTS.md").write_text(e2.AGENTS_NEW)
        (clone / "z-nile/templates/prompt.md").write_text(e2.PROMPT_NEW)

        zd = (clone / "z-nile/skills/z-design/SKILL.md").read_text()
        (clone / "z-nile/skills/z-design/SKILL.md").write_text(
            zd.replace("\n## Guess mode\n", "\n" + e2.Z_DESIGN_ANTI_RAT + "## Guess mode\n", 1)
        )
        ze = (clone / "z-nile/skills/zz-execute/SKILL.md").read_text()
        (clone / "z-nile/skills/zz-execute/SKILL.md").write_text(
            ze.replace(
                "\n## Final report format\n",
                "\n" + e2.ZZ_EXECUTE_ANTI_RAT + "## Final report format\n",
                1,
            )
        )
        zr = (clone / "z-nile/skills/zz-review/SKILL.md").read_text()
        (clone / "z-nile/skills/zz-review/SKILL.md").write_text(
            zr.replace(
                "\n## Final mode (the finished stack)\n",
                "\n" + e2.ZZ_REVIEW_CHECKS + "\n## Final mode (the finished stack)\n",
                1,
            )
        )
        setup = (clone / "SETUP.md").read_text()
        (clone / "SETUP.md").write_text(setup.rstrip("\n") + "\n" + e2.ADOPTION_AND_3D)
        readme = (clone / "z-nile/README.md").read_text()
        (clone / "z-nile/README.md").write_text(readme.rstrip("\n") + "\n" + e2.ADOPTION_AND_3D)

        # 2. Apply the 8 narrowed promoted specs + recompute c0172/narrowed.spec.luau
        edited_luau = []
        for rel, hunks in SPECS:
            p = clone / rel
            data = p.read_bytes()
            for label, old, new, _ in hunks:
                assert data.count(old) == 1, f"{rel} ({label}): expected 1 old hunk, got {data.count(old)}"
                data = data.replace(old, new, 1)
            p.write_bytes(data)
            edited_luau.append(rel)

        narrowed_path = clone / "z-nile/tests/acceptance/c0172/narrowed.spec.luau"
        ntext = narrowed_path.read_text("utf-8")
        m = re.search(r'"z-nile",\s*"c0120",\s*"docs\.spec\.luau",\s*"([0-9a-f]{64})"', ntext)
        assert m, "missing c0120/docs digest in c0172/narrowed.spec.luau"
        d = c0172_digest((clone / "z-nile/tests/acceptance/c0120/docs.spec.luau").read_bytes())
        narrowed_path.write_text(ntext[: m.start(1)] + d + ntext[m.end(1) :], "utf-8")
        edited_luau.append("z-nile/tests/acceptance/c0172/narrowed.spec.luau")

        # 3. Narrow z-nile/tests/tooling/skill-renames.spec.luau
        sr_path = clone / "z-nile/tests/tooling/skill-renames.spec.luau"
        sr = sr_path.read_text("utf-8")
        sr_old = (
            '\t\tt.expect(has(agents, "`z-nile/skills/z-idea/SKILL.md`")).toBe(true)\n'
            '\t\tt.expect(has(agents, "`z-nile/skills/z-code/SKILL.md`")).toBe(true)\n'
        )
        sr_new = (
            '\t\t-- c0476: 17-row skill table removed from AGENTS.md; /z-code and README map stay\n'
            '\t\tt.expect(has(agents, "/z-code <R-id>")).toBe(true)\n'
            '\t\tt.expect(has(agents, "`z-nile/README.md` is the map")).toBe(true)\n'
        )
        assert sr.count(sr_old) == 1
        sr_path.write_text(sr.replace(sr_old, sr_new, 1), "utf-8")
        edited_luau.append("z-nile/tests/tooling/skill-renames.spec.luau")

        acc_luau = [
            ".trackers/z-nile/issues/c0476/acceptance/agents-md.spec.luau",
            ".trackers/z-nile/issues/c0476/acceptance/prompt-template.spec.luau",
            ".trackers/z-nile/issues/c0476/acceptance/skills-guardrails.spec.luau",
            ".trackers/z-nile/issues/c0476/acceptance/docs-adoption-3d.spec.luau",
        ]

        # 4. Check stylua & selene on all edited + acceptance Luau files
        r_sty = run(["stylua", "--check"] + edited_luau + acc_luau, cwd=clone, check=False)
        print("stylua --check:", r_sty.returncode, r_sty.stdout.strip(), r_sty.stderr.strip())
        assert r_sty.returncode == 0, f"stylua failed:\n{r_sty.stdout}\n{r_sty.stderr}"

        r_sel = run(["selene"] + edited_luau + acc_luau, cwd=clone, check=False)
        print("selene:", r_sel.returncode, r_sel.stdout.strip().splitlines()[-1] if r_sel.stdout.strip() else "")
        assert r_sel.returncode == 0, f"selene failed:\n{r_sel.stdout}\n{r_sel.stderr}"

        # 5. Check narrow.py default + --scope
        r_n1 = run(["python3", "-I", str(dst_issue / "acceptance/narrow.py"), str(clone)], cwd=clone, check=False)
        print("narrow.py:", r_n1.returncode)
        assert r_n1.returncode == 0, f"narrow.py failed:\n{r_n1.stdout}\n{r_n1.stderr}"

        r_n2 = run(
            ["python3", "-I", str(dst_issue / "acceptance/narrow.py"), str(clone), "--scope"],
            cwd=clone,
            check=False,
        )
        print("narrow.py --scope:", r_n2.returncode, r_n2.stdout.strip())
        assert r_n2.returncode == 0, f"narrow.py --scope failed:\n{r_n2.stdout}\n{r_n2.stderr}"

        # 6. Run all 4 new acceptance specs + all 9 narrowed specs + key regression specs
        env = os.environ.copy()
        prev = env.get("PICKMAN_FENCE_REAL_GIT", "")
        env["PICKMAN_FENCE_REAL_GIT"] = f"{prev}:{real_git}" if prev else real_git
        env["ZN_SPEC_CACHE"] = "off"

        specs = [
            f"../{p}" for p in acc_luau
        ] + [
            p.removeprefix("z-nile/") for p in edited_luau
        ] + [
            "tests/meta/bound-every-probe.spec.luau",
            "tests/tooling/autonomy-matrix.spec.luau",
            "tests/tooling/headless-autonomy.spec.luau",
            "tests/tooling/models-skills.spec.luau",
            "tests/tooling/rounds-skills.spec.luau",
            "tests/tooling/ruling-wording.spec.luau",
            "tests/tooling/trace-skeleton.spec.luau",
            "tests/acceptance/c0111/prompt-lessons.spec.luau",
            "tests/acceptance/c0115/prompt.spec.luau",
            "tests/acceptance/c0115/absence.spec.luau",
            "tests/acceptance/c0115/readme.spec.luau",
            "tests/acceptance/c0239/docs.spec.luau",
            "tests/acceptance/c0259/readme.spec.luau",
            "tests/acceptance/c0456/graduated.spec.luau",
            "tests/acceptance/c0457/boilerplate.spec.luau",
            "tests/acceptance/c0458/docs.spec.luau",
            "tests/acceptance/c0460/skills-text.spec.luau",
            "tests/acceptance/c0467/slim-skills.spec.luau",
            "tests/acceptance/c0489/host-and-docs.spec.luau",
            "tests/acceptance/f0399/docs.spec.luau",
            "tests/acceptance/f0459/delegation-docs.spec.luau",
            "tests/acceptance/f0464/docs.spec.luau",
        ]
        res = run(["lune", "run", "tests/run", "--", "--jobs", "6"] + specs, cwd=clone / "z-nile", env=env, check=False)
        print(res.stdout)
        if res.stderr.strip():
            print("STDERR:", res.stderr)
        assert res.returncode == 0, f"spec suite failed (exit {res.returncode})"

        # 7. Run skills --check and lessons --check
        r_sk = run(["./zn", "skills", "--check"], cwd=clone, check=False)
        r_ls = run(["./zn", "lessons", "--check"], cwd=clone, check=False)
        print("skills --check:", r_sk.returncode, "lessons --check:", r_ls.returncode)
        assert r_sk.returncode == 0, r_sk.stdout + r_sk.stderr
        assert r_ls.returncode == 0, r_ls.stdout + r_ls.stderr
        print("E3 PASS: full prototype green!")
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    main()
