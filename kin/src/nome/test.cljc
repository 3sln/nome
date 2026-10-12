(ns nome.test
  "nome's UNIT vocabulary: a law, written once, run as a native test on every
  target that has a framework here.

  WHY THIS EXISTS AND WHAT IT IS NOT FOR. `docs/testing-architecture.md` §4.3
  divides the 139 gates three ways. The corpus-shaped ones belong to the row
  driver (Stage 2, done): an input, an expectation, and a file that somebody
  else wrote. The ORACLE-heavy ones stay hand-written Go until kin has a
  bignum, which is a bigger project than this one. What is left is 29 gates
  that construct their inputs IN CODE -- `bb lu`, `bb geom`, `bb adjoin`,
  `bb wm`, `bb strut` and the rest -- and every one of them is a kin function
  fed literal integers and checked against literal integers, with a NAME per
  assertion. Those are laws, they need no oracle, and written in Go they run
  in one language. Written here they run in three.

  WHAT A DRIVER CANNOT DO, and the reason this is not simply a seventh corpus
  kind: a failing law names a FUNCTION and a sentence, not an integer offset
  in a forty-thousand-integer stream. The corpus shape buys breadth; this buys
  the diagnosis.

  THREE TARGETS AND NOT FOUR, stated in `:targets` rather than worked around.
  Go has `go test`, Rust has `cargo test`, C# has xunit -- all three verified
  on this machine. Java has JUnit and this machine has no JDK at all
  (`/usr/bin/javac` is macOS's stub), so a source requiring this vocabulary
  generates for three targets and kin says so rather than emitting a fourth
  arm nothing can compile. Adding Java is one keyword here and one `case` arm
  per form below, the day a toolchain exists.

  THE TEST NAME IS THE kin NAME. `(deftest test-a-pixel-is-64-units ...)`
  becomes `TestAPixelIs64Units` in Go and C# and `test_a_pixel_is_64_units` in
  Rust, through each target's own `:fn-name` -- so Go's `TestXxx` convention
  is satisfied by the source spelling `test-` and nothing here knows about it.

  WHERE THE FILE LANDS IS THE GATE'S BUSINESS, not kin's. A test namespace
  emits an ORDINARY module -- `gen/go/lutest/lutest.go`, `gen/rust/nome/
  lutest.rs`, `gen/csharp/Nome/Lutest.cs` -- and `kin/scripts/unit` copies it
  where each framework insists it lives (Go wants `_test.go`). Emitting
  `lutest/lutest_test.go` directly would leave a Go package with no non-test
  file in it, which `go build ./...` refuses and which every script that does
  `cp gen/go/$m/$m.go` would trip over."
  (:require [kin]
            [kin.lang :as kl]
            [nome.lang :as nl]))

;; ---------------------------------------------------------------- deftest
;;
;; A SHAPE FORM, modelled on `kin.lang`'s `defn` and much smaller: no
;; parameters, no return, no receiver, no `^:throws`. Three slots all the
;; same -- declare the name so a later form in the file can reach it,
;; generate the frame, generate the body.

(defn- frame
  "The lines each framework wants around a test body, OPENING LINES AND A
  CLOSE. A vector rather than one string with newlines in it, because every
  line is emitted against `indent-of` and a `\n` inside one would put the
  attribute and the signature at two different depths -- which is what the
  first draft did, and C#'s `[Xunit.Fact]` sat four spaces in front of a
  method at column zero."
  [target n]
  (case target
    :go [[(str "func " n "(t *testing.T) {")] "}"]
    :rust [["#[test]" (str "fn " n "() {")] "}"]
    ;; XUNIT FINDS A `[Fact]` ON A STATIC METHOD of a static class, which is
    ;; what kin emits a module as. `Xunit.Fact` fully qualified for the reason
    ;; `Sink` gives about `StringBuilder`: a generated file has no `using`
    ;; list of its own to add to.
    :csharp [["[Xunit.Fact]" (str "public static void " n "() {")] "}"]
    (throw (ex-info (str "nome.test: no test frame for " target)
                    {:target target}))))

(def ^:private deftest
  {:declare
   (fn [ctx form]
     (kin/define-form! ctx {:scope :public} (second form) {}))
   :generate
   (fn [ctx form]
     (let [[_ nm0 & body] form
           target (:target ctx)
           ;; A TEST IS ALWAYS EXPORTED, which is not a choice: Go finds a
           ;; test by the name beginning `Test` and an unexported one is
           ;; simply not run, and xunit needs a `public` method. `^:pub`
           ;; reaches the target's `:fn-name` through the symbol's metadata
           ;; (Go spells visibility IN the name), so saying it here says it
           ;; in the one place all three read.
           nm (vary-meta nm0 assoc :pub true)
           n (kl/target-name ctx nm)
           [open close] (frame target n)]
       ;; EVERY TEST NEEDS BOTH, so the frame asks rather than each assertion.
       ;; Go is the only target that imports anything: `testing` for the
       ;; parameter's type and `nome/port` for the assertions, which a test
       ;; with no `Cells` in it would otherwise never register.
       (when (= :go target)
         (kl/need! ctx "testing")
         (kl/need! ctx "nome/port"))
       (doseq [line open]
         (kin/emit! ctx (kin/indent-of ctx) line "\n"))
       (kin/scoped
        ctx {:key :fn :value nm :indent 1}
        (fn [inner] (doseq [f body] (kin/statement! inner f))))
       (kin/emit! ctx (kin/indent-of ctx) close "\n")))})

;; ------------------------------------------------------------ the asserts
;;
;; THROUGH THE PORT, not through each framework's own macro. `assert_eq!` in
;; Rust, `t.Errorf` in Go and `Assert.Equal` in C# take their arguments in
;; three orders and report in three shapes, and a law that read differently
;; per target would be a law written three times. One host function per
;; target, thirty lines each, and the source says the same thing everywhere.
;;
;; GO'S TEMPLATE NAMES `t`, which is the parameter `deftest` emits. That
;; coupling is Go's alone -- `testing.T` carries the failure, so there is
;; nowhere else for it to come from -- and it is why an assertion outside a
;; `deftest` will not compile there rather than failing at run time.

(def vocabulary
  {:namespace 'nome.test
   :targets #{:rust :go :csharp}
   :tags {}
   :names {}
   :forms
   {'deftest deftest
    'assert-eq (kl/call {:go "port.AssertEq(t, {0}, {1}, {2})"
                         :rust "crate::port::assert_eq({0}, {1}, {2})"
                         :csharp "nome.Port.AssertEq({0}, {1}, {2})"}
                        {:tag nl/I32})
    'assert-true (kl/call {:go "port.AssertTrue(t, {0}, {1})"
                           :rust "crate::port::assert_true({0}, {1})"
                           :csharp "nome.Port.AssertTrue({0}, {1})"}
                          {:tag nl/I32})
    ;; A LAW OVER A SWEEP NAMES WHICH ROW FAILED, and the three numbers are
    ;; INDICES rather than values. That is not a preference: `strut`'s sweep
    ;; contains -1 as a margin, so -1 as a VALUE could not also mean `this
    ;; slot is unused` -- and an index cannot be negative, so the sentinel is
    ;; free. A law with one loop passes `i -1 -1`; one with three passes all
    ;; three; and the reader looks the value up in the law's own table, which
    ;; is a line away in the same file.
    ;;
    ;; THREE AND NOT MORE, because three is the deepest nest in any of the
    ;; gates this is for -- `strut` over (a, b, c), `geom` over (mode, dir,
    ;; box), `logical` over (family, row, mode). A fourth would be a table
    ;; that wants a corpus rather than a law.
    'assert-eq-at (kl/call {:go "port.AssertEqAt(t, {0}, {1}, {2}, {3}, {4}, {5})"
                            :rust "crate::port::assert_eq_at({0}, {1}, {2}, {3}, {4}, {5})"
                            :csharp "nome.Port.AssertEqAt({0}, {1}, {2}, {3}, {4}, {5})"}
                           {:tag nl/I32})
    ;; AND THE `Bool` HALF OF IT, for the same reason `assert-that` exists
    ;; beside `assert-eq`. A law inside a loop that asserts a COMPARISON --
    ;; `sr-positive` is never below zero, at every reachable state -- has no
    ;; way to make a 0 or a 1 out of it: `kin.lang`'s `if` is a STATEMENT, so
    ;; `(if (>= x 0) 1 0)` is not an expression anywhere, and Go says so with
    ;; `expected operand, found 'if'`. The form takes the `Bool` instead.
    'assert-that-at (kl/call {:go "port.AssertThatAt(t, {0}, {1}, {2}, {3}, {4})"
                              :rust "crate::port::assert_that_at({0}, {1}, {2}, {3}, {4})"
                              :csharp "nome.Port.AssertThatAt({0}, {1}, {2}, {3}, {4})"}
                             {:tag nl/I32})
    ;; A SECOND SHAPE, AND IT IS A DIFFERENT TYPE AND NOT A CONVENIENCE.
    ;; `assert-true` asks about a kin PREDICATE, every one of which answers 0
    ;; or 1 -- `bc-removed-by-x9`, `is-length`, `gr-break-between`. `(< a b)`
    ;; is a `Bool`, which is what `kin.lang`'s comparisons produce, and passing
    ;; one where an `I32` is expected compiles in none of the three. So the
    ;; vocabulary has both rather than a cast at the boundary, because a cast
    ;; at the boundary is a thing every law would have to write.
    'assert-that (kl/call {:go "port.AssertThat(t, {0}, {1})"
                           :rust "crate::port::assert_that({0}, {1})"
                           :csharp "nome.Port.AssertThat({0}, {1})"}
                          {:tag nl/I32})
    ;; A STRING LITERAL AS A `Cells` OF CODE POINTS, which is what a law
    ;; feeding text to a kin function needs: `wm-mode-of` takes an arena and
    ;; a span, and the engine's callers hand it the computed value's text.
    ;; A test has a sentence.
    ;;
    ;; CODE POINTS AND NOT UTF-8 BYTES, because that is what every arena in
    ;; this engine holds -- `word-is`, `gr-break-between` and the rest compare
    ;; cells against code points -- and the two agree only for ASCII, which is
    ;; exactly the case a law would not notice getting wrong.
    ;;
    ;; RUST TAKES `&mut` OF A TEMPORARY, which is the one place the three
    ;; spellings differ in more than punctuation: the `Cells` tag is
    ;; `&mut crate::port::Cells` and this produces an owned one, so the borrow
    ;; is written into the template. A temporary borrowed as an argument lives
    ;; to the end of the statement, which is exactly as long as the call --
    ;; and is why this may be nested in a call and not bound to a `let`.
    'text-cells (kl/call {:go "port.TextCells({0})"
                          :rust "(&mut crate::port::text_cells({0}))"
                          :csharp "nome.Port.TextCells({0})"}
                         {:tag nl/Cells})
    ;; AND THE SAME STRING AS BYTES, which is the other thing a law may need
    ;; and is not interchangeable with the one above. An arena of code points
    ;; is what the TEXT layer compares against; a `Blob` is what anything
    ;; reading a STYLESHEET takes, because a sheet arrives as bytes and its
    ;; tokens are offsets into them. `parse-selector` is the caller this was
    ;; added for: 22 of `specificity`'s rows were laws written inline in a Go
    ;; harness because kin had no way to make a `Blob` from a literal, and
    ;; this is that way.
    ;;
    ;; RUST SLICES A TEMPORARY where `text-cells` borrows one, because the
    ;; `Blob` tag is `&[u8]` and this produces an owned `Vec`. The lifetime
    ;; argument is `text-cells`' exactly: a temporary borrowed as an argument
    ;; lives to the end of the statement, so this may be NESTED in a call and
    ;; not bound to a `let`.
    'text-blob (kl/call {:go "port.TextBlob({0})"
                         :rust "(&crate::port::text_blob({0})[..])"
                         :csharp "nome.Port.TextBlob({0})"}
                        {:tag nl/Blob})
    ;; A BREACH IS AN ANSWER AND A LAW HAS TO BE ABLE TO ASK FOR ONE. SPEC
    ;; §5.5 requires a limit to be a NAMED ERROR rather than a silent stop, so
    ;; `limit-breach` does not return -- it panics in Go and Rust and throws in
    ;; C#. A gate that cannot say `this call breaches` cannot check the half of
    ;; §5.5 that matters most.
    ;;
    ;; THE THUNK IS THE TEMPLATE'S, BECAUSE kin HAS NO LAMBDA. What the law
    ;; writes is the CALL -- `(assert-throws (se-check-cap h 1) "...")` -- and
    ;; each arm wraps it in whatever that language spells a deferred call with.
    ;; The Go arm discards the result because a bare call expression is not a
    ;; statement there; the C# arm discards it for the same reason.
    ;;
    ;; AND THE NEGATIVE IS NOT THE ABSENCE OF A TEST. A limit that fires when
    ;; it should not is as wrong as one that never fires, and `settle`'s cap
    ;; has three cases that must NOT breach for three different reasons -- one
    ;; round below the cap, a loop that settled, and a loop that is cycling
    ;; and therefore HAS an answer.
    'assert-throws (kl/call {:go "port.AssertThrows(t, {1}, func() { _ = {0} })"
                             :rust "crate::port::assert_throws({1}, || { {0}; })"
                             :csharp "nome.Port.AssertThrows({1}, () => { _ = {0}; })"}
                            {:tag nl/I32})
    'assert-no-throw (kl/call {:go "port.AssertNoThrow(t, {1}, func() { _ = {0} })"
                               :rust "crate::port::assert_no_throw({1}, || { {0}; })"
                               :csharp "nome.Port.AssertNoThrow({1}, () => { _ = {0}; })"}
                              {:tag nl/I32})
    ;; AND THE WAY BACK FROM AN ARENA TO A BLOB, which is D634's blocker and
    ;; the same shape as `text-blob`'s: a module that owns a name blob reads it
    ;; a byte at a time -- `lg-name-byte` -- and its own lookup takes a `Blob`,
    ;; so a law that asks it to FIND a name it just read has no way to spell
    ;; the argument. `text-blob` cannot help: the name is not a literal.
    ;;
    ;; NESTED AND NOT BOUND, for `text-blob`'s reason: Rust borrows a temporary
    ;; that lives to the end of the statement, which is exactly as long as the
    ;; call.
    'cells-blob (kl/call {:go "port.CellsBlob({0})"
                          :rust "(&crate::port::cells_blob({0})[..])"
                          :csharp "nome.Port.CellsBlob({0})"}
                         {:tag nl/Blob})
    ;; A SCRATCH ARENA, AND IT IS TEST-ONLY BY DESIGN RATHER THAN BY OMISSION.
    ;; `nome.port` has sixteen forms and no allocator: every arena the engine
    ;; touches comes FROM the host, which is SPEC §5's line about what kin may
    ;; and may not do. A law about an arena -- `cs-push` then `cs-at`, which is
    ;; most of what a record type can be wrong about -- needs one to push into,
    ;; and it has no host to be given one by. So the capability is here, where
    ;; nothing the engine compiles can reach it.
    ;;
    ;; RUST EXTENDS THE TEMPORARY'S LIFETIME, which is why this can be bound by
    ;; `let` where `text-cells` could only be nested: `let x = &mut T::new()`
    ;; promotes the temporary to the enclosing block, and `let x = &mut f(y)`
    ;; does not. The difference is a constructor call against a function call,
    ;; and it is the reason these two forms read differently at a call site.
    ;; AN EMPTY FACE TABLE (D1055): a law about a fontless document has no
    ;; sfnt to list, and a `Blobs` is otherwise only ever the host's.
    'no-blobs (kl/call {:go "[][]byte{}"
                        :rust "(&[] as &[&[u8]])"
                        :csharp "new byte[0][]"}
                       {:tag nl/Blobs :arity 0})
    'new-cells (kl/call {:go "port.NewCells()"
                         :rust "(&mut crate::port::Cells::new())"
                         :csharp "nome.Port.NewCells()"}
                        {:tag nl/Cells :arity 0})
    ;; AND A SINK, for the same reason and with the same restriction.
    ;; `nome.bundle` WRITES through one -- SPEC §5 says kin may not allocate,
    ;; so everything the engine writes goes somewhere the host supplied -- and
    ;; a law about the bundle format has no host to be given one by, exactly
    ;; as a law about an arena has none to be given a `Cells` by.
    ;;
    ;; RUST PROMOTES THE TEMPORARY the way `new-cells` does, and for the same
    ;; reason: `&mut String::new()` is a constructor call, so this may be
    ;; bound by `let` where `text-blob` may only be nested.
    'new-sink (kl/call {:go "port.NewSink()"
                        :rust "(&mut crate::port::new_sink())"
                        :csharp "nome.Port.NewSink()"}
                       {:tag nl/Sink :arity 0})
    ;; AND THE WAY BACK. A bundle is written as text and READ as an arena, so
    ;; a law that round trips one needs the seam the harness used to own --
    ;; a Go harness split the sink's text and parsed each field,
    ;; once, in Go. THREE HOSTS DOING IT IS THE POINT rather than the cost: a
    ;; law that round trips a bundle now asks all three whether they agree
    ;; about what an integer looks like written down, which is a question
    ;; about the FORMAT and not about the arm count.
    'sink-cells (kl/call {:go "port.SinkCells({0})"
                          :rust "(&mut crate::port::sink_cells({0}))"
                          :csharp "nome.Port.SinkCells({0})"}
                         {:tag nl/Cells})}
   ;; A STRING LITERAL IS A `Str`, which is what lets a law carry its own
   ;; name. `kin/literal` already renders one -- `pr-str`, whose escapes are
   ;; `\" \\ \n \r \t` and which all three targets spell the same way -- and
   ;; what was missing was only the TAG, so nothing could infer the type of an
   ;; argument that was a sentence. Two lines, and §4.3 costed them at twenty.
   :literal-tag (fn [v] (when (string? v) nl/Str))})
