#!/usr/bin/env python3
"""Find comments that credit a terraform test run which does not exist.

Read-only. Exit 1 on any finding.

The defect this catches, found four times in infra/modules/cost during WP07:
a comment attributes a safety property to a named run, and the run does not
exist (`no_non_email_subscriber` vs the real `no_non_email_subscriber_control`)
or asserts something else entirely. Such a comment is a false statement about
a safety property, and in a mission where nothing is applied there is no
running system to contradict it.

Per module under infra/modules/<name>/:
  1. real run names   <- `run "<name>" {` in every *.tftest.hcl
  2. HCL vocabulary   <- every `<token> =` / `<token> {` in the module, so
                         attribute and resource-type names are never mistaken
                         for run names
  3. candidate claims <- a quoted/backticked snake_case token on a comment or
                         prose line that also mentions run/control, is not
                         `aws_*`, and is not module HCL vocabulary
  4. finding          <- a candidate that is not a real run name

Lines that state a LIMITATION ("cannot", "no way to", "does not", "stays
green") are not claims and are skipped: they are the honest wording this
mission settled on, not the defect.

Calibration history (kitty-specs WP07 review rounds 1-4; adopted as-is by
WP11 T049 rather than re-derived — do not grep for phrasings again):
  - Round 1-3, three dead ends: chasing the defect by re-wording the
    comment by hand each round (matching "the other N files' wording")
    found a new instance of the same false attribution every time,
    because each manual re-read keyed on the previous round's exact
    phrasing and missed the next one.
  - Round 4, one proxy-measurement error: an early version of this
    script tested only "credits a run that does not exist"
    (UNKNOWN_RUN below). That rule alone is necessary but not
    sufficient — a comment that credits a run which DOES exist, with an
    absence guarantee no run can hold (`terraform test` cannot assert a
    resource type is nowhere), passed UNKNOWN_RUN cleanly while still
    being false. ABSENCE_CREDIT closes that gap. Re-measured with both
    rules across every module with tests: exactly one finding, which
    was the real defect; nothing else fired.
"""
import pathlib, re, sys

ROOT = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else "infra/modules")
RUN_DEF  = re.compile(r'^\s*run\s+"([A-Za-z0-9_]+)"\s*\{')
HCL_VOCAB = re.compile(r'^\s*([a-z][a-z0-9_]*)\s*(?:=|\{)')
TYPE_DEF = re.compile(r'(?:resource|data|module|variable|output)\s+"([A-Za-z0-9_]+)"')
QUOTED   = re.compile(r'["`]([a-z][a-z0-9_]{4,})["`]')
# The verb list is the one place this check keys on phrasing, so it is the one
# place a synonym defeats it. Found 2026-12-02 while proving the suite wiring:
# `the run \`x\` guarantees ...` credited a run that does not exist and passed
# clean, because the sentence was discarded before either rule ran -- the same
# dead end the calibration history above records for hand-matched wordings.
# Widened to `guarantee`/`ensure` only. The wider set (assure, assert, confirm,
# demonstrate) was measured and REJECTED: it fired on 4 honest comments in
# api/ingest, so it would have made this stage cost more than it catches. The
# residual hole is narrower, not closed -- a false credit phrased with one of
# those four verbs still passes, and closing it needs sentence structure rather
# than a verb list. Recorded as a follow-up, not left implied.
CLAIM    = re.compile(r'\b(guard(?:s|ed|ing)?|prove(?:s|n)?|cover(?:s|ed)?|'
                      r'enforce(?:s|d)?|protect(?:s|ed)?|catch(?:es)?|'
                      r'guarantee(?:s|d)?|ensure(?:s|d)?|'
                      r'verified\s+by)\b', re.I)
RUNCTX   = re.compile(r'\b(run|control)\b', re.I)
ABSENCE  = re.compile(r'\b(no\s+other|of\s+any\s+kind|absence|exists?\s+nowhere|'
                      r'nowhere|not\s+declared|never\s+declared|no\s+lambda|'
                      r'no\s+sqs|no\s+https?\s+endpoint|no\s+budget_action|'
                      r'no\s+function\s+url|no\s+vpc)\b', re.I)
