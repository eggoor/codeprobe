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

        if (parts[0] == "reserve" && parts.Length == 4)
        {
            return new Command("reserve", parts[2], ParseQty(parts[3]), parts[1]);
        }

        if (parts[0] == "release" && parts.Length == 2)
        {
            return new Command("release", null, 0, parts[1]);
        }

        if (parts[0] == "commit" && parts.Length == 2)
        {
            return new Command("commit", null, 0, parts[1]);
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
