;; The one place the package version lives: `version.edn` (P11.1; D1486 moved nome to emon's D886 scheme).
;;
;;   bb version                         print the version
;;   bb version set X.Y.Z               rewrite version.edn (ONLY that file)
;;   bb version bump major|minor|patch  the same, from the current version
;;   bb version --check TAG [--source-only]
;;                                      exit 1 unless version.edn equals TAG (a leading v is allowed), every tracked
;;                                      release field of the inventory is the placeholder 0.0.0-dev (a hard-coded
;;                                      version is an error), and every staged copy under dist/stage carries TAG
;;                                      (skipped with --source-only)
;;   bb version --stamp FILE...         replace the placeholder with the version in build/stage COPIES
;;   bb version --stamp-copy SRC DST    copy SRC to DST with the placeholder replaced (DST untouched when unchanged)
;;   bb version --paths                 the inventory's files
;;   bb version --self-test             on a temporary COPY of the inventory; the real tree is not touched
;;
;; Every tracked manifest, the CLI's and C/pod's version strings, the Dart package and the assembled unit manifest hold
;; 0.0.0-dev. The packagers stamp the copies they stage (tools/package.py `put` and `rust_tree`, sdk/hyphenation/prepare.py,
;; sdk/font-packs/prepare.py, tools/dart.py), so a release commit changes version.edn alone. Go's version is its tag
;; `go/vX.Y.Z` and its module-zip prefix. Manifests are matched as TEXT: group 2 of each pattern is the version.
(require '[babashka.fs :as fs]
         '[clojure.edn :as edn]
         '[clojure.string :as str])

(def semver-re #"(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)(?:-(?:0|[1-9]\d*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9]\d*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*))*)?")

(def placeholder "0.0.0-dev")

;; The inventory (DEVLOG D525). :n = how many times the pattern must match in the file.
(def targets
  [{:file "sdk/js/package.json" :what "npm @3sln/nome"
    :re #"(\"version\": \")([^\"]+)(\")" :n 1}
   {:file "sdk/js/package.json" :what "fonts peer range"
    :re #"(\"@3sln/nome-fonts\": \"\^)([^\"]+)(\")" :n 1}
   {:file "sdk/js/package.json" :what "hyphenation peer range"
    :re #"(\"@3sln/nome-hyphenation\": \"\^)([^\"]+)(\")" :n 1}
   {:file "sdk/js/package.json" :what "font pack peer ranges"
    :re #"(\"@3sln/nome-fonts-[a-z-]+\": \"\^)([^\"]+)(\")" :n 9}
   {:file "sdk/hyphenation/package.json" :what "npm hyphenation"
    :re #"(\"version\": \")([^\"]+)(\")" :n 1}
   {:file "sdk/fonts/package.json" :what "npm fonts"
    :re #"(\"version\": \")([^\"]+)(\")" :n 1}
   {:file "release/pkg/rust/Cargo.toml" :what "assembled crate"
    :re #"(?m)(^version = \")([^\"]+)(\")" :n 1}
   {:file "host/cli/Cargo.toml" :what "assembled CLI"
    :re #"(?m)(^version = \")([^\"]+)(\")" :n 1}
   {:file "kin/scripts/unit" :what "assembled unit Cargo.toml"
    :re #"(?m)(^version = \")([^\"]+)(\")" :n 1}
   {:file "host/cli/src/main.rs" :what "CLI --version"
    :re #"(const VERSION: &str = \")([^\"]+)(\")" :n 1}
   {:file "host/c/src/lib.rs" :what "C binding: nome_version()"
    :re #"(static VERSION: &\[u8\] = b\")([^\"\\]+)(\\0\")" :n 1}
   {:file "host/pod/src/main.rs" :what "pod capabilities version"
    :re #"(\"version\".into\(\), Json::Str\(\")([^\"]+)(\".into\(\)\))" :n 1}
   ;; D1536: each SDK's version accessor (C's is nome_version() above, C++ wraps it)
   {:file "host/rust/src/nome.rs" :what "Rust nome::version()"
    :re #"(pub fn version\(\) -> &'static str \{ \")([^\"]+)(\" \})" :n 1}
   {:file "host/go/nome/version.go" :what "Go nome.Version()"
    :re #"(const version = \")([^\"]+)(\")" :n 1}
   {:file "host/java/nome/PackageVersion.java" :what "Java Engine.version()"
    :re #"(static final String VALUE = \")([^\"]+)(\")" :n 1}
   {:file "host/csharp/Nome/PackageVersion.cs" :what "C# Engine.Version"
    :re #"(internal const string Value = \")([^\"]+)(\")" :n 1}
   {:file "sdk/js/nome.mjs" :what "JS version"
    :re #"(export const version = \")([^\"]+)(\")" :n 1}
   {:file "release/pkg/java/pom.xml" :what "Maven"
    :re #"(<artifactId>nome</artifactId>\s*<version>)([^<]+)(</version>)" :n 1}
   {:file "release/pkg/csharp/Nome.csproj" :what "NuGet"
    :re #"(<Version>)([^<]+)(</Version>)" :n 1}
   ;; D1486: the Dart package (pub.dev `nome`) and the release whose C bundles its build hook downloads
   {:file "host/dart/nome/pubspec.yaml" :what "pub.dev nome"
    :re #"(?m)(^version: )(\S+)()" :n 1}
   {:file "host/dart/nome/lib/src/native_assets.g.dart" :what "Dart build hook's release version"
    :re #"(version: ')([^']+)(')" :n 1}])

;; how many DISTINCT files the targets and version.edn make
(def n-files (inc (count (distinct (map :file targets)))))

(defn- die [code & msg]
  (binding [*out* *err*] (println (str/join " " msg)))
  (System/exit code))

(defn- path [root f] (str (fs/path root f)))

(defn- find-versions
  "The versions a target's file holds: a seq of strings (one per match)."
  [root {:keys [file re]}]
  (let [p (path root file)]
    (when (fs/exists? p)
      (mapv #(nth % 2) (re-seq re (slurp p))))))

(defn current [root]
  (let [p (path root "version.edn")
        v (:version (edn/read-string (slurp p)))]
    (when-not (and (string? v) (re-matches semver-re v))
      (throw (ex-info (str "version.edn does not hold {:version \"X.Y.Z\"}: " (pr-str v)) {})))
    v))

(defn mismatches
  "version.edn differs from `want`, or a tracked release field is not the placeholder: a seq of [file what found]."
  [root want]
  (let [cur (try (current root) (catch Exception e (str "unreadable (" (ex-message e) ")")))
        base (if (= cur want) [] [["version.edn" "the single source" cur]])]
    (into base
          (mapcat (fn [{:keys [file what n] :as t}]
                    (let [vs (find-versions root t)]
                      (cond
                        (nil? vs) [[file what "file missing"]]
                        (not= n (count vs)) [[file what (str "expected " n " version field(s), found " (count vs))]]
                        :else (for [v vs :when (not= v placeholder)]
                                [file what (str v " is hard-coded; the tracked field must be " placeholder)])))))
          targets)))

(defn stamp-text [text version] (str/replace text placeholder version))

(defn stamp-file! [file version]
  (let [before (slurp file) after (stamp-text before version)]
    (when-not (= before after) (spit file after))))

(defn stamp-copy! [src dst version]
  (let [after (stamp-text (slurp src) version)]
    (when-let [parent (fs/parent dst)] (fs/create-dirs parent))
    (when-not (and (fs/exists? dst) (= after (slurp dst))) (spit dst after))))

(defn set-version! [root v]
  (when-not (re-matches semver-re v)
    (throw (ex-info (str "not a version (X.Y.Z): " v) {:usage true})))
  (spit (path root "version.edn") (str "{:version " (pr-str v) "}\n")))

(defn bump [v part]
  (let [[a b c] (map parse-long (str/split (re-find #"^\d+\.\d+\.\d+" v) #"\."))]
    (case part
      "major" (str (inc a) ".0.0")
      "minor" (str a "." (inc b) ".0")
      "patch" (str a "." b "." (inc c)))))

;; Where the packagers stage each template under dist/stage; a staged copy that exists must carry the version.
(def staged-files
  {"release/pkg/rust/Cargo.toml" ["rust/Cargo.toml" "cli/rust/Cargo.toml"]
   "host/cli/Cargo.toml" ["cli/cli/Cargo.toml"]
   "host/cli/src/main.rs" ["cli/cli/src/main.rs"]
   ;; D1536: the accessors, where each packager stages them
   "host/rust/src/nome.rs" ["rust/src/nome_api.rs" "c/src/nome_api.rs" "pod/src/nome_api.rs" "cli/rust/src/nome_api.rs" "js/wasm/src/nome_api.rs"]
   "host/go/nome/version.go" ["go/tree/go/version.go"]
   "host/java/nome/PackageVersion.java" ["java/src/main/java/com/_3sln/nome/PackageVersion.java"]
   "host/csharp/Nome/PackageVersion.cs" ["csharp/src/host/PackageVersion.cs" "csharp-slim/src/host/PackageVersion.cs"]
   "sdk/js/nome.mjs" ["js/nome.mjs"]
   "release/pkg/java/pom.xml" ["java/pom.xml"]
   "release/pkg/csharp/Nome.csproj" ["csharp/Nome.csproj" "csharp-slim/Nome.csproj"]
   "sdk/js/package.json" ["js/package.json"]
   "sdk/fonts/package.json" ["fonts/package.json"]
   "host/dart/nome/pubspec.yaml" ["dart/nome/pubspec.yaml"]
   "host/dart/nome/lib/src/native_assets.g.dart" ["dart/nome/lib/src/native_assets.g.dart"]})

(defn staged-mismatches [stage want]
  (vec (for [{:keys [file re n what]} targets
             staged (get staged-files file)
             :let [p (path stage staged)] :when (fs/exists? p)
             :let [versions (map #(nth % 2) (re-seq re (slurp p)))]
             :when (or (not= n (count versions)) (some #(not= want %) versions))]
         [p what (str "staged version fields: " (pr-str versions) "; want " want)])))

(defn check [root tag & [source-only?]]
  (let [want (str/replace tag #"^v" "")]
    (when-not (re-matches semver-re want)
      (die 2 "bb version --check wants a tag like v1.2.3 or 1.2.3, got" (pr-str tag)))
    (let [bad (concat (mismatches root want) (when-not source-only? (staged-mismatches (path root "dist/stage") want)))]
      (if (empty? bad)
        (println (str "ok: version.edn is " want "; every tracked release field is " placeholder " (" n-files " files)"))
        (do (println (str "version mismatch, want " want ":"))
            (doseq [[f what found] bad] (println (str "  " f " (" what "): " found)))
            (System/exit 1))))))

;; ------------------------------------------------------------------------------------------------ the self-test

(defn self-test []
  (let [real (str (fs/absolutize "."))
        tmp (str (fs/create-temp-dir {:prefix "nome-version-"}))
        files (distinct (cons "version.edn" (map :file targets)))
        snap #(into {} (map (fn [f] [f (slurp (path % f))]) files))
        fails (atom [])
        t! (fn [label ok] (when-not ok (swap! fails conj label)) (println (if ok "  ok  " "  FAIL") label))]
    (try
      (let [real-before (snap real)]
        (doseq [f files]
          (fs/create-dirs (fs/parent (path tmp f)))
          (fs/copy (path real f) (path tmp f)))
        (let [orig (snap tmp)]
          (t! "the tracked tree holds only placeholders" (empty? (mismatches tmp (current tmp))))
          (set-version! tmp "9.8.7-rc.1")
          (t! "set: check 9.8.7-rc.1 passes" (empty? (mismatches tmp "9.8.7-rc.1")))
          (t! "set touches version.edn alone" (every? #(= (orig %) (slurp (path tmp %))) (remove #{"version.edn"} files)))
          (t! "bump patch" (= "9.8.8" (bump "9.8.7" "patch")))
          (t! "bump minor (from a prerelease)" (= "9.9.0" (bump "9.8.7-rc.1" "minor")))
          (t! "bump major" (= "10.0.0" (bump "9.8.7" "major")))
          (t! "check of another version names version.edn alone" (= [["version.edn" "the single source" "9.8.7-rc.1"]] (mismatches tmp "9.8.8")))
          (doseq [bad ["01.2.3" "1.2" "1.2.3-" "1.2.3-a..b" "1.2.3-01"]]
            (let [before (snap tmp)
                  refused (try (set-version! tmp bad) false (catch Exception _ true))]
              (t! (str "malformed version refused: " bad) (and refused (= before (snap tmp))))))
          ;; a hard-coded version in any tracked file is named
          (doseq [f (distinct (map :file targets))]
            (let [p (path tmp f)]
              (spit p (str/replace-first (orig f) placeholder "1.2.3"))
              (t! (str "a hard-coded version is named: " f) (some #(= f (first %)) (mismatches tmp (current tmp))))
              (spit p (orig f))))
          (let [f "host/c/src/lib.rs" p (path tmp f)]
            (spit p (str/replace (orig f) "static VERSION" "static RENAMED"))
            (t! "a field the pattern no longer finds is named" (= [f] (mapv first (mismatches tmp (current tmp)))))
            (spit p (orig f)))
          ;; stamping copies
          (t! "stamp-text" (= "version=9.8.7-rc.1" (stamp-text "version=0.0.0-dev" (current tmp))))
          (doseq [f (distinct (map :file targets))] (stamp-file! (path tmp f) (current tmp)))
          (t! "every stamped field carries the version"
              (every? (fn [{:keys [n] :as t}] (= (repeat n (current tmp)) (find-versions tmp t))) targets))
          (let [stage (path tmp "dist/stage") staged (path stage "rust/Cargo.toml") src (path real "release/pkg/rust/Cargo.toml")]
            (stamp-copy! src staged "9.8.7-rc.1")
            (t! "a staged manifest at the version passes" (empty? (staged-mismatches stage "9.8.7-rc.1")))
            (t! "a staged manifest at another version is named" (seq (staged-mismatches stage "9.8.8")))
            (java.nio.file.Files/setLastModifiedTime (fs/path staged) (java.nio.file.attribute.FileTime/fromMillis 123000))
            (stamp-copy! src staged "9.8.7-rc.1")
            (t! "an unchanged stamped copy keeps its time" (= 123000 (.toMillis (fs/last-modified-time staged))))
            (spit staged (slurp src))
            (t! "an unstamped staged copy is named" (seq (staged-mismatches stage "9.8.7-rc.1")))))
        (t! "the real tree was not touched" (= real-before (snap real))))
      (finally (fs/delete-tree tmp)))
    (if (seq @fails)
      (do (println "self-test FAILED:" (str/join ", " @fails)) (System/exit 1))
      (println "self-test ok: one-file bump, placeholders only, staged stamping, prereleases, source isolation"))))

;; ------------------------------------------------------------------------------------------------ main

(defn -main [args]
  (let [root (str (fs/absolutize "."))
        [a b & more] args]
    (try
      (cond
        (empty? args) (println (current root))
        (= args ["--paths"]) (doseq [f (distinct (cons "version.edn" (map :file targets)))] (println f))
        (and (= a "--stamp-copy") b (= 1 (count more))) (stamp-copy! b (first more) (current root))
        (= a "--stamp") (doseq [f (rest args)] (stamp-file! f (current root)))
        (and (= a "set") b (empty? more)) (do (set-version! root b) (println (str "set " b " in version.edn")))
        (and (= a "bump") (#{"major" "minor" "patch"} b) (empty? more))
        (let [v (bump (current root) b)] (set-version! root v) (println (str "bumped to " v)))
        (and (= a "--check") b (or (empty? more) (= ["--source-only"] (vec more)))) (check root b (seq more))
        (and (= a "--self-test") (nil? b)) (self-test)
        :else (die 2 "usage: bb version | set X.Y.Z | bump major|minor|patch | --check TAG [--source-only] | --stamp FILE... | --stamp-copy SRC DST | --paths | --self-test"))
      (catch clojure.lang.ExceptionInfo e
        (die (if (:usage (ex-data e)) 2 1) (ex-message e))))))

(when (= *file* (System/getProperty "babashka.file"))
  (-main *command-line-args*))
