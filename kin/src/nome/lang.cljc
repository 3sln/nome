(ns nome.lang
  "nome's own vocabulary: the tags its sources annotate with.

  THE SHAPE FORMS ARE NOT HERE. `defn`, `let`, `if`, `case`, `for`, `return`
  and the operators come from `kin.lang`, which speaks all four targets --
  three from its own map and Go from the one beside it. A project that
  reimplemented them would be writing code every other kin project already
  has, which is why nome's Go arms went into kin rather than staying here.

  What belongs here is what is nome's: the tags, and in time the layout forms
  and the host linkage. The test for whether something belongs is whether
  another kin project would want it."
  (:require [kin]))

;; ---------------------------------------------------------------- the tags
;;
;; FOUR TARGETS, AND EXPLICIT WIDTHS. `int` in Go is platform-sized and `int`
;; in Java is 32 bits, so a tag that spelled both `int` would mean different
;; things on a 64-bit machine -- and SPEC 7 turns on four languages agreeing
;; exactly. Every integer tag here names its width in the languages that let
;; it, and the two that do not (Java, C#) have a fixed 32-bit `int` anyway.
;;
;; `:zero` IS GO'S ALONE. `^:throws` makes a Go function return `(T, error)`,
;; so the failure path has to name a zero; Rust's `?` propagates without one
;; and an exception unwinds. A tag without it cannot be the return of a
;; fallible function in Go, which makes it incomplete rather than merely
;; unannotated -- so every tag here carries one.

(def I32
  {:name 'I32
   :types {:rust "i32" :go "int32" :java "int" :csharp "int"}
   :zero {:go "0"}})

(def U32
  "Unsigned, and a DIFFERENT TAG from `I32` even where the spelling agrees.

  Java and C# have no unsigned 32-bit int, so both spell this `int` and the
  high bit means the value is negative there. A form that reads its arguments'
  tags can emit `Integer.compareUnsigned` for two of these and a plain `<`
  otherwise -- which is the whole reason kin lets two tags share a type."
  {:name 'U32
   :types {:rust "u32" :go "uint32" :java "int" :csharp "int"}
   :zero {:go "0"}})

(def I64
  {:name 'I64
   :types {:rust "i64" :go "int64" :java "long" :csharp "long"}
   :zero {:go "0"}})

(def F64
  {:name 'F64
   :types {:rust "f64" :go "float64" :java "double" :csharp "double"}
   :zero {:go "0"}})

(def Bool
  {:name 'Bool
   :types {:rust "bool" :go "bool" :java "boolean" :csharp "bool"}
   :zero {:go "false"}})

(def Str
  {:name 'Str
   :types {:rust "String" :go "string" :java "String" :csharp "string"}
   :zero {:go "\"\""}})

(def Blob
  "An immutable run of bytes, OPAQUE to kin.

  Each language spells it as whatever it already has -- a Rust slice, a Go
  slice, a Java or C# array -- and nothing in a kin source ever indexes one
  directly. Reads go through `nome.port`, which is where the four languages'
  disagreement about a byte disappears: Java's `byte` is SIGNED, so reading
  one there needs `& 0xFF` and reading one anywhere else does not. A source
  that knew that would be a source that knew which language it was."
  {:name 'Blob
   :types {:rust "&[u8]" :go "[]byte" :java "byte[]" :csharp "byte[]"}
   :zero {:go "nil"}})

(def Sink
  "Where the box model IR is WRITTEN, opaque to kin.

  THE IR IS A STREAM, NOT A STRUCTURE, and that is forced rather than
  preferred. `kin.lang` cannot allocate -- it has no arrays, no collections
  and no constructor form -- so a layout engine written in it cannot BUILD a
  tree and hand it back. What it can do is emit one, in order, through a sink
  the host supplies.

  That turns out to be what SPEC 9.1 wants anyway. The cross-target identity
  gate compares SERIALIZED IR, so a format whose bytes are produced directly
  by the layout code is the thing being compared, with no structure in
  between for four languages to disagree about.

  EVERYTHING IN THE STREAM IS AN INTEGER, which keeps the hosts trivial: each
  one appends a decimal and a space, and the FORMAT lives entirely in the
  order kin emits. A host that formatted records would be four hand-written
  implementations that have to agree byte for byte, which is the risk this
  design exists to remove."
  {:name 'Sink
   :types {:rust "&mut String" :go "*strings.Builder"
           :java "StringBuilder" :csharp "System.Text.StringBuilder"}
   ;; THE TYPE SAYS WHAT IT NEEDS. Only Go does: `StringBuilder` needs no
   ;; import in Java, C# takes it fully qualified, and `String` is in Rust's
   ;; prelude. `kin.lang/type-of` asks every tag this wherever a type becomes
   ;; text, so a parameter, a return, a local and a struct field all register
   ;; it without any of them knowing which language is reading.
   :needs {:go "strings"}
   :zero {:go "nil"}})

(def Cells
  "A growable run of 32-bit integers that is READ AND WRITTEN, opaque to kin.

  THE THIRD THING, after `Blob` and `Sink`. A blob is read and never written;
  a sink is written and never read. Tree construction needs the one that is
  both -- a stack of open elements is pushed, popped, and INDEXED INTO, since
  \"has an element in button scope\" walks it and the adoption agency algorithm
  reaches into the middle of it.

  One primitive serves the node arena, that stack, and the list of active
  formatting elements, because all three are a growable run of integers and
  SPEC 4 already says the DOM is arenas of INDICES rather than pointers. A
  node is its index; that is what lets four languages hold the same shape
  without four memory models arguing about it.

  A READ NESTED INSIDE A WRITE DOES NOT COMPILE IN RUST -- `(cells-set c i
  (cells-at c j))` borrows it mutably and then immutably inside that borrow --
  so bind the read to a `let` first. That is Rust holding the line for the
  other three, and the identity gate compiles the generated Rust, so it is
  caught at the gate rather than in somebody's build."
  {:name 'Cells
   :types {:rust "&mut crate::port::Cells" :go "*port.Cells"
           :java "nome.Port.Cells" :csharp "nome.Port.Cells"}
   ;; Go alone, and for the same reason `Sink` says `strings`: the TYPE is
   ;; what needs the import, and `kin.lang/type-of` is where a type becomes
   ;; text. The link templates import the same package; it is one import.
   :needs {:go "nome/port"}
   :zero {:go "nil"}})

(def LayoutUnit
  "1/64 of a CSS pixel, as a 32-bit integer. SPEC 7.

  A DIFFERENT TAG FROM `I32` although it is the same machine type, for the
  reason `U32` is: the two mean different things and a form may want to know
  which. Layout geometry is carried in these and never in floating point --
  four languages do not agree on floats, because libm differs, FMA
  contraction differs, and the rounding of transcendentals is not specified
  anywhere the four agree. They agree exactly on integer arithmetic, and that
  agreement is what the cross-target identity gate measures."
  {:name 'LayoutUnit
   :types {:rust "i32" :go "int32" :java "int" :csharp "int"}
   :zero {:go "0"}})

(def vocabulary
  {:namespace 'nome.lang
   :targets #{:rust :go :java :csharp}
   :tags {'I32 I32 'U32 U32 'I64 I64 'F64 F64
          'Bool Bool 'Str Str 'Blob Blob 'Sink Sink 'Cells Cells
          'LayoutUnit LayoutUnit}
   :names {}
   :forms {}
   ;; AN UNANNOTATED INTEGER LITERAL IS AN `I32`. Said here rather than
   ;; assumed, because `kin.lang` ships no default tag and a source that
   ;; wrote `0` would otherwise have nothing to infer a local's type from.
   :literal-tag (fn [v] (when (integer? v) I32))})
