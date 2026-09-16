(ns nome.targets
  "The four languages nome generates, described to kin.

  THREE OF THE FOUR COME FROM KIN UNCHANGED. `kin.target` ships `rust`,
  `java`, `csharp` and `go`, each carrying that language's reserved words, its
  namers and the shape of a module file -- and each deliberately omitting
  `:vfs` and `:path`, because where a namespace's code goes is the project's
  answer and not the language's. So what this file adds is exactly that: a
  place, and a path within it."
  (:require [clojure.string :as str]
            [kin.target :as target]
            [kin.vfs :as vfs]))

(defn- segments [ns-name] (str/split (str ns-name) #"\."))
(defn- last-seg [ns-name] (last (segments ns-name)))

(defn- pascal [s] (str/join (mapv str/capitalize (str/split (str s) #"-"))))

;; WHERE THE GENERATED CODE GOES, and it is computed rather than listed: give
;; a namespace and each target answers a file, with no table anywhere. The
;; subtree is parallel to the hand-written one -- `gen/` beside `host/` -- so
;; a file kin owns and a file a person owns are never in the same directory
;; and never in doubt.

(def targets
  {:rust (assoc target/rust
                :vfs (vfs/disk-vfs "gen/rust")
                ;; `nome.layout.flex` -> `nome/layout/flex.rs`, which is where
                ;; Rust insists a module lives. The parent needs `pub mod
                ;; flex;` to reach it, and kin REPORTS that line rather than
                ;; writing it: writing into a file kin does not own is the
                ;; splice problem under another name.
                :path (fn [ns-name] (str (str/join "/" (segments ns-name)) ".rs")))

   :go (assoc target/go
              :vfs (vfs/disk-vfs "gen/go")
              ;; A GO PACKAGE IS A DIRECTORY, and its files may be named
              ;; anything -- so the last segment is both the directory and
              ;; the file, which is the convention every Go module follows.
              :path (fn [ns-name]
                      (str (str/join "/" (segments ns-name)) "/"
                           (last-seg ns-name) ".go")))

   :java (assoc target/java
                :vfs (vfs/disk-vfs "gen/java")
                ;; The package path, which is where Java insists a class
                ;; lives: `nome.layout.flex` -> `nome/layout/Flex.java`.
                :path (fn [ns-name]
                        (str (str/join "/" (butlast (segments ns-name))) "/"
                             (pascal (last-seg ns-name)) ".java")))

   :csharp (assoc target/csharp
                  :vfs (vfs/disk-vfs "gen/csharp")
                  :path (fn [ns-name]
                          (str (str/join "/" (mapv pascal (butlast (segments ns-name)))) "/"
                               (pascal (last-seg ns-name)) ".cs")))})
