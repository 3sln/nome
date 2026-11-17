#!/usr/bin/env bb
;; Conservative adaptation of emon's gate map: every source change requests
;; every runnable gate. Frozen-baseline/Chrome recorders require explicit inputs. No guessed dependency can silently omit a check.
(require '[clojure.edn :as edn] '[clojure.set] '[clojure.string :as str]
         '[babashka.process :as p] '[cheshire.core :as json])
(def util #{:init :gen :emit :gates :bench :bench-tasks :bench-doc :throwcost :acceptance :fuzz-native
            :formprint-baseline :formprint-chrome :imagerender-proof
            :version :package :publish :release-notes :release-ops :release-verify :release-policy :ci
            ;; D1229's live-Chrome differential is a report that exits 0 on any diff (D1291).
            :chromediff})
(defn tasks [] (-> (edn/read-string (slurp "bb.edn")) :tasks keys (->> (map (comp keyword name))) set (clojure.set/difference util)))
(defn config [] (edn/read-string (slurp "ci/gate-map.edn")))
(defn coverage []
  (let [listed (set (map keyword (:gates (config)))) actual (tasks)]
    (assert (= actual listed) (str "stale ci/gate-map.edn: missing " (clojure.set/difference actual listed) " extra " (clojure.set/difference listed actual)))
    (assert (= ["--check"] (get-in (config) [:arguments "docs"])) "docs gate must run --check")
    (println "ok CI map covers" (count actual) "gates; unknown paths request all gates")))
(defn plan []
  (println (json/generate-string {:include (mapv (fn [g] {:gate g :args (str/join " " (get-in (config) [:arguments g] []))}) (:gates (config)))})))
(let [[op & more] *command-line-args*]
  (case op
    "coverage" (coverage)
    "plan" (plan)
    "core" (do (coverage)
                (doseq [cmd [["bb" "version" "--check" (:version (edn/read-string (slurp "version.edn")))]
                             ["bb" "api-diff"] ["bb" "release-audit"] ["bb" "release-check"] ["bb" "release-policy"]]]
                  (apply p/shell cmd)))
    (throw (ex-info "usage: bb ci plan|coverage|core" {}))))
