#!/usr/bin/env bb
;; Conservative adaptation of emon's gate map: every source change requests
;; every runnable gate. Frozen-baseline/Chrome recorders require explicit inputs. No guessed dependency can silently omit a check.
;;
;;   bb ci coverage                         ci/gate-map.edn lists exactly the bb.edn gates
;;   bb ci plan [--base REF] [--head REF]   verify.yml's matrix: every gate, or none when the diff is only `:pr :none` paths
;;   bb ci verify-plan --head SHA --mode scoped|full
;;                                          scoped: the base is the newest first-parent ancestor with a green nome/verified status (D1459, emon D550)
;;   bb ci pr-plan --base REF [--head REF]  pr.yml's heavy gates: ci/gate-map.edn `:pr :rules` over the changed paths (D1459)
;;   bb ci cheap                            the always-cheap sweep (docs/agent-brief.md), each gate green = exit 0 and no FAIL
;;   bb ci core                             the release core: coverage, version, api-diff, release-audit, release-check, release-policy
(require '[clojure.edn :as edn] '[clojure.set] '[clojure.string :as str]
         '[babashka.process :as p] '[cheshire.core :as json] '[release.lib :as rl])
(def util #{:init :gen :emit :gates :bench :bench-tasks :bench-doc :throwcost :acceptance :fuzz-native
            :formprint-baseline :formprint-chrome :imagerender-proof
            :version :package :publish :release-notes :release-ops :release-verify :release-policy :ci :site :demo
            ;; D1229's live-Chrome differential is a report that exits 0 on any diff (D1291).
            :chromediff})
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
                         ["an empty diff is not docs-only" (not (docs-only? []))]]]
      (assert ok? label) (println "ok" label))
    (println "ci self-test ok")))

(let [[op & more] *command-line-args*]
  (case op
    "coverage" (coverage)
    "plan" (plan (opts more))
    "verify-plan" (verify-plan (opts more))
    "pr-plan" (pr-plan (opts more))
    "cheap" (cheap)
    "--self-test" (self-test)
    "core" (do (coverage)
                (doseq [cmd [["bb" "version" "--check" (:version (edn/read-string (slurp "version.edn")))]
                             ["bb" "api-diff"] ["bb" "release-audit"] ["bb" "release-check"] ["bb" "release-policy"]]]
                  (apply p/shell cmd)))
    (throw (ex-info "usage: bb ci plan|verify-plan|pr-plan|cheap|coverage|core|--self-test" {}))))
