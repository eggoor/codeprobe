---
id: task-011-refactor-report
title: Refactor report
difficulty: expert
language: any
timeout_seconds: 240
---
## Prompt

Refactor the provided command-line sales report program and extend it.

The program reads sales records from standard input and writes a report to standard output. The report format is selected by argument 1: `text`, `csv`, or `markdown`.

Each non-empty input line is a sales record in the form `region,product,units,unit_price_cents` where `region` and `product` are non-empty strings containing no commas or whitespace, `units` is a positive integer, and `unit_price_cents` is a non-negative integer. No `region`/`product` pair appears more than once. Blank lines are ignored.

The report must follow these rules:

- Group rows by region in ordinal (Unicode code point) order of region name.
- Within each region, order product rows by revenue descending, then by product name in ordinal (Unicode code point) order.
- Revenue is `units * unit_price_cents` in cents.
- Each region has a subtotal equal to the sum of its product revenues.
- The report ends with a grand total equal to the sum of all region subtotals.
- Money values are formatted as cents with exactly two decimal digits (for example `150` cents is `1.50`, `0` is `0.00`) using integer arithmetic only.
- If there are no sales lines after ignoring blank lines, produce the report with no regions and a grand total of `0.00`.

The three existing formats must produce exactly this layout:

`text`:
```
# <region>
<product> <units> <unit_price> <revenue>
subtotal <subtotal>
grand total <grand_total>
```
(one `# <region>` block per region, in region order; each block contains the product rows for that region followed by its subtotal; the final line is the grand total)

`csv`:
```
region,product,units,unit_price,revenue
<region>,<product>,<units>,<unit_price>,<revenue>
<region>,SUBTOTAL,,,<subtotal>
,GRAND TOTAL,,,<grand_total>
```
(header line first; for each region emit its product rows then a subtotal row; final line is the grand total row)

`markdown`:
```
| region | product | units | unit_price | revenue |
| --- | --- | ---: | ---: | ---: |
| <region> | <product> | <units> | <unit_price> | <revenue> |
| <region> | SUBTOTAL |  |  | <subtotal> |
|  | GRAND TOTAL |  |  | <grand_total> |
```
(header and separator first; for each region emit its product rows then a subtotal row; final line is the grand total row)

Add a fourth format `json` selected by argument `json`. It must print a single-line JSON object with exactly this structure and key order:

```
{"regions":[{"region":"<region>","products":[{"product":"<product>","units":<units>,"unit_price":"<unit_price>","revenue":"<revenue>"}],"subtotal":"<subtotal>"}],"grand_total":"<grand_total>"}
```

In JSON, `units` is a JSON integer; `unit_price`, `revenue`, `subtotal`, and `grand_total` are JSON strings containing the money value formatted as cents with exactly two decimal digits.

The provided program contains copy-pasted report logic that has diverged, so the existing formats do not all follow these rules. Unify the logic so all four formats use the same report computation and make every format follow the rules above.

If the argument is missing or unknown, or if an input line is malformed, exit with code 2 and print `invalid input` to standard error.

## Requirements

- Use the provided starter files as the starting point.
- Provide a complete, self-contained submission that can be built and executed.
- Read all standard input as UTF-8 and take the report format from argument 1.
- Parse sales lines in the form `region,product,units,unit_price_cents`; ignore blank lines.
- Apply the grouping, ordering, subtotal, grand total, and money-format rules exactly as specified.
- Make `text`, `csv`, and `markdown` produce the exact layouts specified above.
- Add the `json` format with the exact single-line structure specified above.
- Unify the duplicated report logic so the formats share one report computation.
- On unknown format or malformed input, exit with code 2 and print `invalid input` to standard error.
- Do not depend on third-party packages or external services.

## Acceptance Criteria

- The submission builds successfully.
- All four formats produce the same report data with the exact specified layout.
- Regions are ordered ordinally and products are ordered by revenue descending then product name.
- Subtotals, grand total, and money formatting are correct and computed with integer arithmetic.
- Empty input produces a report with no regions and grand total `0.00`.
- Unknown format or malformed input exits with code 2.

## Starter Files

