if (args.Length != 1)
{
    Console.Error.WriteLine("invalid input");
    return 2;
}

string arg = args[0];
if (arg.Length == 0 || !arg.All(char.IsDigit))
{
    Console.Error.WriteLine("invalid input");
    return 2;
}

if (!int.TryParse(arg, System.Globalization.NumberStyles.None, System.Globalization.CultureInfo.InvariantCulture, out int n))
{
    Console.Error.WriteLine("invalid input");
    return 2;
}

for (int i = 1; i <= n; i++)
{
    if (i % 15 == 0)
    {
        Console.WriteLine("FizzBuzz");
    }
    else if (i % 3 == 0)
    {
        Console.WriteLine("Fizz");
    }
    else if (i % 5 == 0)
    {
        Console.WriteLine("Buzz");
    }
    else
    {
        Console.WriteLine(i);
    }
}

return 0;
