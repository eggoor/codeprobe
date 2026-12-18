using System.Globalization;

static int Fail()
{
    Console.Error.WriteLine("invalid input");
    return 2;
}

var intervals = new List<(long Start, long End)>();
string? line;
while ((line = Console.In.ReadLine()) != null)
{
    if (string.IsNullOrWhiteSpace(line))
    {
        continue;
    }

    string[] parts = line.Split(' ');
    if (parts.Length != 2)
    {
        return Fail();
    }

    if (!long.TryParse(parts[0], NumberStyles.Integer, CultureInfo.InvariantCulture, out long start)
        || !long.TryParse(parts[1], NumberStyles.Integer, CultureInfo.InvariantCulture, out long end))
    {
        return Fail();
    }

    if (start > end)
    {
        return Fail();
    }

    intervals.Add((start, end));
}

intervals.Sort((a, b) =>
{
    int byStart = a.Start.CompareTo(b.Start);
    if (byStart != 0)
    {
        return byStart;
    }

    return a.End.CompareTo(b.End);
});

var merged = new List<(long Start, long End)>();
foreach (var interval in intervals)
{
    if (merged.Count == 0 || interval.Start > merged[merged.Count - 1].End)
    {
        merged.Add(interval);
    }
    else if (interval.End > merged[merged.Count - 1].End)
    {
        var last = merged[merged.Count - 1];
        merged[merged.Count - 1] = (last.Start, interval.End);
    }
}

foreach (var interval in merged)
{
    Console.WriteLine($"{interval.Start.ToString(CultureInfo.InvariantCulture)} {interval.End.ToString(CultureInfo.InvariantCulture)}");
}

return 0;
