using System.Globalization;
using System.Text.RegularExpressions;

return SchedulerApp.Run();

static class SchedulerApp
{
    sealed record Job(string Name, int Duration, List<string> Deps);

    static void Fail()
    {
        Console.Error.WriteLine("invalid input");
        Environment.Exit(2);
    }

    static List<string> ParseDeps(string s)
    {
        var deps = new List<string>();
        if (s.Length == 0)
        {
            return deps;
        }

        string[] parts = s.Split(',');
        foreach (string p in parts)
        {
            if (!Regex.IsMatch(p, "^[A-Za-z0-9_-]+$"))
            {
                Fail();
            }

            deps.Add(p);
        }

        return deps;
    }

    public static int Run()
    {
        string input = Console.In.ReadToEnd();
        if (input.Length == 0)
        {
            Fail();
        }

        var lines = new List<string>();
        int start = 0;
        for (int i = 0; i < input.Length; i++)
        {
            if (input[i] == '\n')
            {
                int len = i - start;
                if (len > 0 && input[start + len - 1] == '\r')
                {
                    len--;
                }

                lines.Add(input.Substring(start, len));
                start = i + 1;
            }
        }

        if (start < input.Length)
        {
            int len = input.Length - start;
            if (len > 0 && input[start + len - 1] == '\r')
            {
                len--;
            }

            lines.Add(input.Substring(start, len));
        }

        if (lines.Count == 0)
        {
            Fail();
        }

        Match wm = Regex.Match(lines[0], "^workers (\\d+)$");
        if (!wm.Success)
        {
            Fail();
        }

        if (!int.TryParse(wm.Groups[1].Value, NumberStyles.None, CultureInfo.InvariantCulture, out int workers))
        {
            Fail();
        }

        if (workers < 1 || workers > 64)
        {
            Fail();
        }

        var jobs = new List<Job>();
        var jobIndex = new Dictionary<string, int>(StringComparer.Ordinal);
        for (int i = 1; i < lines.Count; i++)
        {
            string line = lines[i];
            Match jm = Regex.Match(line, "^([A-Za-z0-9_-]+) (\\d+) \\[(.*)\\]$");
            if (!jm.Success)
            {
                Fail();
            }

            string name = jm.Groups[1].Value;
            string durS = jm.Groups[2].Value;
            string depsS = jm.Groups[3].Value;
            if (!Regex.IsMatch(name, "^[A-Za-z0-9_-]+$"))
            {
                Fail();
            }

            if (!int.TryParse(durS, NumberStyles.None, CultureInfo.InvariantCulture, out int duration))
            {
                Fail();
            }

            if (duration < 1 || duration > 1000000)
            {
                Fail();
            }

            List<string> deps = ParseDeps(depsS);
            if (jobIndex.ContainsKey(name))
            {
                Fail();
            }

            jobIndex[name] = jobs.Count;
            jobs.Add(new Job(name, duration, deps));
        }

        var names = new HashSet<string>(StringComparer.Ordinal);
        foreach (Job job in jobs)
        {
            names.Add(job.Name);
        }

        foreach (Job job in jobs)
        {
            foreach (string dep in job.Deps)
            {
                if (!names.Contains(dep))
                {
                    Fail();
                }
            }
        }

        var dependents = new Dictionary<string, List<string>>(StringComparer.Ordinal);
        var indeg = new Dictionary<string, int>(StringComparer.Ordinal);
        var depsUnique = new Dictionary<string, List<string>>(StringComparer.Ordinal);
        foreach (Job job in jobs)
        {
            dependents[job.Name] = new List<string>();
            indeg[job.Name] = 0;
            depsUnique[job.Name] = new List<string>();
        }

        foreach (Job job in jobs)
        {
            var seen = new HashSet<string>(StringComparer.Ordinal);
            foreach (string dep in job.Deps)
            {
                if (seen.Add(dep))
                {
                    depsUnique[job.Name].Add(dep);
                }
            }
        }

        foreach (Job job in jobs)
        {
            foreach (string dep in depsUnique[job.Name])
            {
                dependents[dep].Add(job.Name);
                indeg[job.Name] += 1;
            }
        }

        // Kahn
        var topo = new List<string>();
        var indeg2 = new Dictionary<string, int>(indeg, StringComparer.Ordinal);
        var q = new PriorityQueue<string, string>(StringComparer.Ordinal);
        foreach (Job job in jobs)
        {
            if (indeg2[job.Name] == 0)
            {
                q.Enqueue(job.Name, job.Name);
            }
        }

        while (q.Count > 0)
        {
            string cur = q.Dequeue();
            topo.Add(cur);
            // iterate dependents in deterministic order for no reason required, but safe
            var nexts = new List<string>(dependents[cur]);
            nexts.Sort(StringComparer.Ordinal);
            foreach (string nxt in nexts)
            {
                indeg2[nxt] -= 1;
                if (indeg2[nxt] == 0)
                {
                    q.Enqueue(nxt, nxt);
                }
            }
        }

        if (topo.Count != jobs.Count)
        {
            var inTopo = new HashSet<string>(topo, StringComparer.Ordinal);
            var bad = new List<string>();
            foreach (Job job in jobs)
            {
                if (!inTopo.Contains(job.Name))
                {
                    bad.Add(job.Name);
                }
            }

            bad.Sort(StringComparer.Ordinal);
            Console.WriteLine("cycle: " + string.Join(" ", bad));
            return 3;
        }

        var rp = new Dictionary<string, long>(StringComparer.Ordinal);
        for (int i = topo.Count - 1; i >= 0; i--)
        {
            string name = topo[i];
            long best = 0;
            foreach (string depName in dependents[name])
            {
                if (rp[depName] > best)
                {
                    best = rp[depName];
                }
            }

            rp[name] = (long)jobs[jobIndex[name]].Duration + best;
        }

        var remainingDeps = new Dictionary<string, int>(StringComparer.Ordinal);
        foreach (Job job in jobs)
        {
            remainingDeps[job.Name] = depsUnique[job.Name].Count;
        }

        var ready = new PriorityQueue<string, (long NegRp, string Name)>(
            Comparer<(long NegRp, string Name)>.Create((a, b) =>
            {
                int c = a.NegRp.CompareTo(b.NegRp);
                if (c != 0)
                {
                    return c;
                }

                return string.CompareOrdinal(a.Name, b.Name);
            }));
        foreach (Job job in jobs)
        {
            if (remainingDeps[job.Name] == 0)
            {
                ready.Enqueue(job.Name, (-rp[job.Name], job.Name));
            }
        }

        var freeWorkers = new PriorityQueue<int, int>();
        for (int w = 1; w <= workers; w++)
        {
            freeWorkers.Enqueue(w, w);
        }

        var running = new PriorityQueue<(int End, int Worker, string Name), (int End, int Worker, string Name)>(
            Comparer<(int End, int Worker, string Name)>.Create((a, b) =>
            {
                int c = a.End.CompareTo(b.End);
                if (c != 0)
                {
                    return c;
                }

                c = a.Worker.CompareTo(b.Worker);
                if (c != 0)
                {
                    return c;
                }

                return string.CompareOrdinal(a.Name, b.Name);
            }));
        var results = new Dictionary<string, (int Start, int End, int Worker)>(StringComparer.Ordinal);

        void Assign(int now)
        {
            while (ready.Count > 0 && freeWorkers.Count > 0)
            {
                string name = ready.Dequeue();
                int worker = freeWorkers.Dequeue();
                int end = now + jobs[jobIndex[name]].Duration;
                running.Enqueue((end, worker, name), (end, worker, name));
                results[name] = (now, end, worker);
            }
        }

        Assign(0);
        while (running.Count > 0)
        {
            int now = running.Peek().End;
            var finished = new List<string>();
            while (running.Count > 0 && running.Peek().End == now)
            {
                var item = running.Dequeue();
                finished.Add(item.Name);
                freeWorkers.Enqueue(item.Worker, item.Worker);
            }

            foreach (string name in finished)
            {
                foreach (string depName in dependents[name])
                {
                    remainingDeps[depName] -= 1;
                    if (remainingDeps[depName] == 0)
                    {
                        ready.Enqueue(depName, (-rp[depName], depName));
                    }
                }
            }

            Assign(now);
        }

        var output = new List<(int Start, int Worker, int End, string Name)>();
        foreach (Job job in jobs)
        {
            var r = results[job.Name];
            output.Add((r.Start, r.Worker, r.End, job.Name));
        }

        output.Sort((a, b) =>
        {
            int c = a.Start.CompareTo(b.Start);
            if (c != 0)
            {
                return c;
            }

            c = a.Worker.CompareTo(b.Worker);
            if (c != 0)
            {
                return c;
            }

            return string.CompareOrdinal(a.Name, b.Name);
        });

        foreach (var item in output)
        {
            Console.WriteLine(item.Start.ToString(CultureInfo.InvariantCulture) + " " + item.End.ToString(CultureInfo.InvariantCulture) + " " + item.Worker.ToString(CultureInfo.InvariantCulture) + " " + item.Name);
        }

        int makespan = 0;
        foreach (Job job in jobs)
        {
            if (results[job.Name].End > makespan)
            {
                makespan = results[job.Name].End;
            }
        }

        Console.WriteLine("makespan " + makespan.ToString(CultureInfo.InvariantCulture));
        return 0;
    }
}
