using System.Text.Json;

static int Fail()
{
    Console.Error.WriteLine("invalid input");
    return 2;
}

string text = Console.In.ReadToEnd();
if (text.Length == 0)
{
    return 0;
}

JsonDocument document;
try
{
    document = JsonDocument.Parse(text);
}
catch (JsonException)
{
    return Fail();
}

using (document)
{
    if (document.RootElement.ValueKind != JsonValueKind.Array)
    {
        return Fail();
    }

    var rows = new List<(string Name, long Score)>();
    foreach (JsonElement item in document.RootElement.EnumerateArray())
    {
        if (item.ValueKind != JsonValueKind.Object)
        {
            return Fail();
        }

        string? name = null;
        long? score = null;
        int count = 0;
        foreach (JsonProperty property in item.EnumerateObject())
        {
            count++;
            if (property.Name == "name")
            {
                if (property.Value.ValueKind != JsonValueKind.String)
                {
                    return Fail();
                }

                name = property.Value.GetString();
            }
            else if (property.Name == "score")
            {
                if (property.Value.ValueKind != JsonValueKind.Number || !property.Value.TryGetInt64(out long value))
                {
                    return Fail();
                }

                score = value;
            }
            else
            {
                return Fail();
            }
        }

        if (count != 2 || name is null || score is null)
        {
            return Fail();
        }

        rows.Add((name, score.Value));
    }

    rows.Sort((a, b) =>
    {
        int byScore = b.Score.CompareTo(a.Score);
        if (byScore != 0)
        {
            return byScore;
        }

        return string.CompareOrdinal(a.Name, b.Name);
    });

    foreach (var row in rows)
    {
        Console.WriteLine($"{row.Name}: {row.Score.ToString(System.Globalization.CultureInfo.InvariantCulture)}");
    }
}

return 0;