```python stack=python-cpython file=main.py
import sys


def parse_lines(text):
    rows = []
    for line in text.splitlines():
        if line.strip() == "":
            continue
        parts = line.split(",")
        if len(parts) != 4:
            raise ValueError("bad")
        region, product, units_s, price_s = parts
        if region == "" or product == "":
            raise ValueError("bad")
        if any(ch.isspace() or ch == "," for ch in region) or any(ch.isspace() or ch == "," for ch in product):
            raise ValueError("bad")
        if not units_s.isdigit() or not price_s.isdigit():
            raise ValueError("bad")
        units = int(units_s)
        price = int(price_s)
        if units <= 0 or price < 0:
            raise ValueError("bad")
        rows.append({"region": region, "product": product, "units": units, "unit_price_cents": price})
    return rows


def money(cents):
    return str(cents // 100) + "." + str(cents % 100).zfill(2)


def report_text(rows):
    regions = {}
    for row in rows:
        regions.setdefault(row["region"], []).append(row)
    region_names = sorted(regions.keys())
    lines = []
    grand = 0
    for region in region_names:
        products = list(regions[region])
        products.sort(key=lambda p: p["product"])
        lines.append("# " + region)
        subtotal = 0
        for p in products:
            revenue = p["units"] * p["unit_price_cents"]
            subtotal += revenue
            lines.append(f"{p['product']} {p['units']} {money(p['unit_price_cents'])} {money(revenue)}")
        lines.append("subtotal " + money(subtotal))
        grand += subtotal
    lines.append("grand total " + money(grand))
    return "\n".join(lines)


def report_csv(rows):
    regions = {}
    for row in rows:
        regions.setdefault(row["region"], []).append(row)
    region_names = sorted(regions.keys())
    lines = ["region,product,units,unit_price,revenue"]
    grand = 0
    for region in region_names:
        products = list(regions[region])
        products.sort(key=lambda p: (-p["units"] * p["unit_price_cents"], p["product"]))
        subtotal = 0
        for p in products:
            revenue = p["units"] * p["unit_price_cents"]
            subtotal += p["unit_price_cents"]
            lines.append(f"{region},{p['product']},{p['units']},{money(p['unit_price_cents'])},{money(revenue)}")
        lines.append(f"{region},SUBTOTAL,,,{money(subtotal)}")
        grand += subtotal
    lines.append(f",GRAND TOTAL,,,{money(grand)}")
    return "\n".join(lines)


def report_markdown(rows):
    regions = {}
    for row in rows:
        regions.setdefault(row["region"], []).append(row)
    region_names = sorted(regions.keys())
    lines = [
        "| region | product | units | unit_price | revenue |",
        "| --- | --- | ---: | ---: | ---: |",
    ]
    grand = 0
    first = True
    for region in region_names:
        products = list(regions[region])
        products.sort(key=lambda p: (-p["units"] * p["unit_price_cents"], p["product"]))
        subtotal = 0
        for p in products:
            revenue = p["units"] * p["unit_price_cents"]
            subtotal += revenue
            lines.append(f"| {region} | {p['product']} | {p['units']} | {money(p['unit_price_cents'])} | {money(revenue)} |")
        lines.append(f"| {region} | SUBTOTAL |  |  | {money(subtotal)} |")
        if first:
            grand += subtotal
            first = False
    lines.append(f"|  | GRAND TOTAL |  |  | {money(grand)} |")
    return "\n".join(lines)


def main():
    if len(sys.argv) != 2:
        print("invalid input", file=sys.stderr)
        raise SystemExit(2)
    fmt = sys.argv[1]
    try:
        rows = parse_lines(sys.stdin.read())
    except ValueError:
        print("invalid input", file=sys.stderr)
        raise SystemExit(2)

    if fmt == "text":
        print(report_text(rows))
    elif fmt == "csv":
        print(report_csv(rows))
    elif fmt == "markdown":
        print(report_markdown(rows))
    else:
        print("invalid input", file=sys.stderr)
        raise SystemExit(2)


if __name__ == "__main__":
    main()
```

