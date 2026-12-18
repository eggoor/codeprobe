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
        {
            string? error = inventory.Remove(command.Sku!, command.Qty);
            if (error != null)
            {
                Console.WriteLine(error);
            }
            break;
        }
        case "reserve":
        {
            string? error = inventory.Reserve(command.Id!, command.Sku!, command.Qty);
            if (error != null)
            {
                Console.WriteLine(error);
            }
            break;
        }
        case "release":
        {
            string? error = inventory.Release(command.Id!);
            if (error != null)
            {
                Console.WriteLine(error);
            }
            break;
        }
        case "commit":
        {
            string? error = inventory.Commit(command.Id!);
            if (error != null)
            {
                Console.WriteLine(error);
            }
            break;
        }
        case "show":
            foreach (var item in inventory.Show())
            {
                Console.WriteLine($"{item.Sku} {item.Available.ToString(System.Globalization.CultureInfo.InvariantCulture)} {item.Reserved.ToString(System.Globalization.CultureInfo.InvariantCulture)}");
            }
            break;
        default:
            Console.Error.WriteLine("invalid input");
            return 2;
    }
}

return 0;
