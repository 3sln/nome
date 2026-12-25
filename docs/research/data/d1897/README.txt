D1897/D1898 (EW5, the window loop over a resident document) measurements and probes.

measurements.txt -- one line a run (run.sh), one at a time, on this machine
(loaded; instructions are the comparable figure):
  l2k-*  the 2,000-page financial ledger (bench/stress/financial.py --pages
         2000, 1,977 pages): loop = EW5 forced (Engine.EwLoopRenderTo /
         ew_loop_render_to, production windows, the byte route set aside),
         whole = eager-window-pages 1,000,000, win = the production route
         (EW2's byte route takes the ledger). Measured on the tree before the
         census was trimmed (the ledger's census is a sliver of its render).
  b96-*  book96 (kin/scripts/benchbook.py 96, 480 pages; the census refuses
         it): win = the production route (prepare, census, refuse, project
         the prepared document), whole = eager-window-pages 1,000,000.
         b96-loop (EW5 forced: declined, no bytes) and b96-win/-win2/-win3
         are before the census was trimmed; -win4/-win5 after (the D1897
         tree).
The "whole" rows before the ew-over fix were EW5 windowed (the setting's
most wrapped I32); every row here is after it.

gpeak.go, rpeak.rs -- the probes (D1876's, plus NOME_PROBE_LOOP=1 for the
loop and the mapped-arena peak); build.sh builds both over a tree
(S=scratch R=tree); run.sh LABEL HOST FORM INPUT appends a line.
pdfsum.py -- SHA-256, bytes and pages of the PDF through a FIFO.