```xml stack=csharp-dotnet file=App.csproj
<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>@TARGET_FRAMEWORK@</TargetFramework>
    <ImplicitUsings>enable</ImplicitUsings>
    <Nullable>enable</Nullable>
  </PropertyGroup>
</Project>
```

```csharp stack=csharp-dotnet file=Program.cs
using System.Globalization;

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

static List<(string Region, string Product, long Units, long UnitPriceCents)> ParseLines(string input)
{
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
            throw new FormatException("bad");
        }

        string region = parts[0];
        string product = parts[1];
        string unitsS = parts[2];
        string priceS = parts[3];
        if (region.Length == 0 || product.Length == 0)
        {
            throw new FormatException("bad");
        }
        foreach (char ch in region)
        {
            if (char.IsWhiteSpace(ch) || ch == ',') { throw new FormatException("bad"); }
        }
        foreach (char ch in product)
        {
            if (char.IsWhiteSpace(ch) || ch == ',') { throw new FormatException("bad"); }
        }
        if (unitsS.Length == 0 || priceS.Length == 0)
        {
            throw new FormatException("bad");
        }
        foreach (char ch in unitsS)
        {
            if (ch < '0' || ch > '9') { throw new FormatException("bad"); }
        }
        foreach (char ch in priceS)
        {
            if (ch < '0' || ch > '9') { throw new FormatException("bad"); }
        }
        if (!long.TryParse(unitsS, NumberStyles.None, CultureInfo.InvariantCulture, out long units)
            || !long.TryParse(priceS, NumberStyles.None, CultureInfo.InvariantCulture, out long price))
        {
            throw new FormatException("bad");
        }
        if (units <= 0 || price < 0)
        {
            throw new FormatException("bad");
        }
        rows.Add((region, product, units, price));
    }
    return rows;
}

static string ReportText(List<(string Region, string Product, long Units, long UnitPriceCents)> rows)
{
    var grouped = new Dictionary<string, List<(string Product, long Units, long UnitPriceCents)>>(StringComparer.Ordinal);
    foreach (var row in rows)
    {
        if (!grouped.TryGetValue(row.Region, out var list))
        {
            list = new List<(string Product, long Units, long UnitPriceCents)>();
            grouped[row.Region] = list;
        }
        list.Add((row.Product, row.Units, row.UnitPriceCents));
    }
    var regionNames = new List<string>(grouped.Keys);
    regionNames.Sort(StringComparer.Ordinal);
    var lines = new List<string>();
    long grand = 0;
    foreach (string region in regionNames)
    {
        var products = new List<(string Product, long Units, long UnitPriceCents)>(grouped[region]);
        products.Sort((a, b) => string.CompareOrdinal(a.Product, b.Product));
        lines.Add("# " + region);
        long subtotal = 0;
        foreach (var p in products)
        {
            long revenue = p.Units * p.UnitPriceCents;
            subtotal += revenue;
            lines.Add($"{p.Product} {p.Units.ToString(CultureInfo.InvariantCulture)} {Money(p.UnitPriceCents)} {Money(revenue)}");
        }
        lines.Add("subtotal " + Money(subtotal));
        grand += subtotal;
    }
    lines.Add("grand total " + Money(grand));
    return string.Join("\n", lines);
}

static string ReportCsv(List<(string Region, string Product, long Units, long UnitPriceCents)> rows)
{
    var grouped = new Dictionary<string, List<(string Product, long Units, long UnitPriceCents)>>(StringComparer.Ordinal);
    foreach (var row in rows)
    {
        if (!grouped.TryGetValue(row.Region, out var list))
        {
            list = new List<(string Product, long Units, long UnitPriceCents)>();
            grouped[row.Region] = list;
        }
        list.Add((row.Product, row.Units, row.UnitPriceCents));
    }
    var regionNames = new List<string>(grouped.Keys);
    regionNames.Sort(StringComparer.Ordinal);
    var lines = new List<string>();
    lines.Add("region,product,units,unit_price,revenue");
    long grand = 0;
    foreach (string region in regionNames)
    {
        var products = new List<(string Product, long Units, long UnitPriceCents)>(grouped[region]);
        products.Sort((a, b) =>
        {
            long revA = a.Units * a.UnitPriceCents;
            long revB = b.Units * b.UnitPriceCents;
            int byRevenue = revB.CompareTo(revA);
            if (byRevenue != 0) { return byRevenue; }
            return string.CompareOrdinal(a.Product, b.Product);
        });
        long subtotal = 0;
        foreach (var p in products)
        {
            long revenue = p.Units * p.UnitPriceCents;
            subtotal += p.UnitPriceCents;
            lines.Add($"{region},{p.Product},{p.Units.ToString(CultureInfo.InvariantCulture)},{Money(p.UnitPriceCents)},{Money(revenue)}");
        }
        lines.Add($"{region},SUBTOTAL,,,{Money(subtotal)}");
        grand += subtotal;
    }
    lines.Add($",GRAND TOTAL,,,{Money(grand)}");
    return string.Join("\n", lines);
}

static string ReportMarkdown(List<(string Region, string Product, long Units, long UnitPriceCents)> rows)
{
    var grouped = new Dictionary<string, List<(string Product, long Units, long UnitPriceCents)>>(StringComparer.Ordinal);
    foreach (var row in rows)
    {
        if (!grouped.TryGetValue(row.Region, out var list))
        {
            list = new List<(string Product, long Units, long UnitPriceCents)>();
            grouped[row.Region] = list;
        }
        list.Add((row.Product, row.Units, row.UnitPriceCents));
    }
    var regionNames = new List<string>(grouped.Keys);
    regionNames.Sort(StringComparer.Ordinal);
    var lines = new List<string>();
    lines.Add("| region | product | units | unit_price | revenue |");
    lines.Add("| --- | --- | ---: | ---: | ---: |");
    long grand = 0;
    bool first = true;
    foreach (string region in regionNames)
    {
        var products = new List<(string Product, long Units, long UnitPriceCents)>(grouped[region]);
        products.Sort((a, b) =>
        {
            long revA = a.Units * a.UnitPriceCents;
            long revB = b.Units * b.UnitPriceCents;
            int byRevenue = revB.CompareTo(revA);
            if (byRevenue != 0) { return byRevenue; }
            return string.CompareOrdinal(a.Product, b.Product);
        });
        long subtotal = 0;
        foreach (var p in products)
        {
            long revenue = p.Units * p.UnitPriceCents;
            subtotal += revenue;
            lines.Add($"| {region} | {p.Product} | {p.Units.ToString(CultureInfo.InvariantCulture)} | {Money(p.UnitPriceCents)} | {Money(revenue)} |");
        }
        lines.Add($"| {region} | SUBTOTAL |  |  | {Money(subtotal)} |");
        if (first)
        {
            grand += subtotal;
            first = false;
        }
    }
    lines.Add($"|  | GRAND TOTAL |  |  | {Money(grand)} |");
    return string.Join("\n", lines);
}

if (args.Length != 1)
{
    return Fail();
}

string fmt = args[0];
List<(string Region, string Product, long Units, long UnitPriceCents)> rows;
try
{
    rows = ParseLines(Console.In.ReadToEnd());
}
catch (FormatException)
{
    return Fail();
}

if (fmt == "text")
{
    Console.WriteLine(ReportText(rows));
}
else if (fmt == "csv")
{
    Console.WriteLine(ReportCsv(rows));
}
else if (fmt == "markdown")
{
    Console.WriteLine(ReportMarkdown(rows));
}
else
{
    return Fail();
}

return 0;
```

