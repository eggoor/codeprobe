Our goal is to inspect abilities of different LLMs in modern software development and collect statistics.

There is a ./models dir, each subdir there defines a testee model.

There is also ./tasks dir containing definitions of the task which target model should implement, each task in its own separate .md file.

Agent manually started by user in the repo root become either an **Enhancer** (who improves/fixes testing framework, generates new tasks etc) or an **Examiner** who examines (test) given target (testee) model. Until user implicitly assign the agent the Enhancer role agent takes Examiner one. Determined his own role agent immediately prints it. 

Agent assigned an Enhancer role must read ./ENHANCER.md, that one assigned Examiner - EXAMINER.md.

An agent whose prompt explicitly says it is a **Worker** takes the Worker role, which takes precedence over the Examiner default. A Worker implements only its assigned task within the files assigned to it, does not read ENHANCER.md or EXAMINER.md as instructions, does not delegate, and never commits or pushes.
