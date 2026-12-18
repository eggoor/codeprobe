using System.Globalization;
using System.Text;

static int Fail()
{
    Console.Error.WriteLine("invalid input");
    return 2;
}

static string Money(long cents)
{
    long abs = Math.Abs(cents);
    string s = (abs / 100).ToString(CultureInfo.InvariantCulture) + "." + (abs % 100).ToString("00", CultureInfo.InvariantCulture);
    return cents < 0 ? "-" + s : s;
}

static string JsonString(string value)
{
    var sb = new StringBuilder();
    sb.Append('"');
    foreach (char ch in value)
    {
        if (ch == '"' || ch == '\\')
        {
            sb.Append('\\');
            sb.Append(ch);
        }
        else if (ch < 0x20)
        {
            sb.Append("\\u");
            sb.Append(((int)ch).ToString("x4", CultureInfo.InvariantCulture));
        }
        else
        {
            sb.Append(ch);
        }
    }
    sb.Append('"');
    return sb.ToString();
}

if (args.Length != 1)
{
    return Fail();
}

string fmt = args[0];
string input = Console.In.ReadToEnd();
var rows = new List<(string Region, string Product, long Units, long UnitPriceCents)>();

foreach (string rawLine in input.Split('\n'))
{
    string line = rawLine.EndsWith("\r", StringComparison.Ordinal) ? rawLine[..^1] : rawLine;
    if (line.Trim().Length == 0)
    {
        continue;
    }

    string[] parts = line.Split(',');
    if (parts.Length != 4)
    {
        return Fail();
    }

    string region = parts[0];
    string product = parts[1];
    string unitsS = parts[2];
    string priceS = parts[3];

    if (region.Length == 0 || product.Length == 0)
    {
        return Fail();
    }

    bool bad = false;
    foreach (char ch in region)
    {
        if (char.IsWhiteSpace(ch) || ch == ',') { bad = true; break; }
    }
    foreach (char ch in product)
    {
        if (char.IsWhiteSpace(ch) || ch == ',') { bad = true; break; }
    }
    if (bad)
    {
        return Fail();
    }

    if (unitsS.Length == 0 || priceS.Length == 0)
    {
        return Fail();
    }

    foreach (char ch in unitsS)
    {
        if (ch < '0' || ch > '9') { return Fail(); }
    }
    foreach (char ch in priceS)
    {
        if (ch < '0' || ch > '9') { return Fail(); }
    }

    if (!long.TryParse(unitsS, NumberStyles.None, CultureInfo.InvariantCulture, out long units)
        || !long.TryParse(priceS, NumberStyles.None, CultureInfo.InvariantCulture, out long price))
    {
        return Fail();
    }

    if (units <= 0 || price < 0)
    {
        return Fail();
    }

    rows.Add((region, product, units, price));
}

var grouped = new Dictionary<string, List<(string Product, long Units, long UnitPriceCents, long Revenue)>>(StringComparer.Ordinal);
foreach (var row in rows)
{
    if (!grouped.TryGetValue(row.Region, out var list))
    {
        list = new List<(string Product, long Units, long UnitPriceCents, long Revenue)>();
        grouped[row.Region] = list;
    }
    long revenue = row.Units * row.UnitPriceCents;
    list.Add((row.Product, row.Units, row.UnitPriceCents, revenue));
}

var regionNames = new List<string>(grouped.Keys);
regionNames.Sort(StringComparer.Ordinal);

var reportRegions = new List<(string Region, List<(string Product, long Units, long UnitPriceCents, long Revenue)> Products, long Subtotal)>();
long grand = 0;
foreach (string region in regionNames)
{
    var products = grouped[region];
    products.Sort((a, b) =>
    {
        int byRevenue = b.Revenue.CompareTo(a.Revenue);
        if (byRevenue != 0)
        {
            return byRevenue;
        }
        return string.CompareOrdinal(a.Product, b.Product);
    });
    long subtotal = 0;
    foreach (var p in products)
    {
        subtotal += p.Revenue;
    }
    grand += subtotal;
    reportRegions.Add((region, products, subtotal));
}

if (fmt == "text")
{
    var lines = new List<string>();
    foreach (var region in reportRegions)
    {
        lines.Add("# " + region.Region);
        foreach (var p in region.Products)
        {
            lines.Add($"{p.Product} {p.Units.ToString(CultureInfo.InvariantCulture)} {Money(p.UnitPriceCents)} {Money(p.Revenue)}");
        }
        lines.Add("subtotal " + Money(region.Subtotal));
    }
    lines.Add("grand total " + Money(grand));
    Console.WriteLine(string.Join("\n", lines));
}
else if (fmt == "csv")
{
    var lines = new List<string>();
    lines.Add("region,product,units,unit_price,revenue");
    foreach (var region in reportRegions)
    {
        foreach (var p in region.Products)
        {
            lines.Add($"{region.Region},{p.Product},{p.Units.ToString(CultureInfo.InvariantCulture)},{Money(p.UnitPriceCents)},{Money(p.Revenue)}");
        }
        lines.Add($"{region.Region},SUBTOTAL,,,{Money(region.Subtotal)}");
    }
    lines.Add($",GRAND TOTAL,,,{Money(grand)}");
    Console.WriteLine(string.Join("\n", lines));
}
else if (fmt == "markdown")
{
    var lines = new List<string>();
    lines.Add("| region | product | units | unit_price | revenue |");
    lines.Add("| --- | --- | ---: | ---: | ---: |");
    foreach (var region in reportRegions)
    {
        foreach (var p in region.Products)
        {
            lines.Add($"| {region.Region} | {p.Product} | {p.Units.ToString(CultureInfo.InvariantCulture)} | {Money(p.UnitPriceCents)} | {Money(p.Revenue)} |");
        }
        lines.Add($"| {region.Region} | SUBTOTAL |  |  | {Money(region.Subtotal)} |");
    }
    lines.Add($"|  | GRAND TOTAL |  |  | {Money(grand)} |");
    Console.WriteLine(string.Join("\n", lines));
}
else if (fmt == "json")
{
    var sb = new StringBuilder();
    sb.Append("{\"regions\":[");
    for (int i = 0; i < reportRegions.Count; i++)
    {
        if (i > 0) sb.Append(',');
        var region = reportRegions[i];
        sb.Append("{\"region\":");
        sb.Append(JsonString(region.Region));
        sb.Append(",\"products\":[");
        for (int j = 0; j < region.Products.Count; j++)
        {
            if (j > 0) sb.Append(',');
            var p = region.Products[j];
            sb.Append("{\"product\":");
            sb.Append(JsonString(p.Product));
            sb.Append(",\"units\":");
            sb.Append(p.Units.ToString(CultureInfo.InvariantCulture));
            sb.Append(",\"unit_price\":\"");
            sb.Append(Money(p.UnitPriceCents));
            sb.Append("\",\"revenue\":\"");
            sb.Append(Money(p.Revenue));
            sb.Append("\"}");
        }
        sb.Append("],\"subtotal\":\"");
        sb.Append(Money(region.Subtotal));
        sb.Append("\"}");
    }
    sb.Append("],\"grand_total\":\"");
    sb.Append(Money(grand));
    sb.Append("\"}");
    Console.WriteLine(sb.ToString());
}
else
{
    return Fail();
}

return 0;
