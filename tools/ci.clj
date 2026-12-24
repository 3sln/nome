#!/usr/bin/env bb
;; Conservative adaptation of emon's gate map: every source change requests
;; every runnable gate. Frozen-baseline/Chrome recorders require explicit inputs. No guessed dependency can silently omit a check.
;;
;;   bb ci coverage                         ci/gate-map.edn lists exactly the bb.edn gates
;;   bb ci plan [--base REF] [--head REF]   verify.yml's matrix: every gate, or none when the diff is only `:pr :none` paths
;;   bb ci verify-plan --head SHA --mode scoped|full
;;                                          scoped: the base is the newest first-parent ancestor with a green nome/verified status (D1459, emon D550)
;;   bb ci pr-plan --base REF [--head REF]  pr.yml's heavy gates: ci/gate-map.edn `:pr :rules` over the changed paths (D1459)
;;   bb ci reach [--base REF] [kin/x.kin ...]  the module gates changed kin modules reach, in their runnable forms (D1659, D1687)
;;   bb ci forms GATE...                    remote-gates' tokens for those gates: `gate` or `gate:kind` per kind (D1687)
;;   bb ci cheap                            the always-cheap sweep (docs/agent-brief.md), each gate green = exit 0 and no FAIL
;;   bb ci core                             the release core: coverage, version, api-diff, release-audit, release-check, release-policy
(require '[clojure.edn :as edn] '[clojure.set] '[clojure.string :as str]
         '[babashka.process :as p] '[cheshire.core :as json] '[release.lib :as rl])
(def util #{:init :gen :emit :gates :bench :bench-tasks :bench-doc :throwcost :acceptance :fuzz-native
            :formprint-baseline :formprint-chrome :imagerender-proof
            :version :package :publish :release-notes :release-ops :release-verify :release-policy :ci :site :demo
            ;; D1229's live-Chrome differential is a report that exits 0 on any diff (D1291).
            :chromediff
            ;; D1729's raster-backend conformance kit is a report: a backend's accuracy is its own.
            :raster-plugin
            ;; D1869's eager window census is a report: BG2b-4b's reasons and admissions over the corpus.
            :eagerwin})
