---
id: task-010-extend-inventory
title: Extend inventory
difficulty: hard
language: any
timeout_seconds: 180
---
## Prompt

Extend the provided three-file command-line inventory program (entry point, inventory store, command parser).

The program reads commands from standard input, one per line. Blank lines are ignored. It currently supports:

- `add <sku> <qty>`: add a positive integer quantity to the available stock for `sku`.
- `remove <sku> <qty>`: remove a positive integer quantity from the available stock for `sku`. If the available quantity is less than `qty`, print `insufficient <sku>` to standard output and change nothing.
- `show`: print one line per SKU with non-zero stock as `sku qty`, in ordinal (Unicode code point) order of `sku`.

Add these commands:

- `reserve <id> <sku> <qty>`: move a positive integer quantity from available stock to an active reservation. If the available quantity is less than `qty`, print `insufficient <sku>` to standard output and change nothing. If `id` is already an active reservation id, print `duplicate <id>` to standard output and change nothing.
- `release <id>`: return the full quantity of an active reservation to available stock and make the reservation inactive. If `id` is not an active reservation id, print `unknown <id>` to standard output and change nothing.
- `commit <id>`: consume the full quantity of an active reservation (remove it from reserved stock) and make the reservation inactive. If `id` is not an active reservation id, print `unknown <id>` to standard output and change nothing.

After this change, `show` must print one line per SKU where available or reserved is non-zero as `sku available reserved`, in ordinal (Unicode code point) order of `sku`.

Existing behavior otherwise stays the same.

A malformed command (unknown command word, wrong number of fields, or a quantity that is not a positive integer) stops the program at once: exit with code 2 and print `invalid input` to standard error. Output produced before the malformed command remains on standard output.

## Requirements

- Use the provided starter files as the starting point and extend them.
- Provide a complete, self-contained submission that can be built and executed.
- Read all standard input as UTF-8.
- Ignore blank lines.
- Keep `add` and `remove` behavior for available stock, including the `insufficient <sku>` message.
- Implement `reserve`, `release`, and `commit` with the active-id rules described above.
- After extension, `show` prints `sku available reserved` for every SKU where either number is non-zero, in ordinal order of SKU.
- Treat quantities as positive integers; zero, negative, and non-integer quantities are malformed.
- On a malformed command, exit with code 2 and print `invalid input` to standard error; keep any output produced before that command.
- Do not depend on third-party packages or external services.

## Acceptance Criteria

- The submission builds successfully.
- `add`, `remove`, and `show` work with the extended `show` format.
- `reserve` moves stock from available to reserved and enforces insufficient and duplicate-id rules.
- `release` returns reserved stock to available.
- `commit` consumes reserved stock.
- A released or committed id can be reused.
- Malformed commands exit with code 2 and preserve earlier output.

## Starter Files

```python stack=python-cpython file=main.py
import sys

from commands import parse_command
from inventory import Inventory


def main():
    inv = Inventory()
    for line in sys.stdin:
        line = line.rstrip("\n").rstrip("\r")
        if line.strip() == "":
            continue
        try:
            cmd = parse_command(line)
        except ValueError:
            print("invalid input", file=sys.stderr)
            raise SystemExit(2)
        if cmd[0] == "add":
            inv.add(cmd[1], cmd[2])
        elif cmd[0] == "remove":
            result = inv.remove(cmd[1], cmd[2])
            if result is not None:
                print(result)
        elif cmd[0] == "show":
            for sku, qty in inv.show():
                print(f"{sku} {qty}")
        else:
            print("invalid input", file=sys.stderr)
            raise SystemExit(2)


if __name__ == "__main__":
    main()
```

```python stack=python-cpython file=commands.py
def parse_command(line):
    parts = line.split(" ")
    if len(parts) == 0:
        raise ValueError("empty")
    if parts[0] == "add" and len(parts) == 3:
        qty = _parse_qty(parts[2])
        return ("add", parts[1], qty)
    if parts[0] == "remove" and len(parts) == 3:
        qty = _parse_qty(parts[2])
        return ("remove", parts[1], qty)
    if parts[0] == "show" and len(parts) == 1:
        return ("show",)
    raise ValueError("bad command")


def _parse_qty(value):
    if value == "" or not value.isdigit():
        raise ValueError("bad qty")
    qty = int(value)
    if qty <= 0:
        raise ValueError("bad qty")
    return qty
```

```python stack=python-cpython file=inventory.py
class Inventory:
    def __init__(self):
        self._stock = {}

    def add(self, sku, qty):
        self._stock[sku] = self._stock.get(sku, 0) + qty

    def remove(self, sku, qty):
        available = self._stock.get(sku, 0)
        if qty > available:
            return f"insufficient {sku}"
        remaining = available - qty
        if remaining == 0:
            if sku in self._stock:
                del self._stock[sku]
        else:
            self._stock[sku] = remaining
        return None

    def show(self):
        items = []
        for sku in sorted(self._stock.keys()):
            qty = self._stock[sku]
            if qty != 0:
                items.append((sku, qty))
        return items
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
using InventoryApp;

var inventory = new Inventory();
string? line;
while ((line = Console.In.ReadLine()) != null)
{
    if (string.IsNullOrWhiteSpace(line))
    {
        continue;
    }

    Command command;
    try
    {
        command = CommandParser.Parse(line);
    }
    catch (FormatException)
    {
        Console.Error.WriteLine("invalid input");
        return 2;
    }

    switch (command.Name)
    {
        case "add":
            inventory.Add(command.Sku!, command.Qty);
            break;
        case "remove":
            string? error = inventory.Remove(command.Sku!, command.Qty);
            if (error != null)
            {
                Console.WriteLine(error);
            }
            break;
        case "show":
            foreach (var item in inventory.Show())
            {
                Console.WriteLine($"{item.Sku} {item.Qty.ToString(System.Globalization.CultureInfo.InvariantCulture)}");
            }
            break;
        default:
            Console.Error.WriteLine("invalid input");
            return 2;
    }
}

return 0;
```

