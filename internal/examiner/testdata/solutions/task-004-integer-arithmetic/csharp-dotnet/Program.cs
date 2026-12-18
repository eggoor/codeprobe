static int Fail()
{
    Console.Error.WriteLine("invalid arguments");
    return 2;
}

static bool TryParseInt(string value, out long result)
{
    return long.TryParse(value, System.Globalization.NumberStyles.AllowLeadingSign, System.Globalization.CultureInfo.InvariantCulture, out result);
}

if (args.Length != 2)
{
    return Fail();
}

if (!TryParseInt(args[0], out long a) || !TryParseInt(args[1], out long b))
{
    return Fail();
}

if (b == 0)
{
    return Fail();
}

long quotient = a / b;
Console.WriteLine($"{a} + {b} = {a + b}");
Console.WriteLine($"{a} - {b} = {a - b}");
Console.WriteLine($"{a} * {b} = {a * b}");
Console.WriteLine($"{a} / {b} = {quotient}");
return 0;
