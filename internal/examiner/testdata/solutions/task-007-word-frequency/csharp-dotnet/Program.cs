using System.Text;

string text = Console.In.ReadToEnd();
var counts = new Dictionary<string, int>(StringComparer.Ordinal);
var word = new StringBuilder();

void Flush()
{
    if (word.Length == 0)
    {
        return;
    }

    string token = word.ToString();
    if (counts.TryGetValue(token, out int count))
    {
        counts[token] = count + 1;
    }
    else
    {
        counts[token] = 1;
    }

    word.Clear();
}

foreach (char ch in text)
{
    bool isAsciiLetter = (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z');
    bool isAsciiDigit = ch >= '0' && ch <= '9';
    if (isAsciiLetter || isAsciiDigit || ch == '\'')
    {
        word.Append(char.ToLowerInvariant(ch));
    }
    else
    {
        Flush();
    }
}

Flush();

var items = counts.ToList();
items.Sort((a, b) =>
{
    int byCount = b.Value.CompareTo(a.Value);
    if (byCount != 0)
    {
        return byCount;
    }

    return string.CompareOrdinal(a.Key, b.Key);
});

foreach (var item in items)
{
    Console.WriteLine($"{item.Key} {item.Value}");
}