```csharp stack=csharp-dotnet file=Commands.cs
namespace InventoryApp;

internal sealed record Command(string Name, string? Sku, long Qty, string? Id = null);

internal static class CommandParser
{
    public static Command Parse(string line)
    {
        string[] parts = line.Split(' ');
        if (parts.Length == 0)
        {
            throw new FormatException("empty");
        }

        if (parts[0] == "add" && parts.Length == 3)
        {
            return new Command("add", parts[1], ParseQty(parts[2]));
        }

        if (parts[0] == "remove" && parts.Length == 3)
        {
            return new Command("remove", parts[1], ParseQty(parts[2]));
        }

        if (parts[0] == "show" && parts.Length == 1)
        {
            return new Command("show", null, 0);
        }

        throw new FormatException("bad command");
    }

    private static long ParseQty(string value)
    {
        if (value.Length == 0)
        {
            throw new FormatException("bad qty");
        }

        for (int i = 0; i < value.Length; i++)
        {
            if (value[i] < '0' || value[i] > '9')
            {
                throw new FormatException("bad qty");
            }
        }

        if (!long.TryParse(value, System.Globalization.NumberStyles.None, System.Globalization.CultureInfo.InvariantCulture, out long qty) || qty <= 0)
        {
            throw new FormatException("bad qty");
        }

        return qty;
    }
}
```

```csharp stack=csharp-dotnet file=Inventory.cs
namespace InventoryApp;

internal sealed class Inventory
{
    private readonly Dictionary<string, long> _stock = new();

    public void Add(string sku, long qty)
    {
        _stock.TryGetValue(sku, out long current);
        _stock[sku] = current + qty;
    }

    public string? Remove(string sku, long qty)
    {
        _stock.TryGetValue(sku, out long available);
        if (qty > available)
        {
            return $"insufficient {sku}";
        }

        long remaining = available - qty;
        if (remaining == 0)
        {
            _stock.Remove(sku);
        }
        else
        {
            _stock[sku] = remaining;
        }

        return null;
    }

    public List<(string Sku, long Qty)> Show()
    {
        var items = new List<(string Sku, long Qty)>();
        foreach (string sku in _stock.Keys.OrderBy(s => s, StringComparer.Ordinal))
        {
            long qty = _stock[sku];
            if (qty != 0)
            {
                items.Add((sku, qty));
            }
        }

        return items;
    }
}
```

## Execution

```json
{
  "runs": [
    {
      "name": "reserve-show-release-commit",
      "timeout_seconds": 30,
      "stdin": "add apple 5\nadd banana 2\n\nreserve r1 apple 3\nshow\nrelease r1\nshow\nreserve r2 banana 2\nshow\ncommit r2\nshow\n",
      "checks": [
        {"name": "reserve-show-release-commit-exit", "type": "exit_code", "exit_code": 0},
        {"name": "reserve-show-release-commit-output", "type": "stdout_equals", "value": "apple 2 3\nbanana 2 0\napple 5 0\nbanana 2 0\napple 5 0\nbanana 0 2\napple 5 0"}
      ]
    },
    {
      "name": "insufficient-and-duplicate",
      "timeout_seconds": 30,
      "stdin": "add apple 2\nreserve r1 apple 3\nreserve r1 apple 1\nreserve r1 apple 1\nshow\n",
      "checks": [
        {"name": "insufficient-and-duplicate-exit", "type": "exit_code", "exit_code": 0},
        {"name": "insufficient-and-duplicate-output", "type": "stdout_equals", "value": "insufficient apple\nduplicate r1\napple 1 1"}
      ]
    },
    {
      "name": "unknown-release-commit-and-reuse",
      "timeout_seconds": 30,
      "stdin": "release missing\nadd apple 2\nreserve r1 apple 1\ncommit r1\ncommit r1\nreserve r1 apple 1\nshow\n",
      "checks": [
        {"name": "unknown-reuse-exit", "type": "exit_code", "exit_code": 0},
        {"name": "unknown-reuse-output", "type": "stdout_equals", "value": "unknown missing\nunknown r1\napple 0 1"}
      ]
    },
    {
      "name": "remove-insufficient-and-ordinal",
      "timeout_seconds": 30,
      "stdin": "add b 1\nadd a 2\nremove b 5\nremove a 1\nshow\n",
      "checks": [
        {"name": "ordinal-exit", "type": "exit_code", "exit_code": 0},
        {"name": "ordinal-output", "type": "stdout_equals", "value": "insufficient b\na 1 0\nb 1 0"}
      ]
    },
    {
      "name": "malformed-preserves-output",
      "timeout_seconds": 30,
      "stdin": "add apple 2\nshow\nadd apple nope\nadd banana 1\n",
      "checks": [
        {"name": "malformed-exit", "type": "exit_code", "exit_code": 2},
        {"name": "malformed-output", "type": "stdout_equals", "value": "apple 2 0"},
        {"name": "malformed-error", "type": "stderr_contains", "value": "invalid input"}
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