DISCLAIM = re.compile(r"""\b(not\s+provable|cannot|can't|no\s+way|does\s+not|"""
                      r"""only\s+(?:proves?|exercises?|detects?)|assertion\s+syntax|"""
                      r"""syntax|grep|code\s+review|stays?\s+green)\b""", re.I)
NEGATED  = re.compile(r"\b(cannot|can't|no way|does not|doesn't|never|"
                      r"not\s+covered|stays?\s+green|unable|impossible|"
                      r"would\s+not|only\s+proves?|syntax)\b", re.I)

findings, scanned = [], 0
for mod in sorted(p for p in ROOT.iterdir() if p.is_dir()):
    runs, vocab = set(), set()
    files = (list(mod.rglob("*.tf")) + list(mod.rglob("*.tftest.hcl"))
             + list(mod.rglob("*.md")))
    for f in files:
        for line in f.read_text().splitlines():
            m = RUN_DEF.match(line)
            if m: runs.add(m.group(1))
            v = HCL_VOCAB.match(line)
            if v: vocab.add(v.group(1))
            vocab.update(TYPE_DEF.findall(line))
    if not runs:
        continue
    scanned += 1
    for f in sorted(files):
        # Group CONSECUTIVE comment lines (and markdown paragraphs) into one
        # block before matching. A claim and the run it credits routinely sit
        # on different lines of the same comment -- line-based matching misses
        # exactly the multi-line case that survived three review rounds.
        blocks, cur, start = [], [], None
        for n, line in enumerate(f.read_text().splitlines(), 1):
            is_part = line.lstrip().startswith("#") or (
                f.suffix == ".md" and line.strip())
            if is_part:
                if start is None: start = n
                cur.append(line.lstrip("# ").rstrip())
            else:
                if cur: blocks.append((start, " ".join(cur)))
                cur, start = [], None
        if cur: blocks.append((start, " ".join(cur)))

        # Evaluate per SENTENCE inside each block. Blocks keep a claim and the
        # run it credits together across line breaks; sentences stop one
        # limitation word elsewhere in a long comment from suppressing a false
        # claim further down it. Both failure modes were observed while
        # calibrating this check against the known cost-module defect.
        for n, text in blocks:
            for sent in re.split(r'(?<=[.!?])\s+', text):
                if not (CLAIM.search(sent) and RUNCTX.search(sent)):
                    continue
                if NEGATED.search(sent):      # a stated limitation, not a claim
                    continue
                cands = {t for t in QUOTED.findall(sent)
                         if not t.startswith("aws_") and t not in vocab}
                bad = sorted(t for t in cands if t not in runs)
                if bad:
                    findings.append(("UNKNOWN_RUN", mod.name, f, n, bad,
                                     sent.strip()[:200]))
                    continue
                # Rule 2: an absence credited to a run that does exist. No run
                # can hold an absence -- terraform test cannot assert a
                # resource type is nowhere -- so any such credit is false
                # unless the sentence disclaims it.
                if ABSENCE.search(sent) and not DISCLAIM.search(sent):
                    named = sorted(t for t in QUOTED.findall(sent) if t in runs)
                    bare = sorted(r for r in runs if r in sent)
                    if named or bare:
                        findings.append(("ABSENCE_CREDIT", mod.name, f, n,
                                         named or bare, sent.strip()[:200]))

print(f"modules with tests scanned: {scanned}")
kinds = {}
for k,*_ in findings: kinds[k] = kinds.get(k, 0) + 1
print(f"false test attributions: {len(findings)}  {kinds}")
for kind, mod, f, n, toks, text in findings:
    print(f"\n  [{kind}] [{mod}] {f}:{n}\n      names: {toks}\n      {text}")
if not findings:
    print("\nclean - no comment credits a run that does not exist, and none\n        credits a run with an absence guarantee no run can hold.")
sys.exit(1 if findings else 0)