(defn tasks [] (-> (edn/read-string (slurp "bb.edn")) :tasks keys (->> (map (comp keyword name))) set (clojure.set/difference util)))
(defn config [] (edn/read-string (slurp "ci/gate-map.edn")))
(defn coverage []
  (let [listed (set (map keyword (:gates (config)))) actual (tasks)
        pr (:pr (config)) gates (set (:gates (config)))]
    (assert (= actual listed) (str "stale ci/gate-map.edn: missing " (clojure.set/difference actual listed) " extra " (clojure.set/difference listed actual)))
    (assert (= ["--check"] (get-in (config) [:arguments "docs"])) "docs gate must run --check")
    (assert (every? gates (concat (:heavy pr) (mapcat second (:rules pr)) (map first (remove #(= "gen" (first %)) (:cheap pr)))))
            "ci/gate-map.edn :pr names a gate that is not in :gates")
    (println "ok CI map covers" (count actual) "gates; unknown paths request all gates")))

;; ---------------------------------------------------------------------------------------------------- paths -> gates (D1459)
(defn- matcher [glob] (.getPathMatcher (java.nio.file.FileSystems/getDefault) (str "glob:" glob)))
(defn- matches? [glob path] (.matches (matcher glob) (java.nio.file.Paths/get path (make-array String 0))))
(defn gates-for
  "The heavy gates one changed path requests: the first matching rule's, [] for a `:none` path, every heavy gate otherwise."
  [{:keys [rules none heavy]} path]
  (if-let [[_ gs] (first (filter (fn [[globs _]] (some #(matches? % path) globs)) rules))]
    gs
    (if (some #(matches? % path) none) [] heavy)))
(defn pr-gates "The heavy gates a set of changed paths requests, in :heavy order then rule order." [pr paths]
  (let [want (set (mapcat #(gates-for pr %) paths))]
    (vec (distinct (filter want (concat (:heavy pr) (mapcat second (:rules pr))))))))
(defn changed [base head]
  (let [r (p/shell {:out :string :err :string :continue true} "git" "diff" "--name-only" (str base "..." head))]
    (when-not (zero? (:exit r)) (throw (ex-info (str "git diff failed: " (:err r)) {})))
    (vec (remove str/blank? (str/split-lines (:out r))))))
(defn- opts [args] (into {} (map (fn [[k v]] [(keyword (str/replace k #"^--" "")) v]) (partition 2 args))))
(defn- matrix [all?]
  (let [rows (if all? (mapv (fn [g] {:gate g :args (str/join " " (get-in (config) [:arguments g] []))}) (:gates (config))) [])]
    {:include rows :has_gates (boolean (seq rows))}))
(defn- docs-only? [paths] (and (seq paths) (empty? (pr-gates (:pr (config)) paths))
                               (every? (fn [p] (some #(matches? % p) (:none (:pr (config))))) paths)))
(defn plan [{:keys [base head]}]
  (let [paths (when base (changed base (or head "HEAD")))]
    (println (json/generate-string (assoc (matrix (not (docs-only? paths))) :base base :paths (count paths))))))
(defn verify-plan [{:keys [head mode]}]
  (let [head (or head "HEAD")]
    (if (= mode "full")
      (println (json/generate-string (assoc (matrix true) :base nil :mode "full")))
      (let [found (rl/find-verified (rest (rl/first-parent-shas head 61)) #(rl/statuses-of (rl/repo) %))]
        (binding [*out* *err*] (println "verify base:" (or (:sha found) (str "none (" (or (:error found) "no verified ancestor") "): everything runs"))))
        (if-let [base (:sha found)]
          (plan {:base base :head head})
          (println (json/generate-string (assoc (matrix true) :base nil :mode "scoped"))))))))
;; ---------------------------------------------------------------------------------------------------- kin module -> module gates (D1659)
;; `bb cascade` and `bb computed` sat red from D1616 to D1659 because no worker's list named them: the heavy set never does, and
;; "the module gates the change touches" was each worker's guess. A module gate's reach is not a guess: its harness is Go that imports
;; the generated packages it drives. So a gate reaches a changed kin module when the module is in the import closure of the Go files
;; its task's script names (gen/go's own imports, transitively); a harness that imports the host (`nome/nome`) reaches every module
;; and is the usual set's business, so it is reported apart. Nothing here is a list: it is read from bb.edn, the scripts and gen/go.
(defn- go-imports [file] (set (map second (re-seq #"\"nome/([a-z0-9]+)\"" (slurp file)))))
(defn- go-graph []
  (into {} (for [d (.listFiles (java.io.File. "gen/go")) :when (.isDirectory d)]
             [(.getName d) (apply clojure.set/union #{} (for [f (.listFiles d) :when (str/ends-with? (.getName f) ".go")] (go-imports f)))])))
(defn- closure [graph roots]
  (loop [seen #{} todo (vec roots)]
    (if-let [m (peek todo)]
      (if (seen m) (recur seen (pop todo)) (recur (conj seen m) (into (pop todo) (get graph m))))
      seen)))
(defn- task-files
  "The repository files a gate's bb.edn task names (its script), and the Go files those scripts name, one level."
  [task]
  (let [named (filter #(.isFile (java.io.File. %)) (map second (re-seq #"\"((?:kin/scripts|tools|test)/[^\" ]+)\"" (pr-str (:task task)))))
        gos (mapcat #(re-seq #"(?:kin/scripts|test|tools)/[A-Za-z0-9_./-]+\.go" (slurp %)) named)]
    (distinct (filter #(.isFile (java.io.File. %)) (concat named gos)))))
(defn harness-imports
  "gate -> the nome packages its harness's Go files import directly, for every gate in ci/gate-map.edn. `nome/nome` is the host
   unless the harness brings its own `package nome` (`bb computed` copies `kin/scripts/substitute.go` there)."
  []
  (let [tasks (:tasks (edn/read-string (slurp "bb.edn")))]
    (into {} (for [g (:gates (config)) :let [t (get tasks (symbol g))] :when (map? t)
                   :let [gos (filter #(str/ends-with? % ".go") (task-files t))
                         own-nome? (some #(re-find #"(?m)^package nome$" (slurp %)) gos)
                         im (apply clojure.set/union #{} (map go-imports gos))]]
               [g (if own-nome? (disj im "nome") im)]))))
;; A GATE THAT WANTS A KIND (D1687). `bb driverdocs` with no argument prints `FAIL driverdocs wants a kind` and exits 2, so a
;; reach list that names it bare sent remote-gates a gate that could only go red. A kinded gate's script answers `--kinds` with
;; the kinds it runs under (read off its own table); its runnable forms are `gate kind` for each one, and every other gate's is
;; itself. Which gates are kinded is read from the scripts too: one whose script handles `--kinds`.
(defn gate-kinds
  "The kinds a gate's script reports under `--kinds`, or nil for a gate that runs bare."
  [g]
  (when-let [t (get (:tasks (edn/read-string (slurp "bb.edn"))) (symbol g))]
    (when (map? t)
      (when-let [script (first (filter #(and (not (str/ends-with? % ".go")) (str/includes? (slurp %) "\"--kinds\""))
                                       (task-files t)))]
        (let [r (p/shell {:out :string :err :string :continue true} script "--kinds")
              ks (remove str/blank? (str/split (str/trim (:out r)) #"\s+"))]
          (when-not (and (zero? (:exit r)) (seq ks))
            (throw (ex-info (str script " --kinds reported no kinds: " (:err r)) {})))
          (vec ks))))))
(defn runnable-forms "gate -> the argument vectors it runs under: [[]] for a bare gate, [[k] ...] for a kinded one." [g]
  (if-let [ks (gate-kinds g)] (mapv vector ks) [[]]))
(defn remote-tokens
  "remote-gates' tokens for a gate list: `gate` or `gate:kind` (one token per runnable form; a token that already names its
   kind stays as it is)."
  [gates]
  (vec (mapcat (fn [g] (if (str/includes? g ":") [g] (map #(str/join ":" (cons g %)) (runnable-forms g)))) gates)))
(defn kin-modules "The generated modules a set of changed paths changes: kin/<m>.kin with a gen/go/<m>." [paths]
  (set (for [p paths :let [[_ m] (re-matches #"kin/([a-z0-9]+)\.kin" p)] :when (and m (.isDirectory (java.io.File. (str "gen/go/" m))))] m)))
(defn reach
  "{:direct gates whose harness imports a changed module, :closure gates that reach one through gen/go's imports, :engine gates
   whose harness imports the host and so reach every module}."
  [modules]
  (let [graph (go-graph) hi (harness-imports)
        engine (set (for [[g im] hi :when (im "nome")] g))
        hits (fn [f] (set (for [[g im] hi :when (and (not (engine g)) (seq (clojure.set/intersection modules (f im))))] g)))
        direct (hits identity)]
    {:modules (vec (sort modules))
     :direct (vec (sort direct))
     :closure (vec (sort (clojure.set/difference (hits #(closure graph %)) direct)))
     :engine (vec (sort engine))}))
(defn- worktree-changed [base]
  (let [r (p/shell {:out :string :err :string :continue true} "git" "diff" "--name-only" base)]
    (when-not (zero? (:exit r)) (throw (ex-info (str "git diff failed: " (:err r)) {})))
    (vec (remove str/blank? (str/split-lines (:out r))))))
(defn reach-cmd
  "bb ci reach [--base REF] [kin/x.kin ...]: the module gates the changed kin modules reach (default: the working tree against main)."
  [args]
  (let [[base paths] (if (= "--base" (first args)) [(second args) (drop 2 args)] [nil args])
        r (reach (kin-modules (if (seq paths) paths (worktree-changed (or base "main")))))]
    (println "changed kin modules:" (str/join " " (:modules r)))
    (println "gates whose harness imports one:" (str/join " " (:direct r)))
    (println "gates that reach one through gen/go's imports:" (str/join " " (:closure r)))
    (println "gates that render through the host (reach every module; the brief's change-kind rows pick among them):"
             (str/join " " (:engine r)))
    (when (seq (:modules r))
      (let [named (concat (:direct r) (:closure r))
            kinded (filter gate-kinds (:engine r))]
        (println (str "run: the usual set, the change-kind rows, and "
                      (str/join ", " (for [g named f (runnable-forms g)] (str/join " " (cons "bb" (cons g f)))))))
        (when (seq kinded)
          (println (str "kinded gates above run once per kind: "
                        (str/join ", " (for [g kinded f (runnable-forms g)] (str/join " " (cons "bb" (cons g f))))))))
        (println (str "remote: kin/scripts/remote-gates " (str/join " " (remote-tokens named))))))))
(defn pr-plan [{:keys [base head]}]
  (let [paths (changed base (or head "HEAD")) gates (pr-gates (:pr (config)) paths)]
    (println (json/generate-string {:heavy gates :gates (str/join " " gates) :has_heavy (boolean (seq gates)) :paths (count paths)}))))

;; ---------------------------------------------------------------------------------------------------- the cheap sweep (D1291, D1459)
(defn cheap []
  (let [bad (doall (for [cmd (:cheap (:pr (config)))
                         :let [r (apply p/shell {:out :string :err :out :continue true} "bb" cmd)
                               fail? (or (not (zero? (:exit r))) (re-find #"FAIL" (:out r)))]]
                     (do (println (if fail? "FAIL" "ok  ") (str "bb " (str/join " " cmd)) (str "(exit " (:exit r) ")"))
                         (when fail? (println (:out r)))
                         (when fail? cmd))))]
    (when (some some? bad) (System/exit 1))
    (println "ok cheap sweep:" (count (:cheap (:pr (config)))) "gates")))

(defn self-test []
  (let [pr (:pr (config)) heavy (:heavy pr)]
    (doseq [[label ok?] [["kin source requests every heavy gate" (= heavy (pr-gates pr ["kin/flex.kin"]))]
                         ["docs and notes request none" (= [] (pr-gates pr ["docs/releasing.md" "docs/research/x/y.json" "README.md" ".github/workflows/pr.yml"]))]
                         ["ROADMAP is scored" (= ["scores"] (pr-gates pr ["ROADMAP.md"]))]
                         ["a WPT case requests wpt only" (= ["wpt"] (pr-gates pr ["test/wpt/css/a.html"]))]
                         ["host code requests the usual remote set" (= ["engine" "unit" "limits" "driver" "check" "harnesses" "identity"] (pr-gates pr ["host/go/nome/document.go"]))]
                         ["the Dart package requests its gate alone" (= ["dart"] (pr-gates pr ["host/dart/nome/lib/src/api.dart"]))]
                         ["the C API requests the usual remote set and the Dart gate" (= #{"engine" "unit" "limits" "driver" "check" "harnesses" "identity" "dart"} (set (pr-gates pr ["host/c/nome.h"])))]
                         ["an unknown path requests every heavy gate" (= heavy (pr-gates pr ["tools/package.py" "docs/a.md"]))]
                         ["docs-only diff plans no verify gate" (docs-only? ["docs/a.md" "docs/research/b.md"])]
                         ["docs/snippets is not docs-only (docs --check compiles it)" (not (docs-only? ["docs/snippets/go.go"]))]
                         ["an empty diff is not docs-only" (not (docs-only? []))]
                         ;; D1659: D1616 and D1624 changed kin/cascadeloop.kin and left these two red, unrun.
                         ["a cascade-loop change reaches bb cascade and bb computed"
                          (every? (set (:direct (reach (kin-modules ["kin/cascadeloop.kin"])))) ["cascade" "computed"])]
                         ["a styleshare change reaches them through gen/go's imports"
                          (every? (set (:closure (reach (kin-modules ["kin/styleshare.kin"])))) ["cascade" "computed"])]
                         ["a host-rendering harness is not mistaken for a module gate"
                          (not-any? (set (:engine (reach #{}))) ["cascade" "computed"])]
                         ;; D1687: `ci reach` named `driverdocs` bare, remote-gates ran it bare, and it went red on its usage line.
                         ["a gate whose script refuses a bare run reports its kinds"
                          (every? (fn [g] (let [t (get (:tasks (edn/read-string (slurp "bb.edn"))) (symbol g))
                                                refuses? (and (map? t) (some #(re-find #"wants a kind" (slurp %)) (task-files t)))]
                                            (or (not refuses?) (seq (gate-kinds g)))))
                                  (:gates (config)))]
                         ["driverdocs expands to one remote token per kind, none bare"
                          (let [ts (remote-tokens ["driverdocs"])]
                            (and (= (count ts) (count (gate-kinds "driverdocs"))) (> (count ts) 1)
                                 (every? #(str/starts-with? % "driverdocs:") ts)))]
                         ["remote-gates sends the same tokens (its --dry-run)"
                          (let [r (p/shell {:out :string :err :string :continue true} "kin/scripts/remote-gates" "--dry-run" "driverdocs" "engine")]
                            (= (str/join " " (remote-tokens ["driverdocs" "engine"])) (str/trim (:out r))))]]]
      (assert ok? label) (println "ok" label))
    (println "ci self-test ok")))

(let [[op & more] *command-line-args*]
  (case op
    "coverage" (coverage)
    "plan" (plan (opts more))
    "verify-plan" (verify-plan (opts more))
    "pr-plan" (pr-plan (opts more))
    "reach" (reach-cmd more)
    "forms" (println (str/join " " (remote-tokens more)))
    "cheap" (cheap)
    "--self-test" (self-test)
    "core" (do (coverage)
                (doseq [cmd [["bb" "version" "--check" (:version (edn/read-string (slurp "version.edn")))]
                             ["bb" "api-diff"] ["bb" "release-audit"] ["bb" "release-check"] ["bb" "release-policy"]]]
                  (apply p/shell cmd)))
    (throw (ex-info "usage: bb ci plan|verify-plan|pr-plan|cheap|coverage|core|--self-test" {}))))
