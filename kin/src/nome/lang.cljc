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
  (:require [clojure.string :as str]
            [kin]
            [kin.lang :as kl]))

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
           :java "Port.Cells" :csharp "Port.Cells"}
   ;; Go alone, and for the same reason `Sink` says `strings`: the TYPE is
   ;; what needs the import, and `kin.lang/type-of` is where a type becomes
   ;; text. The link templates import the same package; it is one import.
   :needs {:go "nome/port"}
   :zero {:go "nil"}})

(def Blobs
  "A list of immutable byte runs, read and never written -- the FACE TABLE's
  sfnts (SPEC 5.6, D1054), and in time the sheets and the image bytes.

  A ROW OF BLOBS AND NOT A LIST OF ARENAS. Reading one out is a SHARED
  borrow in Rust (`&[&[u8]]`, indexed to a `&[u8]`), so two faces can be read
  in one call and the E0499 that two `&mut` out of one container would hit
  never arises; a list of `Cells` would be exactly that case. Nothing in kin
  builds one: the host hands it in, as it does every arena kin reads."
  {:name 'Blobs
   :types {:rust "&[&[u8]]" :go "[][]byte" :java "byte[][]" :csharp "byte[][]"}
   :zero {:go "nil"}})

(def Bytes
  "An OWNED, GROWABLE run of bytes kin both writes and reads -- HK.0's `Bytes`
  (SPEC 5.6): the computed-value text a substitution builds, the
  declarations' texts the cascade keeps, the computed-text table.

  THE ONE WAY A BLOB IS MADE IN ENGINE CODE. A substitution splices text and
  must tokenize what it made, and `css-tokenize` reads a `Blob`; `bytes-blob`
  is that view -- a slice in Rust and Go, a copy of the live bytes in Java
  and C# (whose `byte[]` cannot be a window). So a view is taken where it is
  read and not kept across a write.

  A READ NESTED INSIDE A WRITE OF THE SAME BUFFER DOES NOT COMPILE IN RUST,
  for `Cells`' reason: bind the read first."
  {:name 'Bytes
   :types {:rust "&mut Vec<u8>" :go "*port.Bytes"
           :java "Port.Bytes" :csharp "Port.Bytes"}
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

;; ------------------------------------------------------------ keyword tables
;;
;; KIN HAS NO STRING LITERAL FOR ENGINE CODE, which is why every CSS keyword
;; `switch` stayed in four hosts (D1033, D1034): a keyword could only be
;; spelled a code point at a time (`nome.leader`'s `kw-cp`) or as a table of
;; integers somebody typed (`nome.colornames`). This is the third way, and it
;; is DATA rather than a form: a `defdata` whose `:emitter` is this function
;; is written as words and laid out as numbers at generate time --
;;
;;     (defdata ^:pub kw-words
;;       :emitter nome.lang/keywords
;;       :data [[ws-collapse "collapse" "preserve" "preserve-breaks"]
;;              [hyphens "none" "manual" "auto"]]
;;       :accessors {^I32 kw-words-at [^I32 rt ^I32 i]})
;;
;; -- and `nome.kwtable`'s `kw-index` reads it. Each table is a vector whose
;; first element is a symbol naming it (for the reader; the layout ignores
;; it) and whose rest are its words, so a word's index is its position.
;;
;; THE LAYOUT, which `nome.kwtable` is the only reader of:
;;
;;     [0]            T, the number of tables
;;     [1]            M, where the id map starts
;;     [2]            D + 1, the ids a table row of the map holds
;;     [3]            where the id list starts
;;     [4 .. T+3]     where table t's header starts
;;     header         n, then a start and a length per word
;;     then           every word's bytes, one number each
;;     the id list    for ids 1 .. D (each distinct word once, in the order
;;                    it first appears), its first (table, index)
;;     the id map     T rows of D + 1: at M + t (D + 1) + id, the index of
;;                    word `id` in table t, or -1; id 0 is no word (D1526)
;;
;; A WORD IS LOWERCASE ASCII and that is checked here, because `kw-index`
;; folds only the TEXT it is asked about: a table word with a capital in it
;; would match nothing, silently, for ever.

(defn keywords
  "The `nome.lang/keywords` data emitter: a vector of word tables, laid out
  as numbers and handed to `kin.lang/flat-array`."
  [ctx {:keys [data] bound :binding :as decl}]
  (let [tables (vec data)
        _ (doseq [tb tables]
            (when-not (and (sequential? tb) (symbol? (first tb))
                           (seq (rest tb)) (every? string? (rest tb)))
              (throw (ex-info (str "nome.lang/keywords: `" bound "` has a table"
                                   " that is not [name \"word\" ...]: "
                                   (pr-str tb))
                              {:binding bound :table tb})))
            (doseq [w (rest tb)]
              (when-not (re-matches #"[a-z0-9-]+" w)
                (throw (ex-info (str "nome.lang/keywords: `" bound "` table `"
                                     (first tb) "` has the word " (pr-str w)
                                     ", which is not lowercase ASCII. kw-index"
                                     " folds the text it is asked about and not"
                                     " the table, so it could never match.")
                                {:binding bound :word w})))))
        words (mapv (comp vec rest) tables)
        t (count words)
        heads (reductions + (+ 4 t) (map #(+ 1 (* 2 (count %))) words))
        bytes-at (last heads)
        starts (reductions + bytes-at (map count (apply concat words)))
        spans (partition-all 2 (interleave starts (map count (apply concat words))))
        out (loop [ws words sp spans acc []]
              (if (empty? ws)
                acc
                (let [w (first ws) n (count w)]
                  (recur (rest ws) (drop n sp)
                         (into (conj acc n) (apply concat (take n sp)))))))
        chars (map int (apply str (apply concat words)))
        ;; D1526: the keyword ids, every distinct word once in the order it
        ;; first appears, from 1 (0 is no word), each as the (table, index)
        ;; of its first appearance; then the map, a row of ids a table.
        firsts (reduce (fn [m [ti wi w]] (if (contains? m w) m (assoc m w [ti wi])))
                       {} (for [[ti ws] (map-indexed vector words)
                                [wi w] (map-indexed vector ws)]
                            [ti wi w]))
        ids (vec (distinct (apply concat words)))
        d1 (inc (count ids))
        id-list-at (+ bytes-at (count chars))
        map-at (+ id-list-at (* 2 (count ids)))
        id-list (mapcat firsts ids)
        id-map (for [ws words
                     k (range d1)]
                 (if (zero? k) -1 (.indexOf ^java.util.List ws (nth ids (dec k)))))]
    (kl/flat-array ctx (assoc decl :data
                              (vec (concat [t map-at d1 id-list-at] (butlast heads) out
                                           chars id-list id-map))))))

;; ----------------------------------------------------------------- phrases
;;
;; MESSAGES A KIN MODULE SAYS, as data: `keywords` holds words a reader
;; matches, lower case by rule; a phrase is text kin WRITES -- a refusal's
;; wording (B15's dictionary registration) -- so it may hold any printable
;; ASCII, capitals, spaces and punctuation included.
;;
;;     (defdata hr-phrases
;;       :emitter nome.lang/phrases
;;       :data ["no `\\patterns{...}` block" "..."]
;;       :accessors {^I32 hr-phrase-at [^I32 ignored ^I32 i]})
;;
;; THE LAYOUT: [0] n, then a start and a length per phrase, then every
;; phrase's bytes, one number each. A phrase's index is its position.

(defn phrases
  "The `nome.lang/phrases` data emitter: printable ASCII strings, laid out as
  numbers and handed to `kin.lang/flat-array`."
  [ctx {:keys [data] bound :binding :as decl}]
  (let [ps (vec data)
        _ (doseq [p ps]
            (when-not (and (string? p) (re-matches #"[ -~]*" p))
              (throw (ex-info (str "nome.lang/phrases: `" bound "` has " (pr-str p)
                                   ", which is not printable ASCII.")
                              {:binding bound :phrase p}))))
        bytes-at (+ 1 (* 2 (count ps)))
        starts (reductions + bytes-at (map count ps))]
    (kl/flat-array ctx (assoc decl :data
                              (vec (concat [(count ps)]
                                           (interleave (butlast starts) (map count ps))
                                           (map int (apply str ps))))))))

;; ------------------------------------------------------------- unit strings
;;
;; A TABLE TOO BIG TO BE CODE. `kin.lang/flat-array` writes a number per
;; element, which Java turns into a store instruction per element: the
;; hyphenation patterns as arrays were 33 MB of Java (D1361). This emitter
;; takes SIX-BIT UNITS written as characters `0` (0) to `o` (63), one string
;; per line, and lays them out as ONE STRING LITERAL -- a byte string in Rust,
;; a string in Go and C#, and in Java, whose constant pool holds at most
;; 65535 bytes a string, strings of at most 60000 units copied into a `byte[]`
;; once when the class loads. A unit costs one byte of source, two for `\`.
;;
;;     (defdata hy-english-pack
;;       :emitter nome.lang/units
;;       :data ["0A3o..." "..."]
;;       :accessors {^I32 hy-english-size [^I32 ignored]
;;                   ^I32 hy-english-at [^I32 ignored ^I32 i]})
;;
;; The count accessor is a literal; the indexing one answers the unit, 0 to
;; 63. What the units mean is the reader's (`nome.hyphen`).

(def ^:private units-java-part
  "Units per Java string constant: 65535 bytes of modified UTF-8, and a unit
  is one byte of it."
  60000)

(defn units
  "The `nome.lang/units` data emitter: six-bit units as one string literal."
  [ctx {:keys [data accessors] bound :binding}]
  (let [lines (vec data)
        _ (doseq [line lines]
            (when-not (and (string? line) (re-matches #"[0-o]*" line))
              (throw (ex-info (str "nome.lang/units: `" bound "` has a line that"
                                   " is not units `0` to `o`: " (pr-str line))
                              {:binding bound}))))
        n (reduce + (map count lines))
        ind (kin/indent-of ctx)
        unit (get-in ctx [:targets (:target ctx) :indent-unit] "    ")
        quoted (fn [line] (str/replace line "\\" "\\\\"))
        chain (fn [ls] (str/join (str " +\n" ind unit)
                                 (map #(str "\"" (quoted %) "\"") ls)))
        at (case (:target ctx)
             :rust "(({unit}" :go "(int32({unit}" :csharp "({unit}" :java "{unit}")
        index (case (:target ctx)
                :rust (str at bound "[({1}) as usize] as i32) - 48)")
                :go (str at bound "[{1}]) - 48)")
                :csharp (str at bound "[{1}] - 48)")
                :java (str at bound "[{1}]"))]
    (doseq [{:keys [name arity]} accessors]
      (when-not (#{1 2} arity)
        (throw (ex-info (str "nome.lang/units: `" name "` takes " (dec arity)
                             " indices; a unit string has a count (none) and"
                             " a unit (one).")
                        {:binding bound :accessor name}))))
    (merge
     (case (:target ctx)
       ;; `\` AT THE END OF A LINE continues a Rust string and skips the next
       ;; line's indentation, so the literal is one value however it wraps.
       :rust {:type "&[u8]"
              :expr (str "b\"" (str/join (str "\\\n" ind unit) (map quoted lines)) "\"")}
       :go {:type "string" :expr (chain lines)}
       :csharp {:type "string" :expr (chain lines)}
       :java (let [parts (loop [ls lines part [] size 0 out []]
                           (cond
                             (empty? ls) (if (seq part) (conj out part) out)
                             (> (+ size (count (first ls))) units-java-part)
                             (recur ls [] 0 (conj out part))
                             :else (recur (rest ls) (conj part (first ls))
                                          (+ size (count (first ls))) out)))
                   fill (str "unpack" bound)]
               {:type "byte[]"
                :expr (str fill "()")
                :helpers (concat
                          [(str "private static byte[] " fill "() {")
                           (str "    byte[] units = new byte[" n "];")
                           "    String[] parts = {"]
                          (map-indexed
                           (fn [i part]
                             (str "        " (str/replace (chain part) (str "\n" ind unit) "\n            ")
                                  (when (< i (dec (count parts))) ",")))
                           parts)
                          ["    };"
                           "    int at = 0;"
                           "    for (String part : parts) {"
                           "        for (int i = 0; i < part.length(); i++) {"
                           "            units[at++] = (byte) (part.charAt(i) - 48);"
                           "        }"
                           "    }"
                           "    return units;"
                           "}"])})
       (throw (ex-info (str "nome.lang/units does not speak " (:target ctx))
                       {:binding bound})))
     {:accessors (into {} (for [{:keys [name arity]} accessors]
                            [name (if (= 1 arity) (str n) index)]))})))

(def ^:private fresh-cells
  (kl/call {:go "port.NewCells()"
            :rust "(&mut crate::port::Cells::new())"
            :java "Port.newCells()"
            :csharp "Port.NewCells()"}
           {:tag Cells :arity 0}))

(defn- new-cells [ctx form]
  (if-let [[frame slot] (::scratch-slot (meta form))]
    (do (kin/tagged! ctx Cells)
        (kin/emit! ctx "&" frame ".Cells[" (str slot) "]"))
    (fresh-cells ctx form)))

(def ^:private reserve-cells
  ;; D1758: a hint every target takes, not Go's alone -- Rust's, Java's and
  ;; C#'s arenas doubled past a size kin already knew (the layout model and
  ;; its facts, a text pass's records, the paint rows), and the peak held
  ;; the doubling's slack. Rust binds the size first: it is often read off
  ;; the same arena (`cells-len`), and Rust refuses a read inside the
  ;; write's borrow.
  (kl/call {:go "port.CellsReserve({0}, {1})"
            :rust "{ let __want: i32 = {1}; crate::port::cells_reserve({0}, __want); }"
            :java "Port.cellsReserveTo({0}, {1})"
            :csharp "Port.CellsReserveTo({0}, {1})"}
           {:arity 2}))

(defn- cells-reserve
  "Hint a minimum capacity (in cells: the arena's whole length) to the port;
  no cell changes. Both operands are pure."
  [ctx form]
  (when (= :go (:target ctx))
    (kl/need! ctx "nome/port"))
  (reserve-cells ctx form))

(def ^:private trim-cells
  (kl/call {:go "port.CellsTrim({0})"
            :rust "crate::port::cells_trim({0})"
            :java "Port.cellsTrim({0})"
            :csharp "Port.CellsTrim({0})"}
           {:arity 1}))

(defn- cells-trim
  "D1758: an arena's storage cut to its length, for one whose growth is over
  (a projection's outputs, the paint arenas): no cell changes, and the arena
  stays usable."
  [ctx form]
  (when (= :go (:target ctx))
    (kl/need! ctx "nome/port"))
  (trim-cells ctx form))

(defn- let-scratch
  "A let whose direct new-cells bindings are private scratch for a single
  function activation. The bindings cannot escape the function. Keep these
  scopes outside loops because Go returns the buffers on function exit."
  [ctx [_ site bindings & body]]
  (if (= :go (:target ctx))
    (let [pairs (partition 2 bindings)
          slots (count (filter (fn [[_ init]] (= init '(new-cells))) pairs))
          frame (str "__" (kin/local-name ctx (symbol (str "scratch-" site))))
          bindings (loop [result [] slot 0 pairs pairs]
                     (if-let [[name init] (first pairs)]
                       (if (= init '(new-cells))
                         (recur (conj result name (vary-meta init assoc ::scratch-slot [frame slot]))
                                (inc slot) (rest pairs))
                         (recur (conj result name init) slot (rest pairs)))
                       result))
          key (pr-str (str (:kin/ns ctx) "/" site))
          indent (kin/indent-of ctx)]
      (kl/need! ctx "nome/port")
      (kin/emit! ctx indent frame " := port.BorrowScratch(" key ", " (str slots) ")\n"
                 indent "defer " frame ".Release()\n")
      (kin/statement! ctx (list* 'let bindings body)))
    (kin/statement! ctx (list* 'let bindings body))))

(def vocabulary
  {:namespace 'nome.lang
   :targets #{:rust :go :java :csharp}
   :tags {'I32 I32 'U32 U32 'I64 I64 'F64 F64
          'Bool Bool 'Str Str 'Blob Blob 'Sink Sink 'Cells Cells
          'Blobs Blobs 'Bytes Bytes 'LayoutUnit LayoutUnit}
   :names {}
   ;; ---------------------------------------------------------- the casts
   ;;
   ;; TWO FORMS, AND THEY ARE nome'S RATHER THAN kin'S because a cast is
   ;; the one arithmetic thing the four targets spell four ways. Everything
   ;; else in `kin.lang` is generic over the tags -- `(* a b)` is `a * b`
   ;; everywhere and the TYPES decide what it means -- but widening has no
   ;; such spelling, so it needs a template per target and a template per
   ;; target is what a vocabulary is for.
   ;;
   ;; WHY A 32-BIT ENGINE NEEDS 64 BITS AT ALL. SPEC 7 carries layout in
   ;; integers because four languages agree exactly on integer arithmetic
   ;; and do not agree on floats, and `I32` has been enough for every
   ;; module so far. It stops being enough where an intermediate is the
   ;; SQUARE of a coordinate: a rasteriser's edge intersection is
   ;; `x0 + (y - y0) * (x1 - x0) / (y1 - y0)`, whose product needs twice
   ;; the bits of its operands however small the answer is. Bounding the
   ;; coordinates instead would bound the page, which is not a trade a
   ;; print engine can make.
   ;;
   ;; NARROWING TRUNCATES AND IS NOT CHECKED. Rust's `as`, Go's
   ;; conversion, Java's and C#'s casts all keep the low bits, and C#'s
   ;; default `unchecked` context is what makes its cast agree with the
   ;; other three rather than throwing. A caller that needs to know
   ;; whether a value fits must ask before narrowing; this says nothing
   ;; about it, which is the only behaviour all four share.
   :forms {'i64 (kl/call {:rust "({0} as i64)"
                          :go "int64({0})"
                          :java "((long) {0})"
                          :csharp "((long) {0})"}
                         {:tag I64})
           ;; ------------------------------------------------ 64-bit bit twiddling
           ;;
           ;; FOUR FORMS, ADDED FOR ONE CALLER AND SAID SO: `nome.splitmix`,
           ;; which is SplitMix64's step and was written FOUR TIMES in four
           ;; host layers until D646. That is exactly what kin exists to
           ;; prevent, and the entry that carried it named a blocker that was
           ;; not one -- `kin.lang` has no wrapping arithmetic, but A
           ;; VOCABULARY IS EXTENSIBLE BY DESIGN and these live here beside
           ;; the casts, in this project, until they turn out to be general.
           ;;
           ;; WRAPPING IS THE POINT AND NOT AN ACCIDENT. A hash step is
           ;; defined modulo 2^64; three of the four targets wrap silently
           ;; and Rust refuses to, so the arithmetic that agrees everywhere
           ;; is the one written down here. C# is `unchecked` explicitly
           ;; rather than by default, because a csproj may set
           ;; `CheckForOverflowUnderflow` and a hash that threw on one
           ;; consumer's build would be the worst kind of disagreement.
           ;;
           ;; AND THE SHIFT IS LOGICAL, WHICH IS THE BUG THIS REPLACES. A
           ;; SplitMix step shifts an UNSIGNED 64-bit value; an arithmetic
           ;; shift of a negative one keeps the sign bits and gives a
           ;; different number. Java spells it `>>>`, and the other three
           ;; have to say so by going through their unsigned type.
           'mul64 (kl/call {:rust "({0}).wrapping_mul({1})"
                            :go "({0} * {1})"
                            :java "({0} * {1})"
                            :csharp "unchecked({0} * {1})"}
                           {:tag I64})
           'add64 (kl/call {:rust "({0}).wrapping_add({1})"
                            :go "({0} + {1})"
                            :java "({0} + {1})"
                            :csharp "unchecked({0} + {1})"}
                           {:tag I64})
           'shl64 (kl/call {:rust "((({0}) as u64) << ({1})) as i64"
                            :go "int64(uint64({0}) << uint({1}))"
                            :java "({0} << {1})"
                            :csharp "unchecked((long)((ulong)({0}) << {1}))"}
                           {:tag I64})
           'shr64 (kl/call {:rust "(((({0}) as u64) >> ({1})) as i64)"
                            :go "int64(uint64({0}) >> uint({1}))"
                            :java "({0} >>> {1})"
                            :csharp "((long)((ulong)({0}) >> {1}))"}
                           {:tag I64})
           ;; ------------------------------------------------ the face table
           ;;
           ;; TWO READS OF A `Blobs` (D1054): how many, and which -- a blob
           ;; out of the list by a shared borrow, which every target spells
           ;; as an index.
           'new-blobs (kl/call {:rust "&[]" :go "[][]byte{}" :java "new byte[0][]" :csharp "new byte[0][]"} {:tag Blobs})
           'blobs-len (kl/call {:rust "(({0}).len() as i32)"
                                :go "int32(len({0}))"
                                :java "({0}).length"
                                :csharp "({0}).Length"}
                               {:tag I32})
           'blobs-at (kl/call {:rust "({0})[({1}) as usize]"
                               :go "({0})[{1}]"
                               :java "({0})[{1}]"
                               :csharp "({0})[{1}]"}
                              {:tag Blob})
           ;; A SCRATCH ARENA IN ENGINE CODE (D1054), which `nome.test` has
           ;; had since the first law and the engine was kept from by a
           ;; convention SPEC 5 never stated (D1033). The text pass needs
           ;; some forty a paragraph -- the shaper's, the breaker's, the
           ;; bidi resolver's -- and handing each in from four hosts was the
           ;; four-way copy this track exists to remove. THE NORM: hoist a
           ;; scratch arena to the top of the loop it serves and `cells-drop`
           ;; it, rather than making one per turn. Rust promotes the
           ;; temporary (`&mut T::new()`), so it may be bound by `let`.
           'new-cells new-cells
           'let-scratch let-scratch
           'cells-reserve cells-reserve
           'cells-trim cells-trim
           ;; ------------------------------------------------ `Bytes` (HK.0)
           ;;
           ;; SIX FORMS: make one, how long, the byte at, push one (its low
           ;; eight bits; answers where it went), cut back to a length, and
           ;; the `Blob` view a reader takes.
           'new-bytes (kl/call {:go "port.NewBytes()"
                                :rust "(&mut Vec::<u8>::new())"
                                :java "Port.newBytes()"
                                :csharp "Port.NewBytes()"}
                               {:tag Bytes :arity 0})
           'bytes-len (kl/call {:go "port.BytesLen({0})"
                                :rust "(({0}).len() as i32)"
                                :java "Port.bytesLen({0})"
                                :csharp "Port.BytesLen({0})"}
                               {:tag I32})
           'bytes-at (kl/call {:go "port.BytesAt({0}, {1})"
                               :rust "(({0})[({1}) as usize] as i32)"
                               :java "Port.bytesAt({0}, {1})"
                               :csharp "Port.BytesAt({0}, {1})"}
                              {:tag I32})
           'bytes-push (kl/call {:go "port.BytesPush({0}, {1})"
                                 :rust "crate::port::bytes_push({0}, {1})"
                                 :java "Port.bytesPush({0}, {1})"
                                 :csharp "Port.BytesPush({0}, {1})"}
                                {:tag I32})
           'bytes-drop (kl/call {:go "port.BytesDrop({0}, {1})"
                                 :rust "crate::port::bytes_drop({0}, {1})"
                                 :java "Port.bytesDrop({0}, {1})"
                                 :csharp "Port.BytesDrop({0}, {1})"}
                                {:tag I32})
           'bytes-view (kl/call {:go "port.BytesBlob({0})"
                                 :rust "(&({0})[..])"
                                 :java "Port.bytesView({0})"
                                 :csharp "Port.BytesView({0})"}
                                {:tag Blob})
           'bytes-blob (kl/call {:go "port.BytesBlob({0})"
                                 :rust "(&({0})[..])"
                                 :java "Port.bytesBlob({0})"
                                 :csharp "Port.BytesBlob({0})"}
                                {:tag Blob})
           'i32 (kl/call {:rust "({0} as i32)"
                          :go "int32({0})"
                          :java "((int) {0})"
                          :csharp "((int) {0})"}
                         {:tag I32})}
   ;; AN UNANNOTATED INTEGER LITERAL IS AN `I32`. Said here rather than
   ;; assumed, because `kin.lang` ships no default tag and a source that
   ;; wrote `0` would otherwise have nothing to infer a local's type from.
   :literal-tag (fn [v] (when (integer? v) I32))})
