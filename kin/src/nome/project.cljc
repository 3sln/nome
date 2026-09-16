(ns nome.project
  "This project, described to kin.

  kin is a library: it has no command-line tool and no config file, so the
  thing that says `these are my vocabularies and these are my targets` is
  ordinary Clojure. Three lines are the whole of it.

  `kin.lang` IS NAMED ONCE and answers for four languages. It declares two
  maps under that one namespace -- three targets in its own and Go in the one
  beside it -- and `load-vocabulary` splices both. A source requiring
  `kin.lang` gets Rust, Java and C# from the first and Go from the second
  without its `ns` form saying anything about either."
  (:require [kin.project :as kp]
            [nome.targets :as targets]))

(def project
  (delay (kp/load-project {:vocabularies '[nome.lang kin.lang]
                           :targets targets/targets
                           :target-order [:rust :go :java :csharp]})))
