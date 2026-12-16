(require '[babashka.pods :as pods]
         '[clojure.java.io :as io]
         '[clojure.string :as str])
(pods/load-pod (System/getenv "NOME_POD"))
(require '[pod.nome :as nome])

(defn row-html [line]
  (str "<tr>"
       (apply str (for [value (str/split line #"\t" -1)]
                    (str "<td>" (str/escape value {\& "&amp;" \< "&lt;" \> "&gt;"}) "</td>")))
       "</tr>\n"))

(defn apply-ledger [engine doc driver element head tail]
  (let [cursor (try (io/reader "ledger.tsv" :encoding "UTF-8")
                    (catch Exception e
                      (nome/generator-failed doc element "opening" (ex-message e))))]
    (with-open [rows cursor]
      (when-not (.readLine rows)
        (nome/generator-failed doc element "opening" "missing ledger header"))
      (loop [want (nome/generator-open engine doc element head tail "")
             chunk-number 0]
        (let [chunk (try (apply str (map row-html (take (max want 1) (line-seq rows))))
                         (catch Exception e
                           (nome/generator-failed doc element chunk-number (ex-message e))))]
          (when (seq chunk)
            (recur (nome/generator-chunk engine doc element chunk) (inc chunk-number))))))
    (nome/generator-apply driver doc element)))

(let [[head tail] (str/split (slurp "frame.html") #"<!--rows-->" 2)
      config (nome/config)
      _ (nome/config-generator config "x-ledger" "ledger@1")
      engine (nome/engine config)
      doc (nome/parse engine (slurp "index.html"))
      driver (nome/driver engine doc)]
  (try
    (loop []
      (let [element (nome/driver-next driver doc)]
        (when-not (neg? element)
          (apply-ledger engine doc driver element head tail)
          (recur))))
    (finally (nome/driver-drop driver)))
  (nome/settle engine doc)
  (nome/resolve engine doc)
  (let [projection (nome/project engine doc (nome/medium (* 794 64) (* 1123 64) (* 1123 64) 0 0))
        pdf (nome/emit engine projection doc)]
    (with-open [out (io/output-stream "out.pdf")]
      (.write out (byte-array (map #(unchecked-byte (Integer/parseInt (apply str %) 16))
                                   (partition 2 pdf)))))))