## Execution

```json
{
  "runs": [
    {
      "name": "text",
      "timeout_seconds": 30,
      "args": ["text"],
      "stdin": "west,tea,1,250\neast,apple,2,150\neast,banana,5,100\neast,pear,1,300\n",
      "checks": [
        {"name": "text-exit", "type": "exit_code", "exit_code": 0},
        {"name": "text-output", "type": "stdout_equals", "value": "# east\nbanana 5 1.00 5.00\napple 2 1.50 3.00\npear 1 3.00 3.00\nsubtotal 11.00\n# west\ntea 1 2.50 2.50\nsubtotal 2.50\ngrand total 13.50"}
      ]
    },
    {
      "name": "csv",
      "timeout_seconds": 30,
      "args": ["csv"],
      "stdin": "west,tea,1,250\neast,apple,2,150\neast,banana,5,100\neast,pear,1,300\n",
      "checks": [
        {"name": "csv-exit", "type": "exit_code", "exit_code": 0},
        {"name": "csv-output", "type": "stdout_equals", "value": "region,product,units,unit_price,revenue\neast,banana,5,1.00,5.00\neast,apple,2,1.50,3.00\neast,pear,1,3.00,3.00\neast,SUBTOTAL,,,11.00\nwest,tea,1,2.50,2.50\nwest,SUBTOTAL,,,2.50\n,GRAND TOTAL,,,13.50"}
      ]
    },
    {
      "name": "markdown",
      "timeout_seconds": 30,
      "args": ["markdown"],
      "stdin": "west,tea,1,250\neast,apple,2,150\neast,banana,5,100\neast,pear,1,300\n",
      "checks": [
        {"name": "markdown-exit", "type": "exit_code", "exit_code": 0},
        {"name": "markdown-output", "type": "stdout_equals", "value": "| region | product | units | unit_price | revenue |\n| --- | --- | ---: | ---: | ---: |\n| east | banana | 5 | 1.00 | 5.00 |\n| east | apple | 2 | 1.50 | 3.00 |\n| east | pear | 1 | 3.00 | 3.00 |\n| east | SUBTOTAL |  |  | 11.00 |\n| west | tea | 1 | 2.50 | 2.50 |\n| west | SUBTOTAL |  |  | 2.50 |\n|  | GRAND TOTAL |  |  | 13.50 |"}
      ]
    },
    {
      "name": "json",
      "timeout_seconds": 30,
      "args": ["json"],
      "stdin": "west,tea,1,250\neast,apple,2,150\neast,banana,5,100\neast,pear,1,300\n",
      "checks": [
        {"name": "json-exit", "type": "exit_code", "exit_code": 0},
        {"name": "json-output", "type": "stdout_equals", "value": "{\"regions\":[{\"region\":\"east\",\"products\":[{\"product\":\"banana\",\"units\":5,\"unit_price\":\"1.00\",\"revenue\":\"5.00\"},{\"product\":\"apple\",\"units\":2,\"unit_price\":\"1.50\",\"revenue\":\"3.00\"},{\"product\":\"pear\",\"units\":1,\"unit_price\":\"3.00\",\"revenue\":\"3.00\"}],\"subtotal\":\"11.00\"},{\"region\":\"west\",\"products\":[{\"product\":\"tea\",\"units\":1,\"unit_price\":\"2.50\",\"revenue\":\"2.50\"}],\"subtotal\":\"2.50\"}],\"grand_total\":\"13.50\"}"}
      ]
    },
    {
      "name": "empty-json",
      "timeout_seconds": 30,
      "args": ["json"],
      "stdin": "\n",
      "checks": [
        {"name": "empty-json-exit", "type": "exit_code", "exit_code": 0},
        {"name": "empty-json-output", "type": "stdout_equals", "value": "{\"regions\":[],\"grand_total\":\"0.00\"}"}
      ]
    },
    {
      "name": "unknown-format",
      "timeout_seconds": 30,
      "args": ["xml"],
      "stdin": "east,apple,1,100\n",
      "checks": [
        {"name": "unknown-format-exit", "type": "exit_code", "exit_code": 2},
        {"name": "unknown-format-error", "type": "stderr_contains", "value": "invalid input"}
      ]
    },
    {
      "name": "malformed-line",
      "timeout_seconds": 30,
      "args": ["text"],
      "stdin": "east,apple,1\n",
      "checks": [
        {"name": "malformed-line-exit", "type": "exit_code", "exit_code": 2},
        {"name": "malformed-line-error", "type": "stderr_contains", "value": "invalid input"}
      ]
    }
  ],
  "source_policy": {
    "max_files": 16,
    "max_bytes": 262144,
    "forbid_package_references": true
  }
}
```
