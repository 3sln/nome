(require '[babashka.pods :as pods])
(pods/load-pod (System/getenv "NOME_POD"))
(require '[pod.nome :as nome])

(let [engine (nome/engine (nome/config))
      medium (nome/medium (* 794 64) (* 1123 64) (* 1123 64) 0 0)
      hex (nome/render engine (slurp "invoice.html") medium)
      bytes (byte-array
             (map #(unchecked-byte (Integer/parseInt (apply str %) 16))
                  (partition 2 hex)))]
  (with-open [out (java.io.FileOutputStream. "out.pdf")]
    (.write out bytes)))
