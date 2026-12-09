# QA round: micro-interactions and edge cases (temporary file, deleted after the round)

Product: Markdown Office (`mdo`) — read ARCHITECTURE.md. Everything is built and
the suite is green (`go test ./...`). Your job is NOT to add features. It is to
find what is still wrong in your area by using the real binary like a picky,
adversarial user, then fix the product and pin each fix with a test.

## Method
1. Explore first, through the rig (`e2e/rig`, `e2e/harness`; see existing tests
   in your area for patterns). Write throwaway exploration tests that perform
   real sequences and dump the screen (`tm.Screen().Dump()`), and look at PNGs
   (`MDO_SNAPSHOTS=1`, `tm.SnapshotPNG`) with your image reader. Drive the real
   `./cmd/mdo` binary. Think in sequences, not single actions: do A then B then
   undo then resize then B again. Vary: keyboard vs mouse for the same action,
   legacy vs kitty keyboard (`MDO_E2E_KEYBOARD=kitty`), dark vs light theme,
   120x36 / 80x24 / 60x16 / 40x10, unicode (CJK, emoji with ZWJ, combining
   marks, RTL text, tabs), empty document, one-line document, no trailing
   newline, CRLF, 50k lines, 5k-column line, read-only file, file deleted
   underneath, rapid repeated input (20 keys with no waits), interrupting one
   interaction with another (open a menu while a dialog/completion/hover/find
   bar is open; resize mid-drag; theme switch mid-edit; paste while a popup is
   open; Esc at every step), focus moving between editor/panels/overlays, and
   state after cancel (does Esc restore EXACTLY the prior cursor, selection,
   scroll, text?).
2. For every micro-interaction ask: is the cursor exactly where a VS Code user
   expects? Is the selection exactly right? Did the view scroll the minimum
   needed? Is there a stale highlight/popup/toast/cursor left behind? Does the
   status bar tell the truth? Is the hint text accurate about the key that
   works in THIS terminal? Does undo restore text AND cursor in one step? Does
   the mouse target match what is drawn (click on the last cell of a button,
   the border, one cell outside)? Does hover/focus feedback appear and clear?
   Is anything truncated mid-glyph or misaligned by wide characters?
3. Each defect: fix the root cause in the product, add a focused e2e regression
   test (real binary) in your area's e2e directory. Unit tests only for logic.
   Never weaken an existing test; if one encodes wrong behaviour, fix it and say so.
4. Keep a running list; report every defect found (fixed or not).

## Wave 2 rules (override anything below where they conflict)
- Three engineers work at once, with DISJOINT ownership listed in your brief.
  Only the shell engineer may edit `internal/ui/**` and `internal/plugin/**`.
  If you need a shell/API change, do not make it: describe it precisely in
  your report (what, why, which test it unblocks) and work around it.
- Final gate is the WHOLE suite: `go test -p 1 -count=1 ./...`. Every red in
  it must be diagnosed in your report with its cause (read the failure dump in
  `e2e/artifacts/<Test>/failure.txt`). "Not mine" is not an answer: say whose
  change caused it and why, and fix it if it is in your packages.
- `e2e/studio/qa_sweep_audit_test.go` has a list `qaSweepOwnedElsewhere` of
  known defects the sweep logs instead of failing. When you fix one, delete
  its entry. The wave must end with that list empty.
- A baseline snapshot of the tree exists; your edits will be diffed against it.

## Rules
- Go source has NO comments, no docs. Run `go run ./tools/stripcomments <dirs you touched>`.
- Several QA engineers work in this tree at the same time, each in a different
  area. Edit only your area's packages. If the root cause is in a package you
  do not own, make the smallest correct fix there as ONE atomic edit that keeps
  `go build ./...` compiling, re-run that package's tests, and list it in your
  report. If the build is briefly broken by someone else, wait and retry.
- No fixed sleeps in tests. Tests parallel-safe. Do not change timing bounds to
  hide slowness.
- Finish: `gofmt -l .` clean for your files, `go vet` your packages, unit tests
  `-race`, your e2e packages `-p 1 -count=3` green, and the shell suite
  `go test -p 1 ./e2e/` once.

## Report (concise)
Numbered list of defects: symptom → root cause → fix → regression test name.
Then: defects found but NOT fixed (why), things that felt off but are judgment
calls for the owner, and the commands you ran with results.
