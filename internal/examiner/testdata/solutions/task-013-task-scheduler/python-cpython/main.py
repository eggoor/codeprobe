import heapq
import re
import sys

NAME_RE = re.compile(r'^[A-Za-z0-9_-]+$')
WORKERS_RE = re.compile(r'^workers (\d+)$')
JOB_RE = re.compile(r'^([A-Za-z0-9_-]+) (\d+) \[(.*)\]$')


def fail():
    print("invalid input", file=sys.stderr)
    raise SystemExit(2)


def parse_dep_list(s):
    if s == "":
        return []
    parts = s.split(",")
    deps = []
    for p in parts:
        if not NAME_RE.match(p):
            fail()
        deps.append(p)
    return deps


def main():
    input_text = sys.stdin.read()
    # keep lines exactly; handle final newline
    if input_text == "":
        fail()
    lines = input_text.splitlines()
    if len(lines) == 0:
        fail()

    m = WORKERS_RE.match(lines[0])
    if not m:
        fail()
    workers = int(m.group(1))
    if workers < 1 or workers > 64:
        fail()

    jobs = []
    job_index = {}
    for line in lines[1:]:
        jm = JOB_RE.match(line)
        if not jm:
            fail()
        name = jm.group(1)
        dur_s = jm.group(2)
        deps_s = jm.group(3)
        if not NAME_RE.match(name):
            fail()
        # duration: integer 1..1000000, no leading nonsense (digits only from regex)
        if not dur_s.isdigit():
            fail()
        duration = int(dur_s)
        if duration < 1 or duration > 1000000:
            fail()
        deps = parse_dep_list(deps_s)
        if name in job_index:
            fail()
        job_index[name] = len(jobs)
        jobs.append({"name": name, "duration": duration, "deps": deps})

    # validate deps exist
    names = set(job_index.keys())
    for job in jobs:
        for dep in job["deps"]:
            if dep not in names:
                fail()

    # build graph
    dependents = {job["name"]: [] for job in jobs}
    indeg = {job["name"]: 0 for job in jobs}
    for job in jobs:
        # count unique? deps list may contain duplicates; but problem states format, better treat as dependency.
        # but to be safe, use unique deps for graph
        seen = set()
        unique_deps = []
        for d in job["deps"]:
            if d not in seen:
                seen.add(d)
                unique_deps.append(d)
        job["deps_unique"] = unique_deps

    for job in jobs:
        for dep in job["deps_unique"]:
            dependents[dep].append(job["name"])
            indeg[job["name"]] += 1

    # Kahn's algorithm for topo order / cycle detection
    # initial ready in topo sense: indeg 0
    q = [job["name"] for job in jobs if indeg[job["name"]] == 0]
    # order doesn't matter for Kahn's correctness, but not needed
    q.sort()
    topo = []
    indeg2 = dict(indeg)
    # use heap for determinism not required here, but fine
    heap = list(q)
    heapq.heapify(heap)
    while heap:
        cur = heapq.heappop(heap)
        topo.append(cur)
        # dependents in name order? not necessary
        for nxt in dependents[cur]:
            indeg2[nxt] -= 1
            if indeg2[nxt] == 0:
                heapq.heappush(heap, nxt)

    if len(topo) != len(jobs):
        uncompletable = sorted([job["name"] for job in jobs if job["name"] not in set(topo)])
        print("cycle: " + " ".join(uncompletable))
        raise SystemExit(3)

    # compute longest remaining path
    rp = {}
    for name in reversed(topo):
        best = 0
        for dep_name in dependents[name]:
            if rp[dep_name] > best:
                best = rp[dep_name]
        rp[name] = jobs[job_index[name]]["duration"] + best

    # simulate
    remaining_deps = {job["name"]: len(job["deps_unique"]) for job in jobs}
    ready = []
    for job in jobs:
        if remaining_deps[job["name"]] == 0:
            # priority: (-rp, name)
            heapq.heappush(ready, (-rp[job["name"]], job["name"]))

    free_workers = list(range(1, workers + 1))
    heapq.heapify(free_workers)
    running = []  # (end_time, worker, name)
    results = {}

    def assign(now):
        while ready and free_workers:
            _, name = heapq.heappop(ready)
            worker = heapq.heappop(free_workers)
            end = now + jobs[job_index[name]]["duration"]
            heapq.heappush(running, (end, worker, name))
            results[name] = (now, end, worker)

    assign(0)
    while running:
        now = running[0][0]
        # finish all jobs ending at now
        finished = []
        while running and running[0][0] == now:
            end, worker, name = heapq.heappop(running)
            finished.append(name)
            heapq.heappush(free_workers, worker)
        # free dependencies
        for name in finished:
            for dep_name in dependents[name]:
                remaining_deps[dep_name] -= 1
                if remaining_deps[dep_name] == 0:
                    heapq.heappush(ready, (-rp[dep_name], dep_name))
        assign(now)

    # output
    out = []
    for job in jobs:
        start, end, worker = results[job["name"]]
        out.append((start, worker, end, job["name"]))
    out.sort(key=lambda x: (x[0], x[1]))
    for start, worker, end, name in out:
        print(f"{start} {end} {worker} {name}")
    makespan = max((results[job["name"]][1] for job in jobs), default=0)
    print(f"makespan {makespan}")


if __name__ == "__main__":
    main()
