Our goal is to inspect abilities of different LLMs in modern software development and collect statistics.

There is a ./models dir, each subdir there defines a testee model.

There is also ./tasks dir containing definitions of the task which target model should implement, each task in its own separate .md file.

Agent manually started by user in the repo root become either an **Enhacer** (who improves/fixes testing framework, generates new tasks etc) or an **Examiner** who examines (test) given target (testee) model. Until user implicitly assign such an agent the Enhancer role agent become Examiner. Determined his own role agent immediately prints it. 

Agent assigned an Enhancer role mast read ./ENHANCER.md, that one assigned Examiner - EXAMINER.md.
