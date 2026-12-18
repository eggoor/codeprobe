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

if (n < 0 || n > 20)
{
    Console.Error.WriteLine("invalid input");
    return 2;
}

ulong result = 1;
for (int i = 2; i <= n; i++)
{
    result *= (ulong)i;
}

Console.WriteLine(result.ToString(System.Globalization.CultureInfo.InvariantCulture));
return 0;
