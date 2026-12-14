# Assembles the prototype page: the real <head> and first <style> (with the mark's tokens and CSS added), the empty containers,
# the kit, one <script data-mock> per block, the shell, then live.js. Usage: python3 -I assemble.py <real index.html> <proto dir>
import re, sys
src = open(sys.argv[1]).read(); P = sys.argv[2]
head = src[: src.index("</style>")]
head = head.replace("  color-scheme:light;\n}", "  --mock:#0f5f7a; --mock-bg:#e1f3f8;\n  color-scheme:light;\n}", 1)
head = head.replace("  color-scheme:dark;\n}", "  --mock:#7fd4ec; --mock-bg:#123a45;\n  color-scheme:dark;\n}", 1)
css = ".mock-mark{outline:2px dashed var(--mock);outline-offset:2px;border-radius:6px}\n.mock-label,.not-live .mock-label{display:inline-block;color:var(--mock);background:var(--mock-bg);border-radius:999px;padding:1px 9px;font-size:12px;font-weight:700}\n.not-live{border:2px dashed var(--mock);border-radius:6px;padding:12px}\naside.mock-mark{outline-offset:-4px}\n"
kit = open(P + "/kit.js").read(); shell = open(P + "/shell.js").read()
blocks = re.split(r"^//// (\S+)\n", open(P + "/blocks.js").read(), flags=re.M)[1:]
out = head + css + "</style>\n</head>\n<body>\n" + """<div class="app">
  <nav class="rail" aria-label="App sections" id="rail"></nav>
  <header class="top" id="top"></header>
  <div class="view" id="view"></div>
</div>
<div class="toasts" id="toasts" role="status" aria-live="polite"></div>
<div class="modal-wrap" id="modal" hidden></div>
<div class="mock-tag" id="mocktag">Mockup: made-up data, nothing is saved</div>
<div class="pop" id="pop" role="dialog" aria-modal="false" hidden></div>
<section class="term" id="term" role="dialog" aria-modal="false" aria-label="Simulated terminal" inert hidden></section>
"""
out += '<script id="kit">\n' + kit + "</script>\n"
for i in range(0, len(blocks), 2):
    out += '<script data-mock="' + blocks[i] + '">' + blocks[i + 1].strip() + "</script>\n"
out += '<script id="shell">\n' + shell + "</script>\n<script src=\"live.js\"></script>\n</body>\n</html>\n"
open(P + "/z-nile/app/index.html", "w").write(out)
print("page", len(out), "bytes,", len(blocks) // 2, "blocks")
