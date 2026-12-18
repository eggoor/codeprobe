if (args.Length < 1)
{
    Console.Error.WriteLine("missing argument");
    return 2;
}

Console.WriteLine(args[0]);
return 0;
